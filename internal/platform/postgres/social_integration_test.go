//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"
)

func TestIntegrationSocialSchema(t *testing.T) {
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
	if _, e = m.provider.DownTo(ctx, 20); e != nil {
		t.Fatal("unused social rollback", e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if v, e := m.Version(ctx); e != nil || v != 23 {
		t.Fatal("latest social schema", e)
	}
	var safe bool
	if e = m.db.QueryRowContext(ctx, "SELECT NOT has_table_privilege('biho_live_test_app','app.social_block_history','UPDATE') AND NOT has_table_privilege('biho_live_test_app','app.social_block_history','DELETE') AND NOT has_table_privilege('biho_live_test_app','app.social_counts','UPDATE') AND NOT has_column_privilege('biho_live_test_app','app.notifications','expires_at','UPDATE') AND has_function_privilege('biho_live_test_app','app.social_suppress_notifications(text,text)','EXECUTE')").Scan(&safe); e != nil || !safe {
		t.Fatal("narrow privileges", e)
	}
	const fixture = "b1b02100000000000000000000000001"
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.identity_accounts(id) VALUES($1)", fixture); e != nil {
		t.Fatal(e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if _, e = m.db.ExecContext(clean, "DELETE FROM app.identity_accounts WHERE id=$1", fixture); e != nil {
			t.Error("exact fixture cleanup", e)
		}
	}()
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.social_privacy(account_id) VALUES($1)", fixture); e != nil {
		t.Fatal(e)
	}
	if _, e = m.provider.DownTo(ctx, 20); e == nil {
		t.Fatal("retained privacy rollback allowed")
	}
	if v, e := m.Version(ctx); e != nil || v != 21 {
		t.Fatal("retained schema changed")
	}
	t.Log("PASS schema20→21, unused down/up, retained refusal, narrow history/counter/notification privileges")
}
