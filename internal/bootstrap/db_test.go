package bootstrap

import (
	"testing"

	"reply/internal/pkg/config"
)

func TestInitDB_UnsupportedType(t *testing.T) {
	t.Parallel()

	_, err := InitDB(config.DBConfig{
		Type: "oracle",
		DSN:  "test",
	})
	if err == nil {
		t.Fatal("expected error for unsupported db type, got nil")
	}
}
