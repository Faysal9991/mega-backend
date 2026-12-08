//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"
)

func TestIntegrationFeedSchema(t *testing.T) {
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
	if _, e = m.provider.DownTo(ctx, 24); e != nil {
		t.Fatal("unused25 down", e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if v, e := m.Version(ctx); e != nil || v != 25 {
		t.Fatal("latest25", e)
	}
	var safe bool
	if e = m.db.QueryRowContext(ctx, `SELECT NOT has_table_privilege('biho_live_test_app','app.feed_edits','UPDATE') AND NOT has_column_privilege('biho_live_test_app','app.feed_posts','reaction_count','UPDATE') AND NOT EXISTS(SELECT 1 FROM app.access_capabilities WHERE action LIKE 'feed.%' AND package_safe) AND NOT EXISTS(SELECT 1 FROM app.access_role_permissions WHERE permission LIKE 'feed.%')`).Scan(&safe); e != nil || !safe {
		t.Fatal("history/counters/protected capabilities", e)
	}
	const actor = "b1b02500000000000000000000000001"
	const post = "b1b02500000000000000000000000002"
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.identity_accounts(id) VALUES($1)", actor); e != nil {
		t.Fatal(e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 15*time.Second)
		defer done()
		if _, e = m.db.ExecContext(clean, "DELETE FROM app.feed_posts WHERE id=$1", post); e != nil {
			t.Error(e)
		}
		if _, e = m.db.ExecContext(clean, "DELETE FROM app.identity_accounts WHERE id=$1", actor); e != nil {
			t.Error(e)
		}
	}()
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.feed_posts(id,author_id,body) VALUES($1,$2,'Synthetic schema fixture')", post, actor); e != nil {
		t.Fatal(e)
	}
	if _, e = m.provider.DownTo(ctx, 24); e == nil {
		t.Fatal("retained25 down permitted")
	}
	if v, e := m.Version(ctx); e != nil || v != 25 {
		t.Fatal("retained25 lost")
	}
	t.Log("PASS24→25 unused rollback/upgrade, retained refusal, immutable history/counter grants and default-deny moderation")
}
