//go:build integration

package integration_test

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A separate read-only receipt remains available when a long integration case
// stops on availability. It never resets data or masks that case's failure.
func TestIntegrationFeedFinancialAudit(t *testing.T) {
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" {
		t.Fatal("ack")
	}
	expected, e := os.ReadFile("/private/tmp/biho-feed-before.sha256")
	if e != nil || len(strings.TrimSpace(string(expected))) != 64 {
		t.Fatal("current run fingerprint required")
	}
	cfg, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv("TEST_MIGRATION_" + k) }, config.Test)
	if e != nil || cfg.Name != "biho_live_test" || cfg.User != "biho_live_test_migrator" {
		t.Fatal("guard")
	}
	cc, e := platform.ConnectionConfig(cfg)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	op, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal("operator")
	}
	defer op.Close(context.Background())
	var db, role string
	if op.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role) != nil || db != cfg.Name || role != cfg.User {
		t.Fatal("actual guard")
	}
	got := messengerFinancialReceipt(t, ctx, op)
	if got != string(expected) {
		t.Fatal("financial records changed")
	}
	var clean bool
	if e = op.QueryRow(ctx, "SELECT NOT app.call_money_enabled() AND NOT EXISTS(SELECT 1 FROM app.feed_posts) AND NOT EXISTS(SELECT 1 FROM app.delivery_assets WHERE purpose='feed_image') AND NOT EXISTS(SELECT 1 FROM app.notifications WHERE kind='feed_event')").Scan(&clean); e != nil || !clean {
		t.Fatal("fixture recovery or billing gate mismatch", e)
	}
	paths, e := filepath.Glob(filepath.Join(os.TempDir(), "biho-feed-fixture-*.json"))
	if e != nil || len(paths) != 0 {
		t.Fatal("fixture manifests retained")
	}
	t.Log("PASS exact Feed fixture recovery, monetary gate unchanged and14 financial tables unchanged SHA256=" + got)
}
