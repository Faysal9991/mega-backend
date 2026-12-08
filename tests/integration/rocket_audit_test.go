//go:build integration

package integration_test

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"os"
	"testing"
	"time"
)

func TestIntegrationRocketFinancialAudit(t *testing.T) {
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" {
		t.Fatal("isolated acknowledgement")
	}
	cfg, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv("TEST_MIGRATION_" + k) }, config.Test)
	if e != nil || cfg.Name != "biho_live_test" || cfg.User != "biho_live_test_migrator" {
		t.Fatal("isolated role")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cc, e := platform.ConnectionConfig(cfg)
	if e != nil {
		t.Fatal(e)
	}
	op, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal("isolated operator")
	}
	defer op.Close(context.Background())
	want, e := os.ReadFile("/private/tmp/biho-rocket-before.sha256")
	if e != nil {
		t.Fatal(e)
	}
	got := messengerFinancialReceipt(t, ctx, op)
	if string(want) != got {
		t.Fatal("financial fingerprint changed")
	}
	var clean bool
	e = op.QueryRow(ctx, `SELECT NOT app.call_money_enabled() AND NOT EXISTS(SELECT 1 FROM app.effect_catalog) AND NOT EXISTS(SELECT 1 FROM app.effect_versions) AND NOT EXISTS(SELECT 1 FROM app.room_effect_events) AND NOT EXISTS(SELECT 1 FROM app.effect_streams) AND NOT EXISTS(SELECT 1 FROM app.event_effect_links) AND NOT EXISTS(SELECT 1 FROM app.delivery_assets WHERE purpose='room_effect') AND NOT EXISTS(SELECT 1 FROM app.delivery_outbox WHERE topic IN('room_effect','gift_effect'))`).Scan(&clean)
	if e != nil || !clean {
		t.Fatal("Rocket fixture recovery/monetary gate", e)
	}
	t.Log("PASS exact Rocket fixture recovery and14 financial tables unchanged SHA256=" + got)
}
