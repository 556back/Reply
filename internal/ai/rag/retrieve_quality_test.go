package rag

import (
	"math"
	"sort"
	"strings"
	"testing"

	"reply/internal/models"
	"reply/internal/pkg/enums"
	"reply/internal/repositories"

	"reply/internal/testdb"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestHybridRetrievalQuality(t *testing.T) {
	document := func(id int64, content string, vector float32, lexicalRank int) hybridCandidate {
		c := hybridCandidate{
			result:      RetrieveResult{ChunkID: id, KnowledgeBaseID: 1, DocumentID: id, Content: content},
			vectorScore: vector, threshold: 0.2, lexicalRank: lexicalRank,
		}
		return c
	}
	alias := document(12, "退款将退回原付款账户。", 0.3, 1)
	alias.result.DocumentID = 0
	alias.result.FaqID, alias.result.FaqQuestion = 3, "退款到账方式"
	alias.aliases = []string{"钱退到哪儿了？"}
	cases := []struct {
		name, query string
		candidates  []hybridCandidate
		want        int64
	}{
		{"exact error code", "ERR-1043 怎么解决？", []hybridCandidate{
			document(10, "ERR-10430 连接超时", 0.91, 2),
			document(11, "ERR-1043 表示设备授权失效，请重新绑定。", 0.15, 1),
		}, 11},
		{"full-width model", "ＡＸ－３０００ 如何联网", []hybridCandidate{
			document(21, "AX-3000 使用手机连接设备热点。", 0.13, 1),
			document(22, "AX-30000 通过 USB 配网。", 0.88, 0),
		}, 21},
		{"FAQ alias", "钱退到哪儿了？", []hybridCandidate{
			document(13, "退款申请在订单详情查看。", 0.8, 2), alias,
		}, 12},
		{"semantic paraphrase", "我忘了开机的口令", []hybridCandidate{
			document(31, "设备登录密码可在安全中心重设。", 0.67, 0),
			document(32, "设备开机后进入工作页面。", 0.25, 0),
		}, 31},
		{"Chinese short query", "电子发票", []hybridCandidate{
			document(41, "电子发票在订单详情下载。", 0.14, 1),
			document(42, "纸质发票可以到柜台领取。", 0.33, 2),
		}, 41},
		{"firmware version", "firmware 2.10.1 upgrade", []hybridCandidate{
			document(51, "Firmware 2.10.10 requires reboot.", 0.92, 2),
			document(52, "Firmware 2.10.1 upgrade requires a USB drive.", 0.16, 1),
		}, 52},
		{"identifier absent", "ZBX-421 如何连接", []hybridCandidate{
			document(61, "ZBX-4210 如何连接", 0.95, 1),
		}, 0},
		{"unrelated question", "请问龙虾食谱是什么", []hybridCandidate{
			document(71, "请问如何申请退款？", 0.31, 0),
			document(72, "售后工单查询入口。", 0.26, 0),
		}, 0},
	}
	type metrics struct {
		top1, recall3, abstained int
		reciprocalRank           float64
	}
	evaluate := func(m *metrics, ids []int64, want int64) {
		if want == 0 {
			if len(ids) == 0 {
				m.abstained++
			}
			return
		}
		for i, id := range ids[:min(3, len(ids))] {
			if id != want {
				continue
			}
			if i == 0 {
				m.top1++
			}
			m.recall3++
			m.reciprocalRank += 1 / float64(i+1)
			return
		}
	}
	var denseOnly, hybrid metrics
	answerable, unanswerable := 0, 0
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sort.SliceStable(tc.candidates, func(i, j int) bool {
				return tc.candidates[i].vectorScore > tc.candidates[j].vectorScore
			})
			var baseline []int64
			for i := range tc.candidates {
				if tc.candidates[i].vectorScore >= tc.candidates[i].threshold {
					baseline = append(baseline, tc.candidates[i].result.ChunkID)
					tc.candidates[i].vectorRank = len(baseline)
				}
			}
			ranked := rankHybridCandidates(analyzeRetrievalQuery(tc.query), tc.candidates)
			var ids []int64
			for _, hit := range ranked {
				ids = append(ids, hit.result.ChunkID)
			}
			evaluate(&denseOnly, baseline, tc.want)
			evaluate(&hybrid, ids, tc.want)
			if tc.want == 0 {
				unanswerable++
				if len(ids) != 0 {
					t.Fatalf("irrelevant results: %v", ids)
				}
			} else {
				answerable++
				if len(ids) == 0 || ids[0] != tc.want {
					t.Fatalf("Top-1 = %v; want %d", ids, tc.want)
				}
			}
		})
	}
	for name, m := range map[string]metrics{"dense baseline": denseOnly, "hybrid": hybrid} {
		t.Logf("%s: Top-1=%d/%d Recall@3=%d/%d MRR@3=%.3f no-answer=%d/%d",
			name, m.top1, answerable, m.recall3, answerable, m.reciprocalRank/float64(answerable), m.abstained, unanswerable)
	}
}

func TestKeywordRetrievalBackfillsAndFollowsChunkLifecycle(t *testing.T) {
	db, err := testdb.Open(t, &gorm.Config{
		NamingStrategy: schema.NamingStrategy{TablePrefix: "t_", SingularTable: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := db.AutoMigrate(&models.KnowledgeBase{}, &models.KnowledgeDocument{}, &models.KnowledgeFAQ{},
		&models.KnowledgeChunk{}, &models.KnowledgeChunkTerm{}, &models.AIConfig{}); err != nil {
		t.Fatal(err)
	}
	prior := sqls.DB()
	sqls.SetDB(db)
	defer sqls.SetDB(prior)
	create := func(item any) {
		t.Helper()
		if err := db.Create(item).Error; err != nil {
			t.Fatal(err)
		}
	}
	base := models.KnowledgeBase{Name: "Support", DefaultTopK: 4}
	other := models.KnowledgeBase{Name: "Other", OrganizationID: 42}
	create(&base)
	create(&other)

	addDoc := func(kbID int64, status enums.Status, content string) models.KnowledgeDocument {
		doc := models.KnowledgeDocument{KnowledgeBaseID: kbID, Title: "Device guide", Status: status,
			IndexStatus: enums.KnowledgeDocumentIndexStatusIndexed}
		create(&doc)
		create(&models.KnowledgeChunk{KnowledgeBaseID: kbID, DocumentID: doc.ID, Content: content})
		return doc
	}
	active := addDoc(base.ID, enums.StatusOk, "WARN-22 无法连接时重新授权。")
	_ = addDoc(base.ID, enums.StatusDisabled, "WARN-22 这条文档已停用。")
	otherDoc := addDoc(other.ID, enums.StatusOk, "WARN-22 这是另一个库的内容。")
	faq := models.KnowledgeFAQ{KnowledgeBaseID: base.ID, Question: "收据在哪里下载？",
		SimilarQuestions: `["电子凭证怎么拿"]`, Answer: "打开订单详情即可下载。",
		IndexStatus: enums.KnowledgeDocumentIndexStatusIndexed}
	create(&faq)
	create(&models.KnowledgeChunk{KnowledgeBaseID: base.ID, FaqID: faq.ID, Content: buildFAQChunkContent(faq)})

	for range 2 {
		if err := repositories.KnowledgeChunkRepository.BackfillTerms(db); err != nil {
			t.Fatal(err)
		}
	}
	search := func(query string) []RetrieveResult {
		t.Helper()
		results, trace, err := Retrieve.RetrieveWithTrace(t.Context(), RetrieveRequest{KnowledgeBaseIDs: []int64{base.ID}, Query: query})
		if err != nil {
			t.Fatal(err)
		}
		if trace.KeywordBases != 1 {
			t.Fatalf("keyword branch was not used: %#v", trace)
		}
		return results
	}
	if hits := search("WARN-22"); len(hits) != 1 || hits[0].DocumentID != active.ID {
		t.Fatalf("expected only the active document in the selected base: %#v", hits)
	}
	for organizationID, expected := range map[int64]int64{0: active.ID, other.OrganizationID: otherDoc.ID} {
		hits, err := Retrieve.Retrieve(t.Context(), RetrieveRequest{
			OrganizationID: organizationID, KnowledgeBaseIDs: []int64{base.ID, other.ID}, Query: "WARN-22",
		})
		if err != nil || len(hits) != 1 || hits[0].DocumentID != expected {
			t.Fatalf("tenant %d received unexpected hits %#v, err=%v", organizationID, hits, err)
		}
	}
	if hits := search("电子凭证怎么拿"); len(hits) == 0 || hits[0].FaqID != faq.ID {
		t.Fatalf("expected FAQ alias first: %#v", hits)
	}
	if err := repositories.KnowledgeChunkRepository.ReplaceByDocumentID(db, active.ID, []models.KnowledgeChunk{{
		KnowledgeBaseID: base.ID, DocumentID: active.ID, Content: "WARN-27 是更新后的告警代码。",
	}}); err != nil {
		t.Fatal(err)
	}
	if hits := search("WARN-22"); len(hits) != 0 {
		t.Fatalf("replacement left stale matches: %#v", hits)
	}
	if hits := search("WARN-27"); len(hits) != 1 || hits[0].DocumentID != active.ID {
		t.Fatalf("fresh chunks are not searchable: %#v", hits)
	}
	if err := repositories.KnowledgeChunkRepository.DeleteByDocumentID(db, active.ID); err != nil {
		t.Fatal(err)
	}
	if hits := search("WARN-27"); len(hits) != 0 {
		t.Fatalf("deleted chunks remain searchable: %#v", hits)
	}
}

func TestRerankKeepsExactEvidenceAndIgnoresInvalidRanks(t *testing.T) {
	hits := []rankedCandidate{
		{result: RetrieveResult{ChunkID: 1}, priority: 20, fusion: 0.02},
		{result: RetrieveResult{ChunkID: 2}, fusion: 0.04},
		{result: RetrieveResult{ChunkID: 3}, fusion: 0.039},
	}
	applyModelRanks(hits, []RerankResult{
		{Index: 99, RelevanceScore: 1000},
		{Index: 0, RelevanceScore: math.NaN()},
		{Index: 2, RelevanceScore: -10},
		{Index: 2, RelevanceScore: -20},
		{Index: 1, RelevanceScore: -30},
	}, 3)
	if hits[0].result.ChunkID != 1 || hits[1].result.ChunkID != 3 {
		t.Fatalf("unexpected ranking: %#v", hits)
	}
}

func TestContextKeepsSeparateEvidenceInSameSection(t *testing.T) {
	hits := Retrieve.SelectContextResults([]RetrieveResult{
		{DocumentID: 1, ChunkNo: 1, SectionPath: "Policy", Content: strings.Repeat("过长内容", 300)},
		{DocumentID: 1, ChunkNo: 3, SectionPath: "Policy", Content: "在订单页申请退款。"},
		{DocumentID: 1, ChunkNo: 7, SectionPath: "Policy", Content: "到账需五个工作日。"},
	}, 150)
	if len(hits) != 2 || hits[0].ChunkNo != 3 || hits[1].ChunkNo != 7 {
		t.Fatalf("expected both usable pieces of evidence: %#v", hits)
	}
}
