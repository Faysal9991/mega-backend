//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"
)

func TestIntegrationPackageVisualSchema(t *testing.T) {
	cfg := followupSettings(t, "TEST_MIGRATION_", "biho_live_test_migrator")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	m, e := NewMigrator(cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	var db, role string
	if e = m.db.QueryRowContext(ctx, "SELECT current_database(),current_user").Scan(&db, &role); e != nil || db != "biho_live_test" || role != "biho_live_test_migrator" {
		t.Fatal("isolated identity guard")
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal("idempotent upgrade", e)
	}
	if v, e := m.Version(ctx); e != nil || v != 19 {
		t.Fatal("schema16", e)
	}
	const fixture = "b1b01500000000000000000000000001"
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.identity_accounts(id) VALUES($1)", fixture); e != nil {
		t.Fatal(e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		tx, e := m.db.BeginTx(clean, nil)
		if e != nil {
			t.Error(e)
			return
		}
		defer tx.Rollback()
		for _, sql := range []string{"DELETE FROM app.package_visual_versions WHERE package_id=$1", "DELETE FROM app.package_catalog WHERE id=$1", "DELETE FROM app.identity_accounts WHERE id=$1"} {
			if _, e = tx.ExecContext(clean, sql, fixture); e != nil {
				t.Error(e)
				return
			}
		}
		if e = tx.Commit(); e != nil {
			t.Error(e)
		}
	}()
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.package_catalog(id,code) VALUES($1,'synthetic_schema15')", fixture); e != nil {
		t.Fatal(e)
	}
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.package_visual_versions(id,package_id,priority,bubble_color,actor_id,reason) VALUES($1,$1,0,'',$1,'Synthetic retained visual history')", fixture); e != nil {
		t.Fatal(e)
	}
	if _, e = m.provider.DownTo(ctx, 14); e == nil {
		t.Fatal("retained visual rollback accepted")
	}
	if v, e := m.Version(ctx); e != nil || v != 15 {
		t.Fatal("refused migration15 rollback changed version", e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal("restore schema16", e)
	}
	var immutable bool
	if e = m.db.QueryRowContext(ctx, "SELECT bool_and(has_table_privilege('biho_live_test_app',name,'SELECT') AND has_table_privilege('biho_live_test_app',name,'INSERT') AND NOT has_table_privilege('biho_live_test_app',name,'UPDATE') AND NOT has_table_privilege('biho_live_test_app',name,'DELETE')) FROM unnest(ARRAY['app.package_visual_versions','app.package_visual_assets','app.package_admin_grants','app.package_grant_operations']) name").Scan(&immutable); e != nil || !immutable {
		t.Fatal("runtime immutable history privileges", e)
	}
}

// Only the new, unused migration is rolled back. Its own retained-data guards
// refuse any history; older schema/data and financial records are preserved.
func TestIntegrationUnusedPackageVisualUpgrade(t *testing.T) {
	cfg := followupSettings(t, "TEST_MIGRATION_", "biho_live_test_migrator")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	m, e := NewMigrator(cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	var db, role string
	if e = m.db.QueryRowContext(ctx, "SELECT current_database(),current_user").Scan(&db, &role); e != nil || db != "biho_live_test" || role != "biho_live_test_migrator" {
		t.Fatal("isolated target guard")
	}
	if _, e = m.provider.DownTo(ctx, 14); e != nil {
		t.Fatal("unused migration rollback refused; retained data must be reviewed", e)
	}
	if v, e := m.Version(ctx); e != nil || v != 14 {
		t.Fatal("previous version", e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal("upgrade15", e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal("idempotent15", e)
	}
	if v, e := m.Version(ctx); e != nil || v != 19 {
		t.Fatal("latest version", e)
	}
	var indexed bool
	if e = m.db.QueryRowContext(ctx, "SELECT to_regclass('app.package_entitlement_account_history') IS NOT NULL").Scan(&indexed); e != nil || !indexed {
		t.Fatal("grant history account index", e)
	}
	var allowed bool
	if e = m.db.QueryRowContext(ctx, "SELECT has_column_privilege('biho_live_test_app','app.delivery_assets','format','UPDATE') AND has_column_privilege('biho_live_test_app','app.delivery_assets','frame_count','UPDATE') AND has_column_privilege('biho_live_test_app','app.delivery_assets','duration_ms','UPDATE') AND has_column_privilege('biho_live_test_app','app.delivery_assets','transparent','UPDATE')").Scan(&allowed); e != nil || !allowed {
		t.Fatal("metadata writer grants", e)
	}
}

func TestIntegrationSVGASchema(t *testing.T) {
	cfg := followupSettings(t, "TEST_MIGRATION_", "biho_live_test_migrator")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	m, e := NewMigrator(cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	var db, role string
	if e = m.db.QueryRowContext(ctx, "SELECT current_database(),current_user").Scan(&db, &role); e != nil || db != cfg.Name || role != cfg.User {
		t.Fatal("isolated identity guard")
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	const account = "b1b01600000000000000000000000001"
	const asset = "b1b01600000000000000000000000002"
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.identity_accounts(id) VALUES($1)", account); e != nil {
		t.Fatal(e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 15*time.Second)
		defer done()
		if _, e := m.db.ExecContext(clean, "DELETE FROM app.delivery_assets WHERE id=$1", asset); e != nil {
			t.Error(e)
		}
		if _, e := m.db.ExecContext(clean, "DELETE FROM app.identity_accounts WHERE id=$1", account); e != nil {
			t.Error(e)
		}
	}()
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.delivery_assets(id,owner_id,target_id,purpose,object_key,declared_type,declared_size,checksum) VALUES($1,$2,$2,'avatar','synthetic-schema16/'||$1,'application/x-svga',1,'synthetic metadata')", asset, account); e != nil {
		t.Fatal(e)
	}
	if _, e = m.provider.DownTo(ctx, 15); e == nil {
		t.Fatal("retained SVGA intent rollback accepted")
	}
	if v, e := m.Version(ctx); e != nil || v != 16 {
		t.Fatal("retained schema16 lost", e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal("restore latest", e)
	}
	var permitted bool
	if e = m.db.QueryRowContext(ctx, "SELECT has_column_privilege('biho_live_test_app','app.delivery_assets','processing_profile','UPDATE') AND has_column_privilege('biho_live_test_app','app.delivery_assets','overlay_eligible','UPDATE')").Scan(&permitted); e != nil || !permitted {
		t.Fatal("metadata write privileges", e)
	}
}
