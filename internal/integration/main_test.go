//go:build integration

// Package integration runs tests against a real PostgreSQL database, with the
// real SQL migrations, to cover what the in-memory SQLite unit tests cannot:
// partial unique indexes, CHECK constraints, row locks (FOR UPDATE) and
// Postgres-specific SQL.
//
// Run with a server whose user may create databases:
//
//	TEST_DATABASE_URL=postgres://postgres:secret@localhost:5432/postgres?sslmode=disable \
//	  go test -tags=integration ./internal/integration/...
//
// Each run creates a throw-away database, migrates it and drops it afterwards.
// Without TEST_DATABASE_URL the tests are skipped.
package integration

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"be-ayaka/internal/adapter/database"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	db    *gorm.DB
	sqlDB *sql.DB
)

func TestMain(m *testing.M) {
	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		fmt.Println("TEST_DATABASE_URL not set: skipping integration tests")
		os.Exit(0)
	}
	code, err := run(m, adminURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "integration setup:", err)
		os.Exit(1)
	}
	os.Exit(code)
}

func run(m *testing.M, adminURL string) (int, error) {
	ctx := context.Background()
	name := fmt.Sprintf("ayaka_it_%d", time.Now().UnixNano())

	admin, err := gorm.Open(postgres.Open(adminURL), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		return 0, fmt.Errorf("connect admin database: %w", err)
	}
	adminSQL, _ := admin.DB()
	defer adminSQL.Close()

	if err := admin.Exec("CREATE DATABASE " + name).Error; err != nil {
		return 0, fmt.Errorf("create test database: %w", err)
	}
	defer func() {
		_ = admin.Exec("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)").Error
	}()

	testURL, err := withDatabase(adminURL, name)
	if err != nil {
		return 0, err
	}
	db, err = gorm.Open(postgres.Open(testURL), &gorm.Config{
		Logger:         logger.Discard,
		TranslateError: true, // same as production
		NowFunc:        func() time.Time { return time.Now().UTC() },
	})
	if err != nil {
		return 0, fmt.Errorf("connect test database: %w", err)
	}
	sqlDB, _ = db.DB()
	defer sqlDB.Close()

	if err := migrateUp(ctx); err != nil {
		return 0, err
	}
	return m.Run(), nil
}

func migrateUp(ctx context.Context) error {
	m, err := database.NewMigrator(sqlDB)
	if err != nil {
		return err
	}
	return m.Up(ctx, slog.New(slog.DiscardHandler))
}

// withDatabase returns dsn pointing at database name.
func withDatabase(dsn, name string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasPrefix(u.Scheme, "postgres") {
		return "", fmt.Errorf("TEST_DATABASE_URL must be a postgres:// URL")
	}
	u.Path = "/" + name
	return u.String(), nil
}

// truncate empties the given tables between tests.
func truncate(t *testing.T, tables ...string) {
	t.Helper()
	if err := db.Exec("TRUNCATE " + strings.Join(tables, ", ") + " CASCADE").Error; err != nil {
		t.Fatalf("truncate: %v", err)
	}
}
