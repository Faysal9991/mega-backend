//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	deliverypg "github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres/deliverysql"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	realtimepg "github.com/Faysal9991/mega-backend/internal/modules/realtime/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/social"
	socialhttp "github.com/Faysal9991/mega-backend/internal/modules/social/httpapi"
	socialpg "github.com/Faysal9991/mega-backend/internal/modules/social/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	"github.com/Faysal9991/mega-backend/internal/platform/httpserver"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type socialPush struct {
	calls int
	fail  bool
}

func (p *socialPush) Send(_ context.Context, v delivery.Push) error {
	p.calls++
	if v.Kind != "account_event" || v.Template != "" || !access.ValidID(v.EventID) {
		return delivery.ErrPermanent
	}
	if p.fail {
		p.fail = false
		return errors.New("controlled social push outage")
	}
	return nil
}
func TestIntegrationSocial(t *testing.T) {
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
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	cc, e := platform.ConnectionConfig(admin)
	if e != nil {
		t.Fatal(e)
	}
	op, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal("isolated connection")
	}
	defer op.Close(context.Background())
	var db, role string
	if op.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role) != nil || db != admin.Name || role != admin.User {
		t.Fatal("actual target guard")
	}
	receipt := func() string {
		t.Helper()
		h := sha256.New()
		for _, table := range []string{"wallet_accounts", "economy_policies", "economy_commands", "wallet_operations", "wallet_entries", "wallet_withdrawals", "wallet_withdrawal_events", "room_gifts", "package_purchases", "package_profit", "package_financial_policies", "withdrawal_methods", "withdrawal_method_versions", "withdrawal_receiver_snapshots"} {
			rows, e := op.Query(ctx, "SELECT to_jsonb(t)::text FROM app."+table+" t ORDER BY to_jsonb(t)::text LIMIT 10001")
			if e != nil {
				t.Fatal("financial read audit", e)
			}
			h.Write([]byte(table))
			n := 0
			for rows.Next() {
				var s string
				if e = rows.Scan(&s); e != nil {
					t.Fatal("audit scan")
				}
				h.Write([]byte(s))
				h.Write([]byte{'\n'})
				n++
			}
			rows.Close()
			if rows.Err() != nil || n > 10000 {
				t.Fatal("bounded audit")
			}
		}
		return fmt.Sprintf("%x", h.Sum(nil))
	}
	before := receipt()
	var unrelated int
	if e = op.QueryRow(ctx, "SELECT count(*) FROM app.delivery_outbox WHERE topic='push' AND state IN('pending','running')").Scan(&unrelated); e != nil || unrelated != 0 {
		t.Fatal("dispatcher fixture requires no unrelated active push jobs")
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
	s1, e := socialpg.New(p1, 30*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	s2, e := socialpg.New(p2, 30*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	ws, e := realtimepg.New(p1)
	if e != nil {
		t.Fatal(e)
	}
	ids := []string{access.ID(), access.ID(), access.ID()}
	inst := []string{access.ID(), access.ID(), access.ID()}
	sessions := []string{access.ID(), access.ID(), access.ID()}
	creds := make([]access.Credentials, 3)
	manifest, e := os.CreateTemp("", "biho-social-fixture-*.txt")
	if e != nil {
		t.Fatal(e)
	}
	manifestPath := manifest.Name()
	for i := range ids {
		fmt.Fprintln(manifest, ids[i], inst[i], sessions[i])
	}
	if e = manifest.Close(); e != nil {
		t.Fatal(e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		tx, e := op.Begin(clean)
		if e != nil {
			t.Error("cleanup begin; manifest retained")
			return
		}
		defer tx.Rollback(clean)
		hashes := []string{}
		for _, id := range ids {
			hashes = append(hashes, identity.Digest("social:"+id))
		}

		for _, sql := range []string{"DELETE FROM app.delivery_outbox WHERE topic='push' AND payload->>'installation_id'=ANY($2::text[])", "DELETE FROM app.notifications WHERE account_id=ANY($1::text[])", "DELETE FROM app.push_devices WHERE account_id=ANY($1::text[])", "DELETE FROM app.notification_preferences WHERE account_id=ANY($1::text[])", "DELETE FROM app.ws_connections WHERE account_id=ANY($1::text[])", "DELETE FROM app.social_edges WHERE owner_id=ANY($1::text[]) OR peer_id=ANY($1::text[])", "DELETE FROM app.social_block_history WHERE actor_id=ANY($1::text[]) OR target_id=ANY($1::text[])",
			"DELETE FROM app.identity_sessions WHERE account_id=ANY($1::text[])", "DELETE FROM app.identity_accounts WHERE id=ANY($1::text[])", "DELETE FROM app.identity_installations WHERE id=ANY($2::text[])", "DELETE FROM app.identity_rate_limits WHERE scope_hash=ANY($3::text[])"} {
			if _, e = tx.Exec(clean, "WITH fixture AS(SELECT $1::text[],$2::text[],$3::text[]) "+sql, ids, inst, hashes); e != nil {
				t.Error("exact cleanup failed; manifest retained", e)
				return
			}
		}
		var residue int
		if e = tx.QueryRow(clean, `SELECT
        (SELECT count(*) FROM app.social_commands WHERE actor_id=ANY($1::text[]))+
        (SELECT count(*) FROM app.social_pairs WHERE low_id=ANY($1::text[]) OR high_id=ANY($1::text[]))+
        (SELECT count(*) FROM app.social_edges WHERE owner_id=ANY($1::text[]) OR peer_id=ANY($1::text[]))+
        (SELECT count(*) FROM app.social_block_history WHERE actor_id=ANY($1::text[]) OR target_id=ANY($1::text[]))+
        (SELECT count(*) FROM app.identity_accounts WHERE id=ANY($1::text[]))+
        (SELECT count(*) FROM app.notifications WHERE account_id=ANY($1::text[]))+
        (SELECT count(*) FROM app.delivery_outbox WHERE topic='push' AND payload->>'installation_id'=ANY($2::text[]))`, ids, inst).Scan(&residue); e != nil || residue != 0 {
			t.Error("fixture residue; manifest retained", e)
			return
		}
		if e = tx.Commit(clean); e != nil {
			t.Error("cleanup commit; manifest retained")
			return
		}
		if e = os.Remove(manifestPath); e != nil {
			t.Error(e)
		}
	}()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := op.Exec(ctx, sql, args...); e != nil {
			t.Fatal("synthetic setup", e)
		}
	}
	batch := &pgx.Batch{}
	for i, id := range ids {
		creds[i] = access.Credentials{Access: strings.Repeat("s", 11) + access.ID(), Installation: inst[i]}
		batch.Queue("INSERT INTO app.identity_accounts(id) VALUES($1)", id)
		batch.Queue("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic Social','')", id)
		batch.Queue("INSERT INTO app.identity_installations(id) VALUES($1)", inst[i])
		batch.Queue("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$2,$3,$4,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", sessions[i], id, inst[i], identity.Digest(creds[i].Access))
	}
	key := bytes.Repeat([]byte{9}, 32)
	for i := 0; i < 2; i++ {
		token := "synthetic-social-" + ids[i]
		cipher, e := delivery.Seal(key, token, inst[i])
		if e != nil {
			t.Fatal(e)
		}
		batch.Queue("INSERT INTO app.notification_preferences(account_id,account_event) VALUES($1,true)", ids[i])
		batch.Queue("INSERT INTO app.push_devices(installation_id,account_id,session_id,platform,token_hash,token_cipher) VALUES($1,$2,$3,'android',$4,$5)", inst[i], ids[i], sessions[i], identity.Digest(token), cipher)
	}
	if e = op.SendBatch(ctx, batch).Close(); e != nil {
		t.Fatal("fixture batch", e)
	}
	check := func(e error, code apperror.Code) {
		t.Helper()
		if code == "" && e != nil || code != "" && (e == nil || apperror.Public(e).Code() != code) {
			var pg *pgconn.PgError
			sqlstate := ""
			if errors.As(e, &pg) {
				sqlstate = pg.Code
			}
			t.Fatalf("expected %s got %v deadline=%t sqlstate=%s", code, e, errors.Is(e, context.DeadlineExceeded), sqlstate)
		}
	}
	mutate := func(s *socialpg.Store, actor, target int, key, action, request string, want apperror.Code) social.Relationship {
		t.Helper()
		v, e := s.Mutate(ctx, creds[actor], ids[target], key, social.Request{Action: action, RequestID: request})
		check(e, want)
		return v
	}
	v, e := s1.Privacy(ctx, creds[0], nil)
	check(e, "")
	if v.FriendRequests != "nobody" || v.Presence != "nobody" {
		t.Fatal("private defaults")
	}
	mutate(s1, 0, 1, "default-denied", "send", "", apperror.Forbidden)
	for i := range ids {
		_, e = s1.Privacy(ctx, creds[i], &social.Privacy{FriendRequests: "everyone", Presence: "nobody"})
		check(e, "")
	}
	mutate(s1, 0, 0, "self", "send", "", apperror.ValidationFailed)
	mutate(s1, 0, 0, "self-follow", "follow", "", apperror.ValidationFailed)
	// Same actor/key races on two independent backend pools: one request and inbox event.
	var wg sync.WaitGroup
	results := make(chan social.Relationship, 2)
	errs := make(chan error, 2)
	for _, s := range []*socialpg.Store{s1, s2} {
		wg.Add(1)
		go func(s *socialpg.Store) {
			defer wg.Done()
			v, e := s.Mutate(ctx, creds[0], ids[1], "send-once", social.Request{Action: "send"})
			results <- v
			errs <- e
		}(s)
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		check(e, "")
	}
	request := ""
	for v := range results {
		if request != "" && request != v.RequestID {
			t.Fatal("duplicate request")
		}
		request = v.RequestID
	}
	if request == "" {
		t.Fatal("missing request generation")
	}
	mutate(s2, 1, 0, "crossed", "send", "", apperror.Conflict)
	mutate(s1, 0, 1, "invalid-own-accept", "accept", request, apperror.Conflict)
	mutate(s2, 1, 0, "stale", "accept", access.ID(), apperror.Conflict)
	mutate(s2, 1, 0, "send-once", "follow", "", "")                // key namespace is actor scoped
	mutate(s1, 0, 2, "send-once", "follow", "", apperror.Conflict) // same actor/key mismatch
	vrel := mutate(s2, 1, 0, "accept-once", "accept", request, "")
	if vrel.Friendship != "friends" || !vrel.Following {
		t.Fatal("accept projection")
	}
	rel, e := s1.Relationship(ctx, creds[0], ids[1])
	check(e, "")
	if rel.Following || !rel.FollowedBy {
		t.Fatal("friendship created follow")
	}
	inbox, e := ws.Poll(ctx, creds[1], "", "", 50)
	check(e, "")
	if len(inbox.Events) != 1 || inbox.Events[0].Type != "friend_request_received" {
		t.Fatal("request inbox isolation")
	}
	inbox0, e := ws.Poll(ctx, creds[0], "", "", 50)
	check(e, "")
	if len(inbox0.Events) != 1 || inbox0.Events[0].Type != "friend_request_accepted" {
		t.Fatal("accept inbox isolation")
	}
	replay, e := ws.Poll(ctx, creds[1], "", inbox.Events[0].ID, 50)
	check(e, "")
	if len(replay.Events) != 0 {
		t.Fatal("replay duplicate")
	}
	_, e = ws.Poll(ctx, creds[2], "", inbox.Events[0].ID, 50)
	check(e, apperror.Conflict)
	var intents int
	if e = op.QueryRow(ctx, "SELECT count(*) FROM app.delivery_outbox WHERE topic='push' AND payload->>'notification_id' IN(SELECT id FROM app.notifications WHERE account_id=ANY($1::text[]))", ids).Scan(&intents); e != nil || intents != 2 {
		t.Fatal("duplicate/missing transactional push intents", e, intents)
	}
	dr, e := deliverypg.New(p1, nil, nil, config.DeliveryConfig{DatabaseTimeout: 8 * time.Second, TokenKey: config.Secret(base64.StdEncoding.EncodeToString(key))})
	check(e, "")
	push := &socialPush{fail: true}
	dispatcher := &deliverypg.Dispatcher{Repo: dr, Push: push, Workers: 1}
	for i := 0; i < 2; i++ {
		worked, e := dispatcher.Step(ctx, []string{"push"})
		check(e, "")
		if !worked {
			t.Fatal("missing social push intent")
		}
	}
	exec("UPDATE app.delivery_outbox SET available_at=clock_timestamp() WHERE topic='push' AND state='pending' AND payload->>'notification_id' IN(SELECT id FROM app.notifications WHERE account_id=ANY($1::text[]))", ids)
	worked, e := dispatcher.Step(ctx, []string{"push"})
	check(e, "")
	if !worked || push.calls != 3 {
		t.Fatal("existing outbox retry path", push.calls)
	}
	page, e := s1.List(ctx, creds[0], "online_friends", "", 10)
	check(e, "")
	if len(page.Items) != 0 {
		t.Fatal("default presence leaked")
	}
	connection := access.ID()
	check(ws.Open(ctx, creds[1], connection, "social-test", 4, 2), "")
	page, e = s1.List(ctx, creds[0], "online_friends", "", 10)
	check(e, "")
	if len(page.Items) != 0 {
		t.Fatal("private online friend leaked")
	}
	_, e = s2.Privacy(ctx, creds[1], &social.Privacy{FriendRequests: "everyone", Presence: "friends"})
	check(e, "")
	page, e = s1.List(ctx, creds[0], "online_friends", "", 10)
	check(e, "")
	if len(page.Items) != 1 || page.Items[0].AccountID != ids[1] {
		t.Fatal("authorized online friends")
	}
	page, e = s1.List(ctx, creds[2], "online_friends", "", 10)
	check(e, "")
	if len(page.Items) != 0 {
		t.Fatal("nonfriend presence leak")
	}
	mutate(s1, 0, 2, "follow-other", "follow", "", "")
	mutate(s1, 0, 2, "follow-other-newkey", "follow", "", "")
	counts, e := s1.Counts(ctx, creds[0])
	check(e, "")
	if counts.Followers != 1 || counts.Following != 1 {
		t.Fatal("atomic follow counts", counts)
	}
	// Actual HTTP envelopes use the same database authorization as direct callers.
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler, e := socialhttp.New(s1, logger)
	check(e, "")
	cfg, e := config.Load(func(string) (string, bool) { return "", false })
	check(e, "")
	router, e := httpserver.NewRouter(cfg.HTTP, logger, httpserver.NewLifecycle(nil), handler.Mount)
	check(e, "")
	actualFixtures := []map[string]any{}
	for _, v := range []struct{ path, schema string }{{"privacy", "PrivacyResponse"}, {"counts", "CountsResponse"}, {"users/" + ids[1], "RelationshipResponse"}, {"friends?limit=1", "PageResponse"}, {"online_friends", "PageResponse"}} {
		r := httptest.NewRequest("GET", "/api/v1/social/"+v.path, nil)
		r.Header.Set("Authorization", "Bearer "+creds[0].Access)
		r.Header.Set("X-Installation-ID", creds[0].Installation)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal("actual Social HTTP", v.path, w.Code)
		}
		var body map[string]any
		if e = json.Unmarshal(w.Body.Bytes(), &body); e != nil {
			t.Fatal(e)
		}
		actualFixtures = append(actualFixtures, map[string]any{"schema": v.schema, "body": body})
	}
	for _, v := range []struct {
		auth         bool
		target, body string
		want         int
	}{{false, ids[1], `{"action":"send"}`, 401}, {true, ids[0], `{"action":"follow"}`, 422}, {true, ids[1], `{"action":"accept","request_id":"` + request + `"}`, 409}} {
		r := httptest.NewRequest("PUT", "/api/v1/social/users/"+v.target+"/relationship", strings.NewReader(v.body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", access.ID())
		if v.auth {
			r.Header.Set("Authorization", "Bearer "+creds[0].Access)
			r.Header.Set("X-Installation-ID", creds[0].Installation)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != v.want {
			t.Fatal("actual Social authorization HTTP", w.Code, v.want)
		}
	}
	if fixturePath := os.Getenv("SOCIAL_HTTP_FIXTURE_FILE"); fixturePath != "" {
		data, e := json.Marshal(actualFixtures)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(fixturePath, data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	// Accept/block/follow/remove race: after all commits block must dominate.
	actions := []struct {
		s                    *socialpg.Store
		a, b                 int
		key, action, request string
	}{{s1, 0, 1, "race-block", "block", ""}, {s2, 1, 0, "race-follow", "follow", ""}, {s1, 1, 0, "race-accept", "accept", request}, {s2, 0, 1, "race-remove", "remove", ""}}
	raceErr := make(chan error, len(actions))
	for _, a := range actions {
		wg.Add(1)
		go func(a struct {
			s                    *socialpg.Store
			a, b                 int
			key, action, request string
		}) {
			defer wg.Done()
			_, e := a.s.Mutate(ctx, creds[a.a], ids[a.b], a.key, social.Request{Action: a.action, RequestID: a.request})
			raceErr <- e
		}(a)
	}
	wg.Wait()
	close(raceErr)
	for e := range raceErr {
		if e != nil && apperror.Public(e).Code() != apperror.Forbidden && apperror.Public(e).Code() != apperror.Conflict {
			t.Fatal("race failure", e)
		}
	}
	rel, e = s2.Relationship(ctx, creds[0], ids[1])
	check(e, "")
	if !rel.Blocked || rel.Friendship != "none" || rel.Following || rel.FollowedBy {
		t.Fatal("block did not dominate")
	}
	mutate(s2, 1, 0, "blocked-send", "send", "", apperror.Forbidden)
	mutate(s2, 1, 0, "blocked-follow", "follow", "", apperror.Forbidden)
	mutate(s2, 1, 0, "accept-once", "accept", request, apperror.Forbidden)
	inbox, e = ws.Poll(ctx, creds[1], "", "", 50)
	check(e, "")
	if len(inbox.Events) != 0 || inbox.Unread != 0 {
		t.Fatal("blocked inbox leaked")
	}
	page, e = s2.List(ctx, creds[1], "online_friends", "", 10)
	check(e, "")
	if len(page.Items) != 0 {
		t.Fatal("blocked presence leaked")
	}
	counts, e = s1.Counts(ctx, creds[0])
	check(e, "")
	if counts.Followers != 0 || counts.Following != 1 {
		t.Fatal("block counters", counts)
	}
	mutate(s2, 0, 1, "unblock", "unblock", "", "")
	rel, e = s1.Relationship(ctx, creds[0], ids[1])
	check(e, "")
	if rel.Blocked || rel.Friendship != "none" || rel.Following || rel.FollowedBy {
		t.Fatal("unblock restored relationship")
	}
	req2 := mutate(s1, 0, 1, "send-two", "send", "", "").RequestID
	mutate(s2, 1, 0, "reject-two", "reject", req2, "")
	req3 := mutate(s1, 0, 1, "send-three", "send", "", "").RequestID
	mutate(s2, 1, 0, "accept-old", "accept", req2, apperror.Conflict)
	mutate(s1, 0, 1, "cancel-three", "cancel", req3, "")
	mutate(s1, 0, 1, "cancel-three-again", "cancel", req3, "")
	req4 := mutate(s1, 0, 1, "send-four", "send", "", "").RequestID
	pendingErrors := make(chan error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, e := s1.Mutate(ctx, creds[1], ids[0], "accept-pending-race", social.Request{Action: "accept", RequestID: req4})
		pendingErrors <- e
	}()
	go func() {
		defer wg.Done()
		_, e := s2.Mutate(ctx, creds[1], ids[0], "block-pending", social.Request{Action: "block"})
		pendingErrors <- e
	}()
	wg.Wait()
	close(pendingErrors)
	for e := range pendingErrors {
		if e != nil && apperror.Public(e).Code() != apperror.Forbidden {
			t.Fatal("pending accept/block race", e)
		}
	}
	rel, e = s1.Relationship(ctx, creds[0], ids[1])
	check(e, "")
	if rel.Friendship != "none" || rel.Following || rel.FollowedBy {
		t.Fatal("pending accept won over block")
	}
	mutate(s2, 1, 0, "unblock-pending", "unblock", "", "")
	mutate(s2, 1, 0, "accept-cleared", "accept", req4, apperror.Conflict)
	var notification string
	var revision int64
	if e = op.QueryRow(ctx, "SELECT n.id,d.revision FROM app.notifications n JOIN app.push_devices d ON d.account_id=n.account_id WHERE n.account_id=$1 AND n.reference=$2", ids[1], req4).Scan(&notification, &revision); e != nil {
		t.Fatal(e)
	}
	_, e = deliverysql.New(p2).ResolvePush(ctx, deliverysql.ResolvePushParams{ID: notification, InstallationID: inst[1], Revision: pgtype.Int8{Int64: revision, Valid: true}})
	if !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("blocked push revived on unblock", e)
	}

	mutate(s1, 0, 1, "follow-b", "follow", "", "")
	page, e = s1.List(ctx, creds[0], "following", "", 1)
	check(e, "")
	if len(page.Items) != 1 || !page.More || page.Next == nil {
		t.Fatal("cursor first page")
	}
	page2, e := s2.List(ctx, creds[0], "following", *page.Next, 1)
	check(e, "")
	if len(page2.Items) != 1 || page2.More || page.Items[0].AccountID == page2.Items[0].AccountID {
		t.Fatal("cursor next page")
	}
	exec("UPDATE app.identity_accounts SET status='restricted' WHERE id=$1", ids[1])
	_, e = s2.Counts(ctx, creds[1])
	check(e, apperror.Unauthenticated)
	mutate(s1, 0, 1, "restricted", "send", "", apperror.Forbidden)
	exec("UPDATE app.identity_accounts SET status='active' WHERE id=$1", ids[1])
	exec("UPDATE app.identity_installations SET restricted=true WHERE id=$1", inst[1])
	_, e = s2.List(ctx, creds[1], "friends", "", 10)
	if e == nil {
		t.Fatal("restricted installation authorized")
	}
	exec("UPDATE app.identity_installations SET restricted=false WHERE id=$1", inst[1])
	exec("UPDATE app.identity_sessions SET revoked=true WHERE id=$1", sessions[1])
	_, e = s2.Counts(ctx, creds[1])
	check(e, apperror.Unauthenticated)
	exec("UPDATE app.identity_sessions SET revoked=false WHERE id=$1", sessions[1])
	_, e = s1.Relationship(ctx, creds[0], access.ID())
	check(e, apperror.NotFound)
	// Block audit survives hard deletion while graph/presence cannot revive.
	mutate(s2, 2, 0, "delete-block", "block", "", "")
	// Hard-deleted peer removes edges/counters and cannot authenticate.
	// Identity deliberately retains session FKs; this synthetic deletion must
	// remove its own session first, rather than weakening the existing schema.
	exec("DELETE FROM app.identity_sessions WHERE id=$1", sessions[2])
	exec("DELETE FROM app.identity_accounts WHERE id=$1", ids[2])
	counts, e = s1.Counts(ctx, creds[0])
	check(e, "")
	if counts.Following != 1 {
		t.Fatal("deleted follow counter", counts)
	}
	_, e = s2.Counts(ctx, creds[2])
	check(e, apperror.Unauthenticated)
	var histories int
	if e = op.QueryRow(ctx, "SELECT count(*) FROM app.social_block_history WHERE actor_id=$1", ids[2]).Scan(&histories); e != nil || histories != 1 {
		t.Fatal("block audit lost on deletion", e)
	}
	// Retry only a legitimate minute-boundary reset, not an unexpected failure.
	rateDenied := false
	for attempt := 0; attempt < 2; attempt++ {
		exec("UPDATE app.identity_rate_limits SET attempts=120,window_at=date_trunc('minute',clock_timestamp()) WHERE scope_hash=$1", identity.Digest("social:"+ids[0]))
		_, e = s1.Counts(ctx, creds[0])
		if e == nil {
			continue
		}
		check(e, apperror.RateLimited)
		rateDenied = true
		break
	}
	if !rateDenied {
		t.Fatal("Social rate bound was not enforced")
	}

	after := receipt()
	if before != after {
		t.Fatal("existing financial records changed")
	}
	t.Logf("PASS two-pool transitions/retry/crossed/concurrent safety/privacy/presence/inbox/replay/restriction/deletion; 14 financial tables unchanged SHA256=%s", after)
}
