package database

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
)

func newInferenceTaskTestDB(t *testing.T) *Database {
	t.Helper()

	if os.Getenv("POSTGRES_PASSWORD") == "" {
		t.Skip("PostgreSQL environment variables are not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cfg, err := config.LoadServer()
	if err != nil {
		t.Fatalf("load configuration: %v", err)
	}

	db, err := New(ctx, cfg.Database)
	if err != nil {
		t.Fatalf("connect to database: %v", err)
	}

	t.Cleanup(db.Close)

	return db
}
