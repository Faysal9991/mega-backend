//go:build integration

package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Read-only receipt for the acknowledged isolated database. Logs contain only
// counts and full-row hashes, never account identifiers, credentials or row data.
func TestIntegrationFinalizationAudit(t *testing.T) {
	cfg := followupSettings(t, "TEST_MIGRATION_", "biho_live_test_migrator")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cc, e := ConnectionConfig(cfg)
	if e != nil {
		t.Fatal("isolated configuration unavailable")
	}
	c, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal(safeFailure("audit connect", e))
	}
	defer c.Close(context.Background())
	var db, role string
	if e = c.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role); e != nil || db != cfg.Name || role != cfg.User {
		t.Fatal("authenticated isolated audit guard")
	}
	tx, e := c.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		t.Fatal(safeFailure("read-only audit", e))
	}
	defer tx.Rollback(context.Background())
	names := []string{"wallet_accounts", "economy_policies", "economy_commands", "wallet_operations", "wallet_entries", "wallet_withdrawals", "wallet_withdrawal_events", "room_gifts", "package_purchases", "package_profit", "package_financial_policies", "identity_accounts", "profiles", "package_catalog", "package_visual_versions", "package_admin_grants", "package_grant_operations", "delivery_assets", "live_rooms"}
	var commentsInstalled bool
	if e = tx.QueryRow(ctx, "SELECT to_regclass('app.live_comment_events') IS NOT NULL").Scan(&commentsInstalled); e != nil {
		t.Fatal(safeFailure("comment schema audit", e))
	}
	if commentsInstalled {
		names = append(names, "live_comment_streams", "live_room_comments", "live_comment_events", "live_comment_commands", "live_comment_mutes")
	}

	var personalInstalled bool
	if e = tx.QueryRow(ctx, "SELECT to_regclass('app.ws_connections') IS NOT NULL").Scan(&personalInstalled); e != nil {
		t.Fatal(safeFailure("personal schema audit", e))
	}
	if personalInstalled {
		names = append(names, "ws_connections", "notifications", "push_devices", "notification_preferences")
	}

	var methodsInstalled bool
	if e = tx.QueryRow(ctx, "SELECT to_regclass('app.withdrawal_receiver_snapshots') IS NOT NULL").Scan(&methodsInstalled); e != nil {
		t.Fatal(safeFailure("method schema audit", e))
	}
	if methodsInstalled {
		names = append(names, "withdrawal_methods", "withdrawal_method_versions", "withdrawal_receiver_snapshots")
	}
	for _, name := range names {
		rows, e := tx.Query(ctx, "SELECT to_jsonb(t)::text FROM app."+name+" t ORDER BY to_jsonb(t)::text LIMIT 10001")
		if e != nil {
			t.Fatal(safeFailure("bounded audit read", e))
		}
		h := sha256.New()
		count := 0
		for rows.Next() {
			var row string
			if e = rows.Scan(&row); e != nil {
				rows.Close()
				t.Fatal(safeFailure("audit scan", e))
			}
			count++
			h.Write([]byte(row))
			h.Write([]byte{'\n'})
		}
		rows.Close()
		if e = rows.Err(); e != nil {
			t.Fatal(safeFailure("audit rows", e))
		}
		if count > 10000 {
			t.Fatal("receipt dataset exceeds bounded isolated audit")
		}
		t.Logf("receipt table=%s rows=%d sha256=%s", name, count, hex.EncodeToString(h.Sum(nil)))
	}
	var differences, otherTransactions int
	var lockColumns, evidenceTriggers int
	if e = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM information_schema.columns WHERE table_schema='app' AND table_name='live_rooms' AND column_name IN('locked','lock_actor_id','lock_changed_at','lock_revision')),(SELECT count(*) FROM pg_trigger g JOIN pg_class c ON c.oid=g.tgrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='app' AND g.tgname='activity_evidence_revision' AND g.tgenabled<>'D')`).Scan(&lockColumns, &evidenceTriggers); e != nil || lockColumns != 4 || evidenceTriggers != 6 {
		t.Fatal("migration13/14 schema guards", lockColumns, evidenceTriggers)
	}
	var counts []byte
	if e = tx.QueryRow(ctx, `SELECT jsonb_build_object('sessions',(SELECT count(*) FROM app.identity_sessions),'installations',(SELECT count(*) FROM app.identity_installations),'google_identities',(SELECT count(*) FROM app.identity_google),'rate_buckets',(SELECT count(*) FROM app.identity_rate_limits),'roles',(SELECT count(*) FROM app.access_roles),'assignments',(SELECT count(*) FROM app.access_assignments),'owners',(SELECT count(*) FROM app.access_owners),'audits',(SELECT count(*) FROM app.access_audit),'agencies',(SELECT count(*) FROM app.agencies),'associations',(SELECT count(*) FROM app.agency_host_associations),'activity_contexts',(SELECT count(*) FROM app.agency_activity_contexts),'members',(SELECT count(*) FROM app.live_members),'presence',(SELECT count(*) FROM app.live_presence),'live_commands',(SELECT count(*) FROM app.live_commands),'media_observations',(SELECT count(*) FROM app.live_media_observations),'media_intervals',(SELECT count(*) FROM app.live_media_intervals),'media_commands',(SELECT count(*) FROM app.delivery_commands),'outbox',(SELECT count(*) FROM app.delivery_outbox))`).Scan(&counts); e != nil {
		t.Fatal(safeFailure("fixture aggregate audit", e))
	}
	t.Logf("migration13_lock_columns=%d migration14_enabled_evidence_triggers=%d fixture_counts=%s", lockColumns, evidenceTriggers, counts)
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM app.wallet_accounts a WHERE a.balance::numeric<>COALESCE((SELECT sum(e.delta::numeric) FROM app.wallet_entries e WHERE e.account_id=a.id),0)`).Scan(&differences); e != nil || differences != 0 {
		t.Fatal("ledger reconciliation", safeFailure("audit reconcile", e), differences)
	}
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid() AND xact_start IS NOT NULL`).Scan(&otherTransactions); e != nil {
		t.Fatal(safeFailure("audit activity", e))
	}
	t.Logf("ledger_differences=%d other_active_transactions=%d", differences, otherTransactions)
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(safeFailure("audit finish", e))
	}
}
