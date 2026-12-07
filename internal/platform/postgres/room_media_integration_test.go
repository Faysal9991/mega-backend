//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"
)

// Upgrade and refusal checks retain existing data; no down-to-zero/reset.
func TestIntegrationRoomMediaSchema(t *testing.T) {
	cfg := followupSettings(t, "TEST_MIGRATION_", "biho_live_test_migrator")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	m, e := NewMigrator(cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	var db, role string
	if e := m.db.QueryRowContext(ctx, "SELECT current_database(),current_user").Scan(&db, &role); e != nil || db != "biho_live_test" || role != "biho_live_test_migrator" {
		t.Fatal("isolated identity guard")
	}
	if e := m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if e := m.Up(ctx); e != nil {
		t.Fatal("idempotent upgrade", e)
	}
	if version, e := m.Version(ctx); e != nil || version != 22 {
		t.Fatal("schema16", e)
	}
	const fixture = "b1b01314000000000000000000000001"
	if _, e := m.db.ExecContext(ctx, "INSERT INTO app.identity_accounts(id) VALUES($1)", fixture); e != nil {
		t.Fatal("synthetic schema fixture", e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 15*time.Second)
		defer done()
		if _, e := m.db.ExecContext(clean, "DELETE FROM app.identity_accounts WHERE id=$1", fixture); e != nil {
			t.Error("tracked fixture cleanup", e)
		}
	}()
	if _, e := m.db.ExecContext(ctx, "INSERT INTO app.live_activity_evidence_versions(account_id,revision) VALUES($1,1)", fixture); e != nil {
		t.Fatal(e)
	}
	if _, e := m.provider.DownTo(ctx, 13); e == nil {
		t.Fatal("retained evidence revision rollback accepted")
	}
	if version, e := m.Version(ctx); e != nil || version != 14 {
		t.Fatal("failed rollback changed version", e)
	}
	// Unused migration15 may have rolled back before retained revision14 refused.
	if e := m.Up(ctx); e != nil {
		t.Fatal("restore latest additive schema", e)
	}
	var readonly bool
	if e := m.db.QueryRowContext(ctx, "SELECT has_table_privilege('biho_live_test_app','app.live_media_observations','SELECT') AND has_table_privilege('biho_live_test_app','app.live_media_observations','INSERT') AND NOT has_table_privilege('biho_live_test_app','app.live_media_observations','UPDATE') AND NOT has_table_privilege('biho_live_test_app','app.live_media_intervals','DELETE')").Scan(&readonly); e != nil || !readonly {
		t.Fatal("immutable runtime evidence privileges", e)
	}
}
