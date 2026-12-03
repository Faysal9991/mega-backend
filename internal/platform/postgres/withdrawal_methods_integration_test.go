//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"
)

func TestIntegrationWithdrawalMethodSchema(t *testing.T) {
	cfg := followupSettings(t, "TEST_MIGRATION_", "biho_live_test_migrator")
	ctx, done := context.WithTimeout(context.Background(), 90*time.Second)
	defer done()
	m, e := NewMigrator(cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	var db, role string
	if e = m.db.QueryRowContext(ctx, "SELECT current_database(),current_user").Scan(&db, &role); e != nil || db != cfg.Name || role != cfg.User {
		t.Fatal("authenticated isolated guard")
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = m.provider.DownTo(ctx, 19); e != nil {
		t.Fatal("unused20 rollback", e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	var safe bool
	if e = m.db.QueryRowContext(ctx, "SELECT NOT package_safe AND NOT has_table_privilege('biho_live_test_app','app.withdrawal_receiver_snapshots','UPDATE') AND NOT has_table_privilege('biho_live_test_app','app.withdrawal_method_versions','UPDATE') AND NOT EXISTS(SELECT 1 FROM app.access_role_permissions WHERE permission='withdrawals.methods.manage') FROM app.access_capabilities WHERE action='withdrawals.methods.manage'").Scan(&safe); e != nil || !safe {
		t.Fatal("default-deny immutable privacy schema", e)
	}
	const id = "b1b02000000000000000000000000001"
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.withdrawal_methods(id,slug) VALUES($1,'schema_fixture')", id); e != nil {
		t.Fatal(e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if _, e = m.db.ExecContext(clean, "DELETE FROM app.withdrawal_methods WHERE id=$1", id); e != nil {
			t.Error("exact method fixture cleanup", e)
		}
	}()
	if _, e = m.provider.DownTo(ctx, 19); e == nil {
		t.Fatal("retained20 rollback accepted")
	}
	if v, e := m.Version(ctx); e != nil || v != 20 {
		t.Fatal("retained20 lost")
	}
	t.Log("PASS isolated19→20, unused20 down/up, idempotent upgrade, retained-data refusal, default-deny/non-package-safe and narrow snapshot privileges")
}
