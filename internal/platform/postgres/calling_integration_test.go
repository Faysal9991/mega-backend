//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"
)

func TestIntegrationCallingSchema(t *testing.T) {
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
	if _, e = m.provider.DownTo(ctx, 22); e != nil {
		t.Fatal("unused23 down", e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if v, e := m.Version(ctx); e != nil || v != 24 {
		t.Fatal("latest24", e)
	}
	var safe bool
	if e = m.db.QueryRowContext(ctx, `SELECT NOT has_table_privilege('biho_live_test_app','app.private_call_evidence','UPDATE') AND NOT has_table_privilege('biho_live_test_app','app.private_call_events','DELETE') AND NOT has_column_privilege('biho_live_test_app','app.private_call_segments','started_at','UPDATE') AND NOT EXISTS(SELECT 1 FROM app.access_role_permissions WHERE permission='calls.terminate') AND NOT(SELECT package_safe FROM app.access_capabilities WHERE action='calls.terminate')`).Scan(&safe); e != nil || !safe {
		t.Fatal("audit/default-deny privileges", e)
	}
	const id = "b1b02300000000000000000000000001"
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.identity_accounts(id) VALUES($1)", id); e != nil {
		t.Fatal(e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if _, e := m.db.ExecContext(clean, "DELETE FROM app.private_call_commands WHERE actor_id=$1", id); e != nil {
			t.Error(e)
		}
		if _, e := m.db.ExecContext(clean, "DELETE FROM app.identity_accounts WHERE id=$1", id); e != nil {
			t.Error(e)
		}
	}()
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.private_call_commands(actor_id,key,fingerprint,result) VALUES($1,$1,'synthetic','{}')", id); e != nil {
		t.Fatal(e)
	}
	if _, e = m.provider.DownTo(ctx, 22); e == nil {
		t.Fatal("retained rollback allowed")
	}
	if v, e := m.Version(ctx); e != nil || v != 23 {
		t.Fatal("retained schema lost")
	}
	t.Log("PASS22→23, unused down/up, retained refusal, immutable evidence/segment grants and default-deny termination")
}
