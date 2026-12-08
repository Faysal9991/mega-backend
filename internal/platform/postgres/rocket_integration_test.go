//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"
)

func TestIntegrationRocketSchema(t *testing.T) {
	cfg := followupSettings(t, "TEST_MIGRATION_", "biho_live_test_migrator")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	m, e := NewMigrator(cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = m.provider.DownTo(ctx, 26); e != nil {
		t.Fatal("unused27 rollback", e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	v, e := m.Version(ctx)
	if e != nil || v != 27 {
		t.Fatal("latest27", e)
	}
	var safe bool
	if e = m.db.QueryRowContext(ctx, `SELECT NOT has_table_privilege('biho_live_test_app','app.effect_versions','UPDATE') AND NOT has_table_privilege('biho_live_test_app','app.effect_versions','DELETE') AND NOT EXISTS(SELECT 1 FROM app.access_capabilities WHERE action LIKE 'effects.%' AND package_safe) AND NOT EXISTS(SELECT 1 FROM app.access_role_permissions WHERE permission LIKE 'effects.%') AND NOT app.call_money_enabled()`).Scan(&safe); e != nil || !safe {
		t.Fatal("version/audit/default deny/money gate", e)
	}
	t.Log("PASS26→27 unused rollback/upgrade, immutable versions and protected capabilities; money disabled")
}
