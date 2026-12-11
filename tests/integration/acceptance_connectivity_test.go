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

// Five read-only round trips distinguish observed request latency from SQL execution;
// no pg_stat permissions, infrastructure changes or credential/statement logs.
func TestIntegrationAcceptanceConnectivity(t *testing.T) {
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" {
		t.Fatal("isolated acknowledgement")
	}
	cfg, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv("TEST_" + k) }, config.Test)
	if e != nil || cfg.Name != "biho_live_test" || cfg.User != "biho_live_test_app" {
		t.Fatal("isolated configuration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cc, e := platform.ConnectionConfig(cfg)
	if e != nil {
		t.Fatal(e)
	}
	c, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal("isolated connectivity")
	}
	defer c.Close(context.Background())
	var db, role string
	if c.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role) != nil || db != cfg.Name || role != cfg.User {
		t.Fatal("actual identity")
	}
	var total time.Duration
	var server float64
	for range 5 {
		start := time.Now()
		var elapsed float64
		if e = c.QueryRow(ctx, "SELECT extract(epoch FROM clock_timestamp()-statement_timestamp())::double precision").Scan(&elapsed); e != nil {
			t.Fatal("bounded read-only query")
		}
		total += time.Since(start)
		server += elapsed
	}
	t.Logf("READ_ONLY_PROBE samples=5 mean_roundtrip_ms=%.2f mean_server_statement_ms=%.3f; synthetic idle probe, not load capacity", float64(total.Microseconds())/5000, server*200)
}
