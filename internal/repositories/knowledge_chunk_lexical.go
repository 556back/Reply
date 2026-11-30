package repositories

import (
	"math"
	"slices"
	"strings"

	"reply/internal/models"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/knowledgelex"

	"gorm.io/gorm"
)

type KnowledgeLexicalHit struct {
	ChunkID int64
	Score   float64
}

// IndexTerms writes the keyword postings inside the caller's chunk transaction.
func (r *knowledgeChunkRepository) IndexTerms(db *gorm.DB, chunks []models.KnowledgeChunk) error {
	documentIDs := make([]int64, 0, len(chunks))
	for _, chunk := range chunks {
		if chunk.DocumentID > 0 {
			documentIDs = append(documentIDs, chunk.DocumentID)
		}
	}
	titles := make(map[int64]string)
	if len(documentIDs) != 0 {
		var docs []models.KnowledgeDocument
		if err := db.Select("id", "title").Where("id IN ?", documentIDs).Find(&docs).Error; err != nil {
			return err
		}
		for _, doc := range docs {
			titles[doc.ID] = doc.Title
		}
	}
	for _, chunk := range chunks {
		fields := []string{chunk.Content, chunk.Title, chunk.SectionPath}
		if title := titles[chunk.DocumentID]; title != "" && title != chunk.Title {
			fields = append(fields, title)
		}
		counts := make(map[string]int)
		length := 0
		for i, field := range fields {
			weight := 1
			if i > 0 {
				weight = 2
			}
			for _, term := range knowledgelex.Terms(field) {
				counts[term.Text] += weight
				length += weight
			}
		}
		postings := make([]models.KnowledgeChunkTerm, 0, len(counts))
		for term, frequency := range counts {
			postings = append(postings, models.KnowledgeChunkTerm{
				ChunkID: chunk.ID, KnowledgeBaseID: chunk.KnowledgeBaseID,
				TermKey: knowledgelex.Key(term), Frequency: frequency,
			})
		}
		if len(postings) != 0 {
			if err := db.CreateInBatches(postings, 200).Error; err != nil {
				return err
			}
		}
		if err := db.Model(&models.KnowledgeChunk{}).Where("id = ?", chunk.ID).UpdateColumn("lexical_length", length).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *knowledgeChunkRepository) BackfillTerms(db *gorm.DB) error {
	var cursor int64
	for {
		var chunks []models.KnowledgeChunk
		if err := db.Where("id > ? AND lexical_length = 0 AND status = ?", cursor, enums.StatusOk).
			Order("id ASC").Limit(32).Find(&chunks).Error; err != nil {
			return err
		}
		if len(chunks) == 0 {
			return nil
		}
		if err := db.Transaction(func(tx *gorm.DB) error { return r.IndexTerms(tx, chunks) }); err != nil {
			return err
		}
		cursor = chunks[len(chunks)-1].ID
	}
}

func (r *knowledgeChunkRepository) removeIndexedChunks(tx *gorm.DB, field string, id int64) error {
	chunkIDs := tx.Model(&models.KnowledgeChunk{}).Select("id").Where(field+" = ?", id)
	if err := tx.Where("chunk_id IN (?)", chunkIDs).Delete(&models.KnowledgeChunkTerm{}).Error; err != nil {
		return err
	}
	return tx.Where(field+" = ?", id).Delete(&models.KnowledgeChunk{}).Error
}

// SearchTerms ranks the full posting lists in the database using BM25 so that
// common terms do not force the application to load the corpus.
func (r *knowledgeChunkRepository) SearchTerms(db *gorm.DB, baseID int64, terms map[string]float64, identifiers []string, limit int) ([]KnowledgeLexicalHit, error) {
	if len(terms) == 0 || limit <= 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(terms))
	for key := range terms {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	var stats struct {
		Documents int64
		AvgLength float64
	}
	if err := activeLexicalChunks(db, baseID).Select("COUNT(*) AS documents, COALESCE(AVG(c.lexical_length), 0) AS avg_length").
		Scan(&stats).Error; err != nil {
		return nil, err
	}
	if stats.Documents == 0 || stats.AvgLength == 0 {
		return nil, nil
	}

	postingsTable := db.NamingStrategy.TableName("KnowledgeChunkTerm")
	postings := func() *gorm.DB {
		return activeLexicalChunks(db, baseID).
			Joins("JOIN "+postingsTable+" AS p ON p.chunk_id = c.id").
			Where("p.knowledge_base_id = ? AND p.term_key IN ?", baseID, keys)
	}
	var frequencies []struct {
		TermKey string
		Matches int64
	}
	if err := postings().Select("p.term_key, COUNT(*) AS matches").Group("p.term_key").Scan(&frequencies).Error; err != nil {
		return nil, err
	}
	if len(frequencies) == 0 {
		return nil, nil
	}

	var weights strings.Builder
	weights.WriteString("CASE p.term_key")
	args := make([]any, 0, 2*len(frequencies)+1)
	for _, freq := range frequencies {
		weights.WriteString(" WHEN ? THEN ?")
		idf := math.Log1p((float64(max(0, stats.Documents-freq.Matches)) + 0.5) / (float64(freq.Matches) + 0.5))
		args = append(args, freq.TermKey, idf*terms[freq.TermKey])
	}
	weights.WriteString(" ELSE 0 END")
	args = append(args, stats.AvgLength)
	var hits []KnowledgeLexicalHit
	ranked := postings().Select("p.chunk_id, SUM(("+weights.String()+") * (p.frequency * 2.2) / "+
		"(p.frequency + 1.2 * (0.25 + 0.75 * c.lexical_length / ?))) AS score", args...).
		Group("p.chunk_id")
	if len(identifiers) > 0 {
		ranked = ranked.Having("SUM(CASE WHEN p.term_key IN ? THEN 1 ELSE 0 END) > 0", identifiers)
	}
	err := ranked.Order("score DESC, p.chunk_id ASC").Limit(limit).Scan(&hits).Error
	return hits, err
}

func activeLexicalChunks(db *gorm.DB, baseID int64) *gorm.DB {
	chunks := db.NamingStrategy.TableName("KnowledgeChunk")
	documents := db.NamingStrategy.TableName("KnowledgeDocument")
	faqs := db.NamingStrategy.TableName("KnowledgeFAQ")
	return db.Table(chunks+" AS c").
		Joins("LEFT JOIN "+documents+" AS d ON d.id = c.document_id AND d.knowledge_base_id = c.knowledge_base_id").
		Joins("LEFT JOIN "+faqs+" AS f ON f.id = c.faq_id AND f.knowledge_base_id = c.knowledge_base_id").
		Where("c.knowledge_base_id = ? AND c.status = ? AND c.lexical_length > 0", baseID, enums.StatusOk).
		Where("((c.document_id > 0 AND c.faq_id = 0 AND d.status = ? AND (d.index_status = ? OR (d.index_status = ? AND d.indexed_at IS NOT NULL))) OR "+
			"(c.faq_id > 0 AND c.document_id = 0 AND f.status = ? AND (f.index_status = ? OR (f.index_status = ? AND f.indexed_at IS NOT NULL))))",
			enums.StatusOk, enums.KnowledgeDocumentIndexStatusIndexed, enums.KnowledgeDocumentIndexStatusFailed,
			enums.StatusOk, enums.KnowledgeDocumentIndexStatusIndexed, enums.KnowledgeDocumentIndexStatusFailed)
}
