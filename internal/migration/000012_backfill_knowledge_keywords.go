package migration

import (
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
)

func init() {
	register(12, "backfill knowledge keyword index", func() error {
		return repositories.KnowledgeChunkRepository.BackfillTerms(sqls.DB())
	})
}
