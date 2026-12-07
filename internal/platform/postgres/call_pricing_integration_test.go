//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"
)

func TestIntegrationCallPricingSchema(t *testing.T) {
	cfg := followupSettings(t, "TEST_MIGRATION_", "biho_live_test_migrator")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	m, e := NewMigrator(cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	var db, role string
	if m.db.QueryRowContext(ctx, "SELECT current_database(),current_user").Scan(&db, &role) != nil || db != cfg.Name || role != cfg.User {
		t.Fatal("isolated guard")
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = m.provider.DownTo(ctx, 23); e != nil {
		t.Fatal("unused down24", e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if v, e := m.Version(ctx); e != nil || v != 24 {
		t.Fatal("latest24")
	}
	var safe bool
	if e = m.db.QueryRowContext(ctx, `SELECT NOT app.call_money_enabled() AND NOT has_table_privilege('biho_live_test_app','app.call_price_versions','UPDATE') AND NOT has_table_privilege('biho_live_test_app','app.call_billing_events','DELETE') AND NOT has_table_privilege('biho_live_test_app','app.call_billing_snapshots','UPDATE') AND NOT EXISTS(SELECT 1 FROM app.access_capabilities WHERE action IN('calls.pricing.read','calls.pricing.write') AND package_safe) AND NOT EXISTS(SELECT 1 FROM app.call_price_versions WHERE actor_id IS NULL AND (rate IS NOT NULL OR charges_requested))`).Scan(&safe); e != nil || !safe {
		t.Fatal("hard gate/immutable grants/unconfigured seeds", e)
	}
	const actor = "b1b02400000000000000000000000001"
	const version = "b1b02400000000000000000000000002"
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.identity_accounts(id) VALUES($1)", actor); e != nil {
		t.Fatal(e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 15*time.Second)
		defer done()
		if _, e = m.db.ExecContext(clean, "DELETE FROM app.call_price_versions WHERE id=$1", version); e != nil {
			t.Error(e)
		}
		if _, e = m.db.ExecContext(clean, "DELETE FROM app.identity_accounts WHERE id=$1", actor); e != nil {
			t.Error(e)
		}
	}()
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.call_price_versions(id,call_type,revision,previous_id,rate,charges_requested,actor_id,reason) VALUES($1,'audio',2,'00000000000000000000000000002401',100,true,$2,'Synthetic schema fixture')", version, actor); e != nil {
		t.Fatal(e)
	}
	if _, e = m.provider.DownTo(ctx, 23); e == nil {
		t.Fatal("retained24 rollback permitted")
	}
	if v, e := m.Version(ctx); e != nil || v != 24 {
		t.Fatal("retained24 lost")
	}
	t.Log("PASS23→24, unused down/up, retained refusal, hard money gate and append-only grants")
}
