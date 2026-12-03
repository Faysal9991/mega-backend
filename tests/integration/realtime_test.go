//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	deliverypg "github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	realtimepg "github.com/Faysal9991/mega-backend/internal/modules/realtime/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type notificationPush struct {
	calls int
	fail  bool
	kind  string
}

func (p *notificationPush) Send(_ context.Context, v delivery.Push) error {
	p.calls++
	p.kind = v.Kind
	if p.fail {
		p.fail = false
		return errors.New("controlled FCM outage")
	}
	return nil
}
func TestIntegrationPersonalRealtime(t *testing.T) {
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" {
		t.Fatal("isolated acknowledgement required")
	}
	load := func(prefix, role string) config.DatabaseConfig {
		c, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv(prefix + k) }, config.Test)
		if e != nil || c.Name != "biho_live_test" || c.User != role || c.SSLMode != "require" && c.SSLMode != "verify-full" {
			t.Fatal("isolated configuration guard")
		}
		c.MaxConns = 3
		return c
	}
	app, admin := load("TEST_", "biho_live_test_app"), load("TEST_MIGRATION_", "biho_live_test_migrator")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cc, e := platform.ConnectionConfig(admin)
	if e != nil {
		t.Fatal("configuration")
	}
	op, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal("isolated operator connection")
	}
	defer op.Close(context.Background())
	var db, role string
	if op.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role) != nil || db != admin.Name || role != admin.User {
		t.Fatal("actual isolated guard")
	}
	p1, e := platform.Open(ctx, app)
	if e != nil {
		t.Fatal(e)
	}
	defer p1.Close()
	p2, e := platform.Open(ctx, app)
	if e != nil {
		t.Fatal(e)
	}
	defer p2.Close()
	s1, e := realtimepg.New(p1)
	if e != nil {
		t.Fatal(e)
	}
	s2, e := realtimepg.New(p2)
	if e != nil {
		t.Fatal(e)
	}
	accounts := []string{access.ID(), access.ID()}
	installs := []string{access.ID(), access.ID()}
	sessions := []string{access.ID(), access.ID()}
	pkg, version, grant, operation := access.ID(), access.ID(), access.ID(), access.ID()
	updated := access.ID()
	connections := []string{access.ID(), access.ID()}
	creds := []access.Credentials{{Access: strings.Repeat("r", 11) + access.ID(), Installation: installs[0]}, {Access: strings.Repeat("s", 11) + access.ID(), Installation: installs[1]}}
	manifest, e := os.CreateTemp("", "biho-ws-fixture-*.json")
	if e != nil {
		t.Fatal(e)
	}
	manifestPath := manifest.Name()
	_ = json.NewEncoder(manifest).Encode(map[string]any{"accounts": accounts, "installations": installs, "sessions": sessions, "package": pkg, "versions": []string{version, updated}, "grant": grant, "operation": operation})
	manifest.Close()
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		tx, e := op.Begin(clean)
		if e != nil {
			t.Error("cleanup begin; manifest retained")
			return
		}
		defer tx.Rollback(clean)
		queries := []string{
			"DELETE FROM app.delivery_outbox WHERE (topic='push' AND payload->>'installation_id'=ANY($2::text[])) OR (topic='notification_fanout' AND payload->>'package_id'=$3)",
			"DELETE FROM app.ws_connections WHERE account_id=ANY($1::text[])", "DELETE FROM app.notifications WHERE account_id=ANY($1::text[])", "DELETE FROM app.push_devices WHERE account_id=ANY($1::text[])", "DELETE FROM app.notification_preferences WHERE account_id=ANY($1::text[])",
			"DELETE FROM app.package_grant_operations WHERE grant_id=$4", "DELETE FROM app.package_admin_grants WHERE id=$4", "DELETE FROM app.package_revocations WHERE entitlement_id IN(SELECT id FROM app.package_entitlements WHERE package_id=$3)", "DELETE FROM app.package_entitlements WHERE package_id=$3", "UPDATE app.package_catalog SET current_version=NULL WHERE id=$3", "DELETE FROM app.package_versions WHERE package_id=$3", "DELETE FROM app.package_catalog WHERE id=$3",
			"DELETE FROM app.identity_sessions WHERE account_id=ANY($1::text[])", "DELETE FROM app.profiles WHERE account_id=ANY($1::text[])", "DELETE FROM app.identity_accounts WHERE id=ANY($1::text[])", "DELETE FROM app.identity_installations WHERE id=ANY($2::text[])", "DELETE FROM app.identity_rate_limits WHERE scope_hash=ANY($5::text[])"}
		hashes := []string{identity.Digest("profiles-access:" + accounts[0]), identity.Digest("profiles-access:" + accounts[1])}
		for _, sql := range queries {
			if _, e = tx.Exec(clean, "WITH fixture AS(SELECT $1::text[],$2::text[],$3::text,$4::text,$5::text[]) "+sql, accounts, installs, pkg, grant, hashes); e != nil {
				t.Error("exact fixture cleanup failed; manifest retained", e)
				return
			}
		}

		var residue int
		if e = tx.QueryRow(clean, "SELECT (SELECT count(*) FROM app.identity_accounts WHERE id=ANY($1::text[]))+(SELECT count(*) FROM app.ws_connections WHERE account_id=ANY($1::text[]))+(SELECT count(*) FROM app.notifications WHERE account_id=ANY($1::text[]))+(SELECT count(*) FROM app.delivery_outbox WHERE topic='push' AND payload->>'installation_id'=ANY($2::text[]))+(SELECT count(*) FROM app.delivery_outbox WHERE topic='notification_fanout' AND payload->>'package_id'=$3)", accounts, installs, pkg).Scan(&residue); e != nil || residue != 0 {
			t.Error("fixture dependency residue; cleanup rolled back and manifest retained")
			return
		}
		if e = tx.Commit(clean); e != nil {
			t.Error("cleanup commit; manifest retained")
			return
		}
		os.Remove(manifestPath)
	}()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := op.Exec(ctx, sql, args...); e != nil {
			t.Fatal("synthetic setup", e)
		}
	}
	for i, id := range accounts {
		exec("INSERT INTO app.identity_accounts(id) VALUES($1)", id)
		exec("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic WS test','')", id)
		exec("INSERT INTO app.identity_installations(id) VALUES($1)", installs[i])
		exec("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$2,$3,$4,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", sessions[i], id, installs[i], identity.Digest(creds[i].Access))
	}

	extraSession, extraConnection := access.ID(), access.ID()
	extraCredentials := access.Credentials{Access: strings.Repeat("t", 11) + access.ID(), Installation: installs[1]}
	exec("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$2,$3,$4,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", extraSession, accounts[0], installs[1], identity.Digest(extraCredentials.Access))
	// Two independent pools race the same database-owned account/installation cap.
	var wg sync.WaitGroup
	results := make(chan error, 2)
	wg.Add(2)
	go func() { defer wg.Done(); results <- s1.Open(ctx, creds[0], connections[0], "one", 1, 1) }()
	go func() { defer wg.Done(); results <- s2.Open(ctx, creds[0], connections[1], "two", 1, 1) }()
	wg.Wait()
	close(results)
	success := 0
	for e := range results {
		if e == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatal("cross-instance connection cap")
	}
	presence, e := s2.Presence(ctx, creds[0])
	if e != nil || !presence.Online || presence.Connections != 1 {
		t.Fatal("aggregated own presence", e)
	}

	if e = s2.Open(ctx, extraCredentials, extraConnection, "two", 1, 1); e == nil {
		t.Fatal("per-user cap bypassed through a second installation")
	}
	if e = s2.Open(ctx, creds[0], extraConnection, "two", 2, 1); e == nil {
		t.Fatal("per-installation cap bypassed when user cap permits more")
	}
	if e = s2.Open(ctx, extraCredentials, extraConnection, "two", 2, 1); e != nil {
		t.Fatal("second installation permitted under user cap", e)
	}
	presence, e = s1.Presence(ctx, creds[0])
	if e != nil || presence.Connections != 2 {
		t.Fatal("multi-device aggregate", e)
	}
	if e = s2.Close(ctx, extraConnection); e != nil {
		t.Fatal(e)
	}
	for _, id := range connections {
		if e = s1.Close(ctx, id); e != nil {
			t.Fatal(e)
		}
	}
	insert := func(account, kind, reference string) string {
		t.Helper()
		id := access.ID()
		exec("INSERT INTO app.notifications(id,account_id,kind,reference) VALUES($1,$2,$3,$4)", id, account, kind, reference)
		return id
	}
	first := insert(accounts[0], "account_event", access.ID())
	second := insert(accounts[0], "room_invitation", access.ID())
	foreign := insert(accounts[1], "account_event", access.ID())
	page, e := s1.Poll(ctx, creds[0], "", "", 1)
	if e != nil || len(page.Events) != 1 || page.Events[0].ID != first || !page.More || page.Unread != 2 {
		t.Fatal("ordered bounded inbox", e)
	}
	page, e = s2.Poll(ctx, creds[0], "", first, 8)
	if e != nil || len(page.Events) != 1 || page.Events[0].ID != second {
		t.Fatal("cross-instance reconnect without Redis", e)
	}
	if _, e = s1.Poll(ctx, creds[0], "", foreign, 8); e == nil {
		t.Fatal("foreign cursor accepted")
	}
	if e = s1.Ack(ctx, creds[0], foreign); e == nil {
		t.Fatal("foreign acknowledgement accepted")
	}
	if e = s1.Ack(ctx, creds[0], first); e != nil {
		t.Fatal(e)
	}
	if e = s2.Ack(ctx, creds[0], first); e != nil {
		t.Fatal("idempotent ack", e)
	}
	// A delayed INSERT holds the recipient lock before assigning sequence. A
	// second instance cannot publish a later committed cursor ahead of it.
	tx, e := p1.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	delayed := access.ID()
	if _, e = tx.Exec(ctx, "INSERT INTO app.notifications(id,account_id,kind,reference) VALUES($1,$2,'account_event',$1)", delayed, accounts[0]); e != nil {
		tx.Rollback(ctx)
		t.Fatal(e)
	}
	later := access.ID()
	done := make(chan error, 1)
	go func() {
		_, e := p2.Exec(ctx, "INSERT INTO app.notifications(id,account_id,kind,reference) VALUES($1,$2,'account_event',$1)", later, accounts[0])
		done <- e
	}()
	select {
	case e := <-done:
		tx.Rollback(ctx)
		t.Fatal("recipient ordering lock missing", e)
	case <-time.After(100 * time.Millisecond):
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	page, e = s1.Poll(ctx, creds[0], "", second, 8)
	if e != nil || len(page.Events) != 2 || page.Events[0].ID != delayed || page.Events[1].ID != later {
		t.Fatal("commit-order replay", e)
	}
	// Existing FCM preferences/binding/fenced retry; generic account payload only.
	repo, e := deliverypg.New(p1, nil, nil, config.DeliveryConfig{DatabaseTimeout: 10 * time.Second, TokenKey: config.Secret(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))})
	if e != nil {
		t.Fatal(e)
	}
	if e = (&deliverypg.Dispatcher{Repo: repo}).Maintenance(ctx); e != nil {
		t.Fatal("bounded personal maintenance", e)
	}
	if _, e = repo.Preferences(ctx, creds[0], &delivery.Preferences{AccountEvent: true}); e != nil {
		t.Fatal(e)
	}
	if e = repo.Register(ctx, creds[0], "android", "synthetic-fcm-"+access.ID()); e != nil {
		t.Fatal(e)
	}
	exec("INSERT INTO app.package_catalog(id,code) VALUES($1,$2)", pkg, "ws_"+pkg[:12])
	exec("INSERT INTO app.package_versions(id,package_id,name,description,price,duration_seconds,powers,listing_priority,active) VALUES($1,$2,'Synthetic package','',1,3600,'{}',1,true)", version, pkg)
	exec("UPDATE app.package_catalog SET current_version=$2 WHERE id=$1", pkg, version)
	exec("INSERT INTO app.package_entitlements(id,account_id,package_id,starts_at,expires_at,source) VALUES($1,$2,$3,clock_timestamp(),clock_timestamp()+interval '1 hour','admin_grant')", grant, accounts[0], pkg)
	exec("INSERT INTO app.package_admin_grants(id,version_id,actor_id,reason) VALUES($1,$2,$3,'Synthetic fixture')", grant, version, accounts[0])
	exec("INSERT INTO app.package_grant_operations(id,grant_id,revision,kind,entitlement_id,actor_id,reason,starts_at,expires_at) VALUES($1,$2,1,'grant',$2,$3,'Synthetic fixture',clock_timestamp(),clock_timestamp()+interval '1 hour')", operation, grant, accounts[0])
	push := &notificationPush{fail: true}
	dispatcher := &deliverypg.Dispatcher{Repo: repo, Push: push}
	if worked, e := dispatcher.Step(ctx, []string{"push"}); e != nil || !worked || push.calls != 1 {
		t.Fatal("controlled push failure", e)
	}
	exec("UPDATE app.delivery_outbox SET available_at=clock_timestamp() WHERE topic='push' AND payload->>'notification_id' IN(SELECT id FROM app.notifications WHERE account_id=$1)", accounts[0])
	if worked, e := dispatcher.Step(ctx, []string{"push"}); e != nil || !worked || push.calls != 2 || push.kind != "account_event" {
		t.Fatal("fenced push retry/generic financial privacy", e)
	}
	exec("INSERT INTO app.package_versions(id,package_id,name,description,price,duration_seconds,powers,listing_priority,active) VALUES($1,$2,'Updated synthetic package','',1,3600,'{}',1,true)", updated, pkg)
	exec("UPDATE app.package_catalog SET current_version=$2 WHERE id=$1", pkg, updated)
	for range 2 {
		if worked, e := dispatcher.Step(ctx, []string{"notification_fanout"}); e != nil || !worked {
			t.Fatal("bounded durable package fanout", e)
		}
	}
	var updates int
	if e = op.QueryRow(ctx, "SELECT count(*) FROM app.notifications WHERE account_id=$1 AND kind='package_updated' AND reference=$2", accounts[0], updated).Scan(&updates); e != nil || updates != 1 {
		t.Fatal("package update producer", e)
	}

	// Extension and revocation reuse existing immutable grant operations; neither
	// notification introduces a wallet write or a new package permission.
	segment, extension, revocation := access.ID(), access.ID(), access.ID()
	exec("INSERT INTO app.package_entitlements(id,account_id,package_id,starts_at,expires_at,source) VALUES($1,$2,$3,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '2 hours','admin_grant')", segment, accounts[0], pkg)
	exec("INSERT INTO app.package_grant_operations(id,grant_id,revision,kind,entitlement_id,actor_id,reason,starts_at,expires_at) VALUES($1,$2,2,'extend',$3,$4,'Synthetic fixture',clock_timestamp()+interval '1 hour',clock_timestamp()+interval '2 hours')", extension, grant, segment, accounts[0])
	exec("INSERT INTO app.package_revocations(entitlement_id,actor_id) VALUES($1,$2),($3,$2)", grant, accounts[0], segment)
	exec("INSERT INTO app.package_grant_operations(id,grant_id,revision,kind,actor_id,reason,starts_at,expires_at) VALUES($1,$2,3,'revoke',$3,'Synthetic fixture',clock_timestamp(),clock_timestamp()+interval '1 hour')", revocation, grant, accounts[0])
	var grantEvents int
	if e = op.QueryRow(ctx, "SELECT count(*) FROM app.notifications WHERE account_id=$1 AND kind IN('package_granted','package_extended','package_revoked') AND payload->>'grant_id'=$2", accounts[0], grant).Scan(&grantEvents); e != nil || grantEvents != 3 {
		t.Fatal("grant/extend/revoke notification producers", e)
	}
	// Each lifetime restriction is checked against current authoritative rows.
	for _, restriction := range []string{"UPDATE app.identity_sessions SET revoked=true WHERE id=$1", "UPDATE app.identity_sessions SET access_hash=repeat('f',64) WHERE id=$1", "UPDATE app.identity_sessions SET access_expires_at=clock_timestamp()-interval '1 second' WHERE id=$1"} {
		exec(restriction, sessions[0])
		if _, e = s1.Poll(ctx, creds[0], "", "", 1); e == nil {
			t.Fatal("invalidated session accepted")
		}
		exec("UPDATE app.identity_sessions SET revoked=false,access_hash=$2,access_expires_at=clock_timestamp()+interval '1 hour' WHERE id=$1", sessions[0], identity.Digest(creds[0].Access))
	}
	exec("UPDATE app.identity_installations SET restricted=true WHERE id=$1", installs[0])
	if e = s1.Ack(ctx, creds[0], second); e == nil {
		t.Fatal("restricted device ack")
	}
	exec("UPDATE app.identity_installations SET restricted=false WHERE id=$1", installs[0])
	exec("UPDATE app.identity_accounts SET status='restricted' WHERE id=$1", accounts[0])
	if _, e = s1.Presence(ctx, creds[0]); e == nil {
		t.Fatal("restricted account presence")
	}
	exec("UPDATE app.identity_accounts SET status='active' WHERE id=$1", accounts[0])
	// Enforced per-recipient count retention; existing financial rows untouched.
	exec("INSERT INTO app.notifications(id,account_id,kind,reference) SELECT md5($1||g::text),$1,'account_event','bounded-'||g::text FROM generate_series(1,1005) g", accounts[0])
	var count int
	if e = op.QueryRow(ctx, "SELECT count(*) FROM app.notifications WHERE account_id=$1", accounts[0]).Scan(&count); e != nil || count != 1000 {
		t.Fatal("bounded inbox retention", e)
	}
	if _, e = s2.Poll(ctx, creds[0], "", first, 1); e == nil {
		t.Fatal("evicted cursor did not require fresh snapshot")
	}
	t.Log("PASS two pools without Redis: connection caps, private ordered replay, foreign/evicted cursors, idempotent ACK, revoke/refresh/expiry/device/account invalidation, package fanout, fake-FCM failure/retry, 1000-row retention; exact manifest-scoped cleanup")
}
