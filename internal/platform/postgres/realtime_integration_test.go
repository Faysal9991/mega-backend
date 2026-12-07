//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"
)

func TestIntegrationPersonalRealtimeSchema(t *testing.T) {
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
		t.Fatal("authenticated isolated guard")
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = m.provider.DownTo(ctx, 18); e != nil {
		t.Fatal("unused19 rollback", e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if v, e := m.Version(ctx); e != nil || v != 23 {
		t.Fatal("latest19")
	}
	var safe bool
	if e = m.db.QueryRowContext(ctx, "SELECT NOT has_table_privilege('biho_live_test_app','app.notifications','DELETE') AND NOT has_column_privilege('biho_live_test_app','app.notifications','payload','UPDATE') AND has_column_privilege('biho_live_test_app','app.notifications','read_at','UPDATE') AND has_function_privilege('biho_live_test_app','app.notification_fanout_step(text,text)','EXECUTE')").Scan(&safe); e != nil || !safe {
		t.Fatal("least privilege schema", e)
	}

	const fixture = "b1b01900000000000000000000000001"
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.identity_accounts(id) VALUES($1)", fixture); e != nil {
		t.Fatal(e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if _, e = m.db.ExecContext(clean, "DELETE FROM app.identity_accounts WHERE id=$1", fixture); e != nil {
			t.Error("exact schema fixture cleanup", e)
		}
	}()
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.notifications(id,account_id,kind,reference) VALUES($1,$1,'account_event',$1)", fixture); e != nil {
		t.Fatal(e)
	}
	if _, e = m.provider.DownTo(ctx, 18); e == nil {
		t.Fatal("retained inbox rollback accepted")
	}
	if v, e := m.Version(ctx); e != nil || v != 19 {
		t.Fatal("refused down changed schema")
	}
	t.Log("PASS isolated18→19, unused19→18→19, idempotent upgrade, narrow ACK/function privileges")
}
