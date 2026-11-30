package bootstrap

import (
	"strings"
	"testing"

	"reply/internal/pkg/config"
	"reply/internal/pkg/constants"
)

func TestProductionConfigRejectsPublicBootstrapCredentials(t *testing.T) {
	cfg := &config.Config{Server: config.ServerConfig{Production: true}}
	if err := validateProductionConfig(cfg); err == nil {
		t.Fatal("production config accepted missing signing secret")
	}
	cfg.CustomerSession.Secret = strings.Repeat("fixture-session-secret", 2)
	cfg.Auth.BootstrapAdminPassword = constants.BootstrapAdminPassword
	if err := validateProductionConfig(cfg); err == nil {
		t.Fatal("production config accepted the local bootstrap password")
	}
	cfg.Auth.BootstrapAdminPassword = "test-only-bootstrap-password"
	if err := validateProductionConfig(cfg); err != nil {
		t.Fatal(err)
	}
}
