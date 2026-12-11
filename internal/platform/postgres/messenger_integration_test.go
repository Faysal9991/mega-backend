//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"
)

func TestIntegrationMessengerSchema(t *testing.T) {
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
	if _, e = m.provider.DownTo(ctx, 21); e != nil {
		t.Fatal("unused22 rollback", e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if v, e := m.Version(ctx); e != nil || v != 27 {
		t.Fatal("latest27", e)
	}
	var safe bool
	if e = m.db.QueryRowContext(ctx, "SELECT NOT has_table_privilege('biho_live_test_app','app.messenger_reports','DELETE') AND NOT has_table_privilege('biho_live_test_app','app.messenger_events','UPDATE') AND NOT has_column_privilege('biho_live_test_app','app.messenger_edits','revision','UPDATE') AND (SELECT relpersistence='u' FROM pg_class WHERE oid='app.messenger_typing'::regclass)").Scan(&safe); e != nil || !safe {
		t.Fatal("private audit/ephemeral privileges", e)
	}
	const id = "b1b02200000000000000000000000001"
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.identity_accounts(id) VALUES($1)", id); e != nil {
		t.Fatal(e)
	}
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.messenger_commands(actor_id,key,fingerprint,result) VALUES($1,$1,'synthetic','{}')", id); e != nil {
		t.Fatal(e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if _, e = m.db.ExecContext(clean, "DELETE FROM app.messenger_commands WHERE actor_id=$1", id); e != nil {
			t.Error(e)
		}
		if _, e = m.db.ExecContext(clean, "DELETE FROM app.identity_accounts WHERE id=$1", id); e != nil {
			t.Error(e)
		}
	}()
	if _, e = m.provider.DownTo(ctx, 21); e == nil {
		t.Fatal("retained22 rollback allowed")
	}
	if v, e := m.Version(ctx); e != nil || v != 22 {
		t.Fatal("retained22 lost")
	}
	t.Log("PASS21→22, unused down/up, retained refusal, immutable event/audit metadata and UNLOGGED typing")
}
