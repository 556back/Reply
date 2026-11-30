package rag

import (
	"context"
	"log/slog"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"reply/internal/ai"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/knowledgelex"
)

const rankFusionConstant = 20

var chineseQueryFillers = strings.NewReplacer(
	"请问一下", " ", "麻烦问一下", " ", "请问", " ", "您好", " ", "你好", " ",
	"能不能", " ", "可不可以", " ", "如何", " ", "怎么", " ", "能否", " ", "是否", " ",
)

type retrievalQuery struct {
	phrase      string
	keywords    map[string]float64
	identifiers map[string]struct{}
}

func analyzeRetrievalQuery(text string) retrievalQuery {
	query := retrievalQuery{
		phrase:      normalizedQuestion(text),
		keywords:    make(map[string]float64),
		identifiers: make(map[string]struct{}),
	}
	terms := knowledgelex.Terms(chineseQueryFillers.Replace(knowledgelex.Normalize(text)))
	// Preserve identifiers even when they occur later in a longer user message.
	for _, term := range terms {
		if term.Identifier && len(query.identifiers) < 8 {
			query.identifiers[term.Text] = struct{}{}
			query.keywords[term.Text] = 3
		}
	}
	for _, term := range terms {
		if len(query.keywords) >= 40 {
			break
		}
		if !term.Identifier && knowledgelex.IsQueryTerm(term) {
			query.keywords[term.Text] = 1
		}
	}
	return query
}

func (q retrievalQuery) postingWeights() map[string]float64 {
	weights := make(map[string]float64, len(q.keywords))
	for term, weight := range q.keywords {
		weights[knowledgelex.Key(term)] = weight
	}
	return weights
}

func normalizedQuestion(text string) string {
	text = strings.Join(strings.Fields(knowledgelex.Normalize(text)), " ")
	return strings.TrimFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("?？!！。.,，；;、", r)
	})
}

type hybridCandidate struct {
	result      RetrieveResult
	aliases     []string
	vectorRank  int
	lexicalRank int
	vectorScore float32
	threshold   float32
	vectorReady bool
}

type rankedCandidate struct {
	result   RetrieveResult
	priority int
	fusion   float64
}

func rankHybridCandidates(query retrievalQuery, candidates []hybridCandidate) []rankedCandidate {
	ranked := make([]rankedCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		item := candidate.result
		evidence := query.evidence(candidate)
		if len(query.identifiers) > 0 && evidence.identifierCount == 0 {
			continue
		}
		vectorEligible := candidate.vectorRank > 0 && candidate.vectorScore >= candidate.threshold &&
			(candidate.vectorScore >= 0.42 || evidence.lexical || evidence.coverage >= 0.25)
		keywordEligible := candidate.lexicalRank > 0 && evidence.lexical
		if !vectorEligible && !keywordEligible && !evidence.exactFAQ {
			continue
		}

		priority := 0
		switch {
		case evidence.exactFAQ:
			priority = 20
		case evidence.identifierCount > 0:
			priority = 5 + evidence.identifierCount
		case evidence.phrase:
			priority = 1
		}
		score := max(float64(candidate.vectorScore), evidence.strength())
		item.Score = float32(min(1, max(0, score)))
		ranked = append(ranked, rankedCandidate{
			result: item, priority: priority,
			fusion: rankContribution(candidate.vectorRank) + rankContribution(candidate.lexicalRank),
		})
	}
	sortRankedCandidates(ranked)
	return ranked
}

type lexicalEvidence struct {
	coverage        float64
	identifierCount int
	phrase          bool
	exactFAQ        bool
	lexical         bool
}

func (q retrievalQuery) evidence(candidate hybridCandidate) lexicalEvidence {
	item := candidate.result
	fields := []string{item.Content, item.Title, item.SectionPath, item.DocumentTitle, item.FaqQuestion}
	fields = append(fields, candidate.aliases...)
	matched := make(map[string]struct{})
	evidence := lexicalEvidence{}
	for _, field := range fields {
		for _, term := range knowledgelex.Terms(field) {
			if _, ok := q.keywords[term.Text]; ok {
				matched[term.Text] = struct{}{}
			}
		}
		if len(q.keywords) > 0 && containsQuestionPhrase(normalizedQuestion(field), q.phrase) {
			evidence.phrase = true
		}
	}
	var weights, matchedWeights float64
	for text, weight := range q.keywords {
		weights += weight
		if _, ok := matched[text]; ok {
			matchedWeights += weight
			if _, ok := q.identifiers[text]; ok {
				evidence.identifierCount++
			}
		}
	}
	if weights > 0 {
		evidence.coverage = matchedWeights / weights
	}
	if q.phrase != "" && len(q.keywords) > 0 && item.FaqID > 0 {
		evidence.exactFAQ = normalizedQuestion(item.FaqQuestion) == q.phrase ||
			slices.ContainsFunc(candidate.aliases, func(alias string) bool { return normalizedQuestion(alias) == q.phrase })
	}
	evidence.lexical = evidence.exactFAQ || evidence.phrase || evidence.identifierCount > 0 ||
		(len(matched) >= 2 && evidence.coverage >= 0.55)
	return evidence
}

func containsQuestionPhrase(field, phrase string) bool {
	if phrase == "" || !strings.Contains(field, phrase) {
		return false
	}
	for _, r := range phrase {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	// Keep partial English words and partial model numbers from counting as exact phrases.
	tokens := knowledgelex.Terms(field)
	words := make([]string, 0, len(tokens))
	for _, token := range tokens {
		words = append(words, token.Text)
	}
	return strings.Contains(" "+strings.Join(words, " ")+" ", " "+phrase+" ")
}

func (e lexicalEvidence) strength() float64 {
	switch {
	case e.exactFAQ:
		return 1
	case e.identifierCount > 0:
		return 0.75 + 0.2*e.coverage
	case e.phrase:
		return 0.85
	case e.lexical:
		return 0.65 * e.coverage
	default:
		return 0
	}
}

func rankContribution(rank int) float64 {
	if rank > 0 {
		return 1 / float64(rankFusionConstant+rank)
	}
	return 0
}

func sortRankedCandidates(candidates []rankedCandidate) {
	sort.SliceStable(candidates, func(i, j int) bool {
		left, right := candidates[i], candidates[j]
		if left.priority != right.priority {
			return left.priority > right.priority
		}
		if left.fusion != right.fusion {
			return left.fusion > right.fusion
		}
		if left.result.Score != right.result.Score {
			return left.result.Score > right.result.Score
		}
		return left.result.ChunkID < right.result.ChunkID
	})
}

func rerankCandidates(ctx context.Context, query string, hits []rankedCandidate, trace *RetrieveTrace) {
	if len(hits) < 2 {
		return
	}
	config, err := ai.GetEnabledAIConfig(ctx, enums.AIModelTypeRerank)
	if err != nil {
		return
	}
	start := time.Now()
	defer func() { trace.RerankMs = time.Since(start).Milliseconds() }()
	rerankCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	pool := hits[:min(len(hits), 32)]
	documents := make([]string, 0, len(pool))
	for _, hit := range pool {
		documents = append(documents, buildContextChunkText(hit.result))
	}
	scores, err := Rerank.RerankWithConfig(rerankCtx, *config, query, documents, len(documents))
	if err != nil {
		slog.Warn("Knowledge rerank unavailable, keeping hybrid order")
		return
	}
	applyModelRanks(hits, scores, len(pool))
}

func applyModelRanks(hits []rankedCandidate, scores []RerankResult, poolSize int) {
	scores = slices.DeleteFunc(scores, func(score RerankResult) bool {
		return score.Index < 0 || score.Index >= min(poolSize, len(hits)) ||
			math.IsNaN(score.RelevanceScore) || math.IsInf(score.RelevanceScore, 0)
	})
	sort.SliceStable(scores, func(i, j int) bool { return scores[i].RelevanceScore > scores[j].RelevanceScore })
	seen := make(map[int]struct{}, len(scores))
	for _, score := range scores {
		if _, exists := seen[score.Index]; exists {
			continue
		}
		seen[score.Index] = struct{}{}
		// Only use rank, since providers report incompatible score ranges.
		hits[score.Index].fusion += 1.5 * rankContribution(len(seen))
	}
	sortRankedCandidates(hits)
}
