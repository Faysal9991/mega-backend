//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"
)

func TestIntegrationCommentSchema(t *testing.T) {
	cfg := followupSettings(t, "TEST_MIGRATION_", "biho_live_test_migrator")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	m, e := NewMigrator(cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	var db, role string
	if m.db.QueryRowContext(ctx, "SELECT current_database(),current_user").Scan(&db, &role) != nil || db != cfg.Name || role != cfg.User {
		t.Fatal("actual isolated guard")
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = m.provider.DownTo(ctx, 16); e != nil {
		t.Fatal("unused new migrations rollback refused; retained data must be reviewed", e)
	}
	if v, e := m.Version(ctx); e != nil || v != 16 {
		t.Fatal("older schema changed")
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal("idempotent upgrade", e)
	}
	const id = "b1b01718000000000000000000000001"
	const room = "b1b01718000000000000000000000002"
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.identity_accounts(id) VALUES($1)", id); e != nil {
		t.Fatal(e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 20*time.Second)
		defer done()
		for _, sql := range []string{"DELETE FROM app.live_comment_events WHERE room_id=$1", "DELETE FROM app.live_rooms WHERE id=$1", "DELETE FROM app.identity_accounts WHERE id=$2"} {
			if _, e = m.db.ExecContext(clean, "WITH fixture AS(SELECT $1::text,$2::text) "+sql, room, id); e != nil {
				t.Error("exact schema fixture cleanup")
				return
			}
		}
	}()
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.live_rooms(id,session_id,owner_id,kind,title,state,capacity,seats) VALUES($1,$1,$2,'audio','Synthetic comment schema','open',2,1)", room, id); e != nil {
		t.Fatal(e)
	}
	if _, e = m.db.ExecContext(ctx, "INSERT INTO app.live_comment_events(id,room_id,session_id,sequence,kind,sender_id) VALUES($1,$2,$2,1,'comment.unmuted',$1)", id, room); e != nil {
		t.Fatal(e)
	}
	if _, e = m.provider.DownTo(ctx, 17); e == nil {
		t.Fatal("retained event helper rollback accepted")
	}
	if v, e := m.Version(ctx); e != nil || v != 18 {
		t.Fatal("refused down changed schema")
	}
	var safe bool
	if e = m.db.QueryRowContext(ctx, "SELECT NOT has_table_privilege('biho_live_test_app','app.delivery_outbox','DELETE') AND has_function_privilege('biho_live_test_app','app.prune_expired_comment_outbox(text,integer)','EXECUTE') AND (SELECT bool_and(NOT package_safe) FROM app.access_capabilities WHERE action IN('room.comment.mute','room.comment.delete'))").Scan(&safe); e != nil || !safe {
		t.Fatal("least privilege/non-package-safe invariant")
	}
	t.Log("PASS unused17/18 down/up without resetting earlier schema; retained18 rollback refusal; no blanket outbox DELETE; dedicated powers non-package-safe")
}
