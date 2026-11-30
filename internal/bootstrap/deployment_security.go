package bootstrap

import (
	"errors"
	"strings"

	"reply/internal/pkg/config"
	"reply/internal/pkg/constants"
	"reply/internal/repositories"

	"github.com/mlogclub/simple/sqls"
	"golang.org/x/crypto/bcrypt"
)

func validateProductionConfig(cfg *config.Config) error {
	password := cfg.Auth.BootstrapAdminPassword
	if password != "" && (len(strings.TrimSpace(password)) < 12 || len(password) > 72 || password == constants.BootstrapAdminPassword) {
		return errors.New("REPLY_BOOTSTRAP_ADMIN_PASSWORD must contain 12 to 72 bytes and differ from the local demo password")
	}
	if cfg.Server.Production && len(strings.TrimSpace(cfg.CustomerSession.Secret)) < 32 {
		return errors.New("production requires CUSTOMER_SESSION_SECRET with at least 32 characters")
	}
	return nil
}

func validateProductionAdmin(cfg *config.Config) error {
	if !cfg.Server.Production {
		return nil
	}
	admin := repositories.UserRepository.FindOne(sqls.DB(), sqls.NewCnd().Eq("username", constants.BootstrapAdminUsername))
	if admin == nil || bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte(constants.BootstrapAdminPassword)) != nil {
		return nil
	}
	return errors.New("production startup blocked by the local bootstrap password; change it from an isolated local instance before enabling production")
}
