//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"
)

func TestIntegrationEventsSchema(t *testing.T) {
	cfg := followupSettings(t, "TEST_MIGRATION_", "biho_live_test_migrator")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	m, e := NewMigrator(cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = m.provider.DownTo(ctx, 25); e != nil {
		t.Fatal("unused26 rollback", e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	v, e := m.Version(ctx)
	if e != nil || v != 26 {
		t.Fatal("latest26", e)
	}
	var safe bool
	if e = m.db.QueryRowContext(ctx, `SELECT NOT has_table_privilege('biho_live_test_app','app.event_audit','UPDATE') AND NOT has_table_privilege('biho_live_test_app','app.event_audit','DELETE') AND NOT has_table_privilege('biho_live_test_app','app.event_commands','UPDATE') AND NOT EXISTS(SELECT 1 FROM app.access_capabilities WHERE action LIKE 'events.%' AND package_safe) AND NOT EXISTS(SELECT 1 FROM app.access_role_permissions WHERE permission LIKE 'events.%') AND NOT app.call_money_enabled()`).Scan(&safe); e != nil || !safe {
		t.Fatal("immutable audit/default deny/monetary disabled", e)
	}
	const auditID = "b1b02600000000000000000000000001"
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.event_audit(id,action,reason,details) VALUES($1,'fixture','retention_test','{}')", auditID); e != nil {
		t.Fatal(e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 15*time.Second)
		defer done()
		if _, e := m.db.ExecContext(clean, "DELETE FROM app.event_audit WHERE id=$1", auditID); e != nil {
			t.Error(e)
		}
	}()
	if _, e = m.provider.DownTo(ctx, 25); e == nil {
		t.Fatal("retained26 rollback allowed")
	}
	if v, e = m.Version(ctx); e != nil || v != 26 {
		t.Fatal("retained26 lost", e)
	}
	t.Log("PASS25→26 unused rollback/upgrade, retained rollback refusal and protected append-only audit/default-deny capabilities; money disabled")
}
