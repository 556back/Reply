package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"reply/cmd/testdata/agentteam"
	"reply/cmd/testdata/aiagent"
	"reply/cmd/testdata/aiconfig"
	"reply/cmd/testdata/channel"
	"reply/cmd/testdata/kb"
	"reply/cmd/testdata/quickreply"
	"reply/cmd/testdata/seedlang"
	"reply/cmd/testdata/skill"
	"reply/cmd/testdata/tag"
	"reply/internal/bootstrap"
	"reply/internal/pkg/config"
	"strings"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func main() {
	if err := run(); err != nil {
		slog.Error("init testdata failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "config/config.yaml", "path to config file")
	autoConfirm := flag.Bool("yes", false, "skip confirmation prompt")
	langValue := flag.String("lang", string(seedlang.Chinese), "testdata language: zh or en")
	flag.Parse()

	lang, err := seedlang.Parse(*langValue)
	if err != nil {
		return err
	}

	if err := confirmDestructiveAction(*autoConfirm); err != nil {
		return err
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return fmt.Errorf("load config failed: %w", err)
	}

	db, err := bootstrap.InitDB(cfg.DB)
	if err != nil {
		return fmt.Errorf("init db failed: %w", err)
	}
	db = withSilentSQLLogger(db)
	sqls.SetDB(db)
	slog.Info("connected database success")

	droppedTableCount, err := resetAllTables(db)
	if err != nil {
		return fmt.Errorf("reset all tables failed: %w", err)
	}
	slog.Info("reset all tables success", slog.Int("droppedTableCount", droppedTableCount))

	if err := bootstrap.InitMigrations(); err != nil {
		return fmt.Errorf("run migrations failed: %w", err)
	}
	slog.Info("run migrations success")

	aiConfigResult, err := aiconfig.Init()
	if err != nil {
		return fmt.Errorf("init ai config failed: %w", err)
	}
	slog.Info("ai config init success", slog.Bool("skipped", aiConfigResult.Skipped),
		slog.String("filePath", aiConfigResult.FilePath),
		slog.Int("created", aiConfigResult.Created),
		slog.Int("updated", aiConfigResult.Updated))

	kbResult, err := kb.Init(lang)
	if err != nil {
		return fmt.Errorf("init knowledge base failed: %w", err)
	}
	slog.Info("knowledge base init success",
		slog.Int64("faqKnowledgeBaseID", kbResult.FAQKnowledgeBaseID),
		slog.Int("createdFAQs", kbResult.CreatedFAQs),
		slog.Int("updatedFAQs", kbResult.UpdatedFAQs),
	)

	skillResult, err := skill.Init(lang)
	if err != nil {
		return fmt.Errorf("init skill failed: %w", err)
	}
	slog.Info("skill init success", slog.Int("created", skillResult.Created), slog.Int("updated", skillResult.Updated))

	agentTeamResult, err := agentteam.Init(lang)
	if err != nil {
		return fmt.Errorf("init agent team failed: %w", err)
	}
	slog.Info("agent team init success", slog.Bool("teamCreated", agentTeamResult.TeamCreated),
		slog.Int("usersCreated", agentTeamResult.UsersCreated),
		slog.Int("profilesCreated", agentTeamResult.ProfilesCreated),
		slog.Int("updatesApplied", agentTeamResult.UpdatesApplied),
	)

	aiAgentResult, err := aiagent.Init(lang)
	if err != nil {
		return fmt.Errorf("init ai agent failed: %w", err)
	}
	slog.Info("ai agent init success", slog.Int("created", aiAgentResult.Created), slog.Int("updated", aiAgentResult.Updated))

	channelResult, err := channel.Init(lang)
	if err != nil {
		return fmt.Errorf("init channel failed: %w", err)
	}
	slog.Info("channel init success", slog.Int("created", channelResult.Created), slog.Int("updated", channelResult.Updated))

	if err := tag.Init(lang); err != nil {
		slog.Error("init tag failed", "error", err)
	}
	slog.Info("tag init success")

	if err := quickreply.Init(lang); err != nil {
		return fmt.Errorf("init quick reply failed: %w", err)
	}
	slog.Info("quick reply init success")

	slog.Info("testdata initialization completed")
	return nil
}

func withSilentSQLLogger(db *gorm.DB) *gorm.DB {
	if db == nil {
		return nil
	}
	return db.Session(&gorm.Session{Logger: db.Logger.LogMode(gormlogger.Silent)})
}

func confirmDestructiveAction(autoConfirm bool) error {
	if autoConfirm {
		return nil
	}

	fmt.Println("警告：该操作会清空当前数据库中的所有表和数据。")
	fmt.Print("请输入 INIT 继续，输入其他任意内容取消：")

	var input string
	if _, err := fmt.Scanln(&input); err != nil {
		return fmt.Errorf("read confirmation failed: %w", err)
	}

	if strings.TrimSpace(input) != "INIT" {
		return fmt.Errorf("initialization cancelled")
	}
	return nil
}

func resetAllTables(db *gorm.DB) (int, error) {
	tables, err := db.Migrator().GetTables()
	if err != nil || len(tables) == 0 {
		return 0, err
	}

	items := make([]any, len(tables))
	for i, table := range tables {
		items[i] = table
	}
	if err := db.Migrator().DropTable(items...); err != nil {
		return 0, err
	}
	return len(tables), nil
}
