package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/go-sql-driver/mysql"
)

func main() {
	if err := expireLease(); err != nil {
		log.Fatal(err)
	}
}

func expireLease() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("expected the fixture message ID")
	}
	id, err := strconv.ParseInt(os.Args[1], 10, 64)
	if err != nil || id <= 0 {
		return fmt.Errorf("invalid fixture message ID")
	}
	cfg, err := mysql.ParseDSN(os.Getenv("REPLY_TEST_MYSQL_DSN"))
	if err != nil || cfg.DBName == "" {
		return fmt.Errorf("REPLY_TEST_MYSQL_DSN must specify the browser fixture schema")
	}
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	result, err := db.ExecContext(ctx, `UPDATE t_channel_message_outbox SET lease_until = '2000-01-01 00:00:00'
		WHERE message_id = ? AND channel_type = 'ai_reply' AND send_status = 'sending' AND lease_token <> ''`, id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("expected one leased AI reply, updated %d", count)
	}
	return nil
}
