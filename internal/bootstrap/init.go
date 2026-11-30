package bootstrap

import (
	"reply/internal/ai/rag/vectordb"
	"reply/internal/oidcclient"
	"reply/internal/pkg/config"
	"reply/internal/pkg/i18nx"
	"reply/internal/pkg/logx"
	"reply/internal/services/cronx"
	"reply/internal/wxwork"
	"context"
	"log/slog"

	_ "reply/internal/services/event_handlers"
)

func Init(configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		slog.Error("init config failed", "error", err)
		return err
	}
	if err := validateProductionConfig(cfg); err != nil {
		return err
	}
	config.SetCurrent(cfg)
	i18nx.SetDefaultLocale(cfg.LanguageOrDefault())

	logx.Init(logx.Config{
		Level:     cfg.Logger.Level,
		Format:    cfg.Logger.Format,
		AddSource: cfg.Logger.AddSource,
	})

	if _, err := InitDB(cfg.DB); err != nil {
		slog.Error("init db failed", "error", err)
		return err
	}
	if err := InitMigrations(); err != nil {
		slog.Error("init migrations failed", "error", err)
		return err
	}
	if err := validateProductionAdmin(cfg); err != nil {
		return err
	}
	if err := vectordb.Init(&cfg.VectorDB); err != nil {
		slog.Error("init vector db failed", "error", err)
		return err
	}

	// 启动任务调度器
	cronx.Init()

	wxwork.Init()
	if err := oidcclient.Init(context.Background()); err != nil {
		slog.Warn("init oidc at startup failed (will retry lazily on request)", "error", err)
	}
	return nil
}
