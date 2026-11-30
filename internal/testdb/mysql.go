package testdb

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"os"
	"testing"
	"time"

	driver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// DSN creates an isolated schema on the configured test server and registers its cleanup.
func DSN(t testing.TB) string {
	t.Helper()
	dsn := os.Getenv("REPLY_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set REPLY_TEST_MYSQL_DSN to run MySQL integration tests")
	}
	cfg, err := driver.ParseDSN(dsn)
	if err != nil {
		t.Fatal("invalid REPLY_TEST_MYSQL_DSN")
	}
	cfg.DBName = ""
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatalf("open MySQL test server: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close() })

	random := make([]byte, 12)
	if _, err := rand.Read(random); err != nil {
		t.Fatalf("generate MySQL test schema name: %v", err)
	}
	name := "reply_test_" + hex.EncodeToString(random)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name+" CHARACTER SET utf8mb4"); err != nil {
		t.Fatalf("create MySQL test schema: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(ctx, "DROP DATABASE "+name); err != nil {
			t.Errorf("drop MySQL test schema: %v", err)
		}
	})
	cfg.DBName = name
	cfg.ParseTime = true
	return cfg.FormatDSN()
}

func Open(t testing.TB, cfg *gorm.Config) (*gorm.DB, error) {
	t.Helper()
	db, err := gorm.Open(mysql.Open(DSN(t)), cfg)
	if err != nil {
		return nil, err
	}
	conn, err := db.DB()
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() { _ = conn.Close() })
	return db, nil
}
