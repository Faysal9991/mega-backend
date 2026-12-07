//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/calling"
	callinghttp "github.com/Faysal9991/mega-backend/internal/modules/calling/httpapi"
	callingpg "github.com/Faysal9991/mega-backend/internal/modules/calling/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	"github.com/Faysal9991/mega-backend/internal/platform/httpserver"
	"io"
	"log/slog"
	"net/http/httptest"

	deliverypg "github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/modules/messenger"
	messengerpg "github.com/Faysal9991/mega-backend/internal/modules/messenger/postgres"
	realtimepg "github.com/Faysal9991/mega-backend/internal/modules/realtime/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/social"
	socialpg "github.com/Faysal9991/mega-backend/internal/modules/social/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Fake trusted provider: no real RTC/network. State is shared by two API/worker stores.
type callProvider struct {
	live.Provider
	mu                       sync.Mutex
	rooms                    map[string]live.Snapshot
	failCreate, failSnapshot bool
}

func (p *callProvider) Create(_ context.Context, r live.Room) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failCreate {
		return errors.New("synthetic provider failure")
	}
	if _, ok := p.rooms[r.SessionID]; !ok {
		p.rooms[r.SessionID] = live.Snapshot{Exists: true, RoomSID: "RM_" + r.SessionID, Capacity: 2, Participants: []live.Participant{}}
	}
	return nil
}
func (p *callProvider) Close(_ context.Context, r live.Room) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.rooms, r.SessionID)
	return nil
}
func (p *callProvider) Snapshot(_ context.Context, r live.Room) (live.Snapshot, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failSnapshot {
		return live.Snapshot{}, errors.New("synthetic snapshot failure")
	}
	v := p.rooms[r.SessionID]
	v.Participants = append([]live.Participant(nil), v.Participants...)
	return v, nil
}
func (p *callProvider) Token(g live.Grant, _ time.Duration) (string, error) {
	if g.Room.Capacity != 2 || g.Room.Visibility != "private" || !strings.HasPrefix(g.Room.SessionID, "pc_") {
		return "", errors.New("unsafe grant")
	}
	return "synthetic-private-token", nil
}
func TestIntegrationCalling(t *testing.T) {
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" {
		t.Fatal("isolated acknowledgement required")
	}
	load := func(prefix, role string) config.DatabaseConfig {
		c, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv(prefix + k) }, config.Test)
		if e != nil || c.Name != "biho_live_test" || c.User != role || (c.SSLMode != "require" && c.SSLMode != "verify-full") {
			t.Fatal("isolated configuration")
		}
		c.MaxConns = 4
		return c
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	cc, e := platform.ConnectionConfig(load("TEST_MIGRATION_", "biho_live_test_migrator"))
	if e != nil {
		t.Fatal(e)
	}
	op, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal("isolated operator")
	}
	defer op.Close(context.Background())
	var db, role string
	if op.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role) != nil || db != "biho_live_test" || role != "biho_live_test_migrator" {
		t.Fatal("actual guard")
	}
	before := messengerFinancialReceipt(t, ctx, op)
	p1, e := platform.Open(ctx, load("TEST_", "biho_live_test_app"))
	if e != nil {
		t.Fatal(e)
	}
	defer p1.Close()
	p2, e := platform.Open(ctx, load("TEST_", "biho_live_test_app"))
	if e != nil {
		t.Fatal(e)
	}
	defer p2.Close()
	provider := &callProvider{rooms: map[string]live.Snapshot{}}
	limits := calling.DefaultLimits()
	limits.Database = 30 * time.Second
	limits.StartsPerMinute = 10
	limits.Ring = time.Minute
	limits.Connect = 2 * time.Minute
	limits.Reconnect = time.Minute
	s1, e := callingpg.New(p1, true, limits, provider, "https://rtc.invalid")
	if e != nil {
		t.Fatal(e)
	}
	s2, e := callingpg.New(p2, true, limits, provider, "https://rtc.invalid")
	if e != nil {
		t.Fatal(e)
	}
	sg, e := socialpg.New(p1, 30*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	sg.WithSafety(s1.Invalidate)
	ms, e := messengerpg.New(p1, 30*time.Second, messenger.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	ws, e := realtimepg.New(p2)
	if e != nil {
		t.Fatal(e)
	}
	pushKey := bytes.Repeat([]byte{9}, 32)
	dr, e := deliverypg.New(p2, nil, nil, config.DeliveryConfig{DatabaseTimeout: 30 * time.Second, TokenKey: config.Secret(base64.StdEncoding.EncodeToString(pushKey))})
	if e != nil {
		t.Fatal(e)
	}
	push := &notificationPush{fail: true}
	dispatcher := deliverypg.Dispatcher{Repo: dr, Calls: s2, Push: push, Workers: 1}
	ids := []string{access.ID(), access.ID(), access.ID()}
	inst := []string{access.ID(), access.ID(), access.ID(), access.ID()}
	sessions := []string{access.ID(), access.ID(), access.ID(), access.ID()}
	creds := make([]access.Credentials, 4)
	for i := range creds {
		creds[i] = access.Credentials{Access: strings.Repeat("c", 11) + access.ID(), Installation: inst[i]}
	}
	manifest, e := os.CreateTemp("", "biho-calling-fixture-*.json")
	if e != nil {
		t.Fatal(e)
	}
	manifestPath := manifest.Name()
	if e = json.NewEncoder(manifest).Encode(map[string]any{"accounts": ids, "installations": inst, "sessions": sessions}); e != nil {
		t.Fatal(e)
	}
	if e = manifest.Close(); e != nil {
		t.Fatal(e)
	}
	defer callingCleanup(t, op, ids, inst, manifestPath)
	check := func(err error, want apperror.Code) {
		t.Helper()
		if want == "" && err != nil || want != "" && (err == nil || apperror.Public(err).Code() != want) {
			var pg *pgconn.PgError
			state := ""
			if errors.As(err, &pg) {
				state = pg.Code
			}
			t.Fatalf("want%s got%v SQLSTATE=%s", want, err, state)
		}
	}
	exec := func(sql string, args ...any) { t.Helper(); _, e := op.Exec(ctx, sql, args...); check(e, "") }
	seed := &pgx.Batch{}
	for _, id := range ids {
		seed.Queue("INSERT INTO app.identity_accounts(id) VALUES($1)", id)
		seed.Queue("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic Calling','')", id)
	}
	for i := range inst {
		a := i
		if a == 3 {
			a = 1
		}
		seed.Queue("INSERT INTO app.identity_installations(id) VALUES($1)", inst[i])
		seed.Queue("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$2,$3,$4,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", sessions[i], ids[a], inst[i], identity.Digest(creds[i].Access))
	}
	check(op.SendBatch(ctx, seed).Close(), "")
	_, e = sg.Privacy(ctx, creds[1], &social.Privacy{FriendRequests: "everyone", Presence: "nobody"})
	check(e, "")
	conversations := make([]string, 2)
	for j, a := range []int{0, 2} {
		r, e := sg.Mutate(ctx, creds[a], ids[1], fmt.Sprintf("friend-send-%d", a), social.Request{Action: "send"})
		check(e, "")
		_, e = sg.Mutate(ctx, creds[1], ids[a], fmt.Sprintf("friend-accept-%d", a), social.Request{Action: "accept", RequestID: r.RequestID})
		check(e, "")
		v, e := ms.Open(ctx, creds[a], ids[1])
		check(e, "")
		conversations[j] = v.ConversationID
	}
	t.Log("friend/conversation fixtures ready")
	exec("INSERT INTO app.notification_preferences(account_id,account_event) VALUES($1,true)", ids[1])
	for _, i := range []int{1, 3} {
		token := "synthetic-calling-push-" + inst[i]
		cipher, e := delivery.Seal(pushKey, token, inst[i])
		check(e, "")
		exec("INSERT INTO app.push_devices(installation_id,account_id,session_id,platform,token_hash,token_cipher) VALUES($1,$2,$3,'android',$4,$5)", inst[i], ids[1], sessions[i], identity.Digest(token), cipher)
	}
	// Two instances compete for a single callee; exactly one rings, the other records busy.
	type result struct {
		v calling.Call
		e error
		a int
	}
	ch := make(chan result, 2)
	var wg sync.WaitGroup
	for j, s := range []*callingpg.Store{s1, s2} {
		wg.Add(1)
		go func(j int, s *callingpg.Store) {
			defer wg.Done()
			a := j * 2
			v, e := s.Start(ctx, creds[a], conversations[j], "audio", "start-race")
			ch <- result{v, e, a}
		}(j, s)
	}
	wg.Wait()
	close(ch)
	var current calling.Call
	caller := 0
	busy := 0
	for r := range ch {
		check(r.e, "")
		if r.v.State == "ringing" {
			current = r.v
			caller = r.a
		} else if r.v.State == "busy" {
			busy++
		} else {
			t.Fatal("unexpected state")
		}
	}
	if current.ID == "" || busy != 1 {
		t.Fatal("busy race")
	}
	v, e := s2.Start(ctx, creds[caller], current.Conversation, "audio", "start-race")
	check(e, "")
	if v.ID != current.ID {
		t.Fatal("duplicate start")
	}
	_, e = s2.Start(ctx, creds[caller], current.Conversation, "video", "start-race")
	check(e, apperror.Conflict)
	_, e = s1.Token(ctx, creds[caller], current.ID)
	check(e, apperror.Conflict)
	// Only the ringing peer produces push; existing durable retry normalizes to account_event.
	for i := 0; i < 2; i++ {
		worked, e := dispatcher.Step(ctx, []string{"push"})
		check(e, "")
		if !worked {
			t.Fatal("missing incoming push")
		}
	}
	exec("UPDATE app.delivery_outbox SET available_at=clock_timestamp() WHERE topic='push' AND state='pending' AND payload->>'installation_id'=ANY($1::text[])", inst)
	worked, e := dispatcher.Step(ctx, []string{"push"})
	check(e, "")
	if !worked || push.calls != 3 || push.kind != "account_event" {
		t.Fatal("generic push/retry")
	}
	t.Log("busy/start retry and offline push passed")
	// Device selection is serialized across instances. Acceptance is not media evidence.
	ch = make(chan result, 2)
	for j, a := range []int{1, 3} {
		wg.Add(1)
		go func(j, a int) {
			defer wg.Done()
			s := s1
			if j == 1 {
				s = s2
			}
			v, e := s.Command(ctx, creds[a], current.ID, "accept", fmt.Sprintf("accept-%d", a))
			ch <- result{v, e, a}
		}(j, a)
	}
	wg.Wait()
	close(ch)
	callee := 0
	accepted, conflicts := 0, 0
	for r := range ch {
		if r.e == nil {
			accepted++
			callee = r.a
			if r.v.State != "accepted" || r.v.MediaActive || r.v.Connected != nil {
				t.Fatal("accept falsely connected")
			}
		} else {
			check(r.e, apperror.Conflict)
			conflicts++
		}
	}
	if accepted != 1 || conflicts != 1 {
		t.Fatal("device race")
	}
	drain := func() {
		t.Helper()
		for i := 0; i < 30; i++ {
			worked, e = dispatcher.Step(ctx, []string{"private_call"})
			check(e, "")
			if !worked {
				return
			}
		}
		t.Fatal("unbounded call jobs")
	}
	drain()
	v, e = s2.Read(ctx, creds[caller], current.ID)
	check(e, "")
	if v.State != "connecting" || v.MediaActive {
		t.Fatal("provider empty room falsely connected", v.State)
	}
	tokenA, e := s1.Token(ctx, creds[caller], current.ID)
	check(e, "")
	tokenB, e := s2.Token(ctx, creds[callee], current.ID)
	check(e, "")
	otherDevice := 1
	if callee == 1 {
		otherDevice = 3
	}
	_, e = s1.Token(ctx, creds[otherDevice], current.ID)
	check(e, apperror.Forbidden)
	outsider := 2
	if caller == 2 {
		outsider = 0
	}
	_, e = s1.Read(ctx, creds[outsider], current.ID)
	check(e, apperror.NotFound)
	join := func(token calling.Token, sid string) live.Event {
		return live.Event{ID: access.ID(), Type: "participant_joined", SessionID: token.Room, RoomSID: "RM_" + token.Room, AccountID: token.Identity, ParticipantSID: sid, ParticipantKind: "standard", ConnectionState: "active", At: time.Now().UTC()}
	}
	aEvent, bEvent := join(tokenA, "PA_A"), join(tokenB, "PA_B")
	check(s1.Ingest(ctx, aEvent), "")
	v, e = s1.Read(ctx, creds[caller], current.ID)
	check(e, "")
	if v.MediaActive {
		t.Fatal("single participant falsely connected")
	}
	check(s2.Ingest(ctx, bEvent), "")
	check(s1.Ingest(ctx, bEvent), "")
	changed := bEvent
	changed.ParticipantSID = "PA_forged"
	check(s1.Ingest(ctx, changed), apperror.Conflict)
	v, e = s2.Read(ctx, creds[callee], current.ID)
	check(e, "")
	if v.State != "connected" || v.Connected == nil || v.Accepted == nil || !v.MediaActive || v.Billing != "disabled" || v.Pricing != nil {
		t.Fatal("trusted connection", v.State, v.StateReason)
	}
	t.Log("selected devices and trusted joins passed")
	// Durable notification replay from the other pool; payload never carries tokens/rooms.
	inbox, e := ws.Poll(ctx, creds[callee], "", "", 50)
	check(e, "")
	raw, e := json.Marshal(inbox)
	check(e, "")
	if !strings.Contains(string(raw), current.ID) || strings.Contains(string(raw), tokenA.Token) || strings.Contains(string(raw), tokenA.Room) {
		t.Fatal("call replay isolation/payload")
	}
	outbox, e := ws.Poll(ctx, creds[outsider], "", "", 50)
	check(e, "")
	raw, e = json.Marshal(outbox)
	check(e, "")
	if strings.Contains(string(raw), current.ID) {
		t.Fatal("recipient leak")
	}
	// An explicit reconnect rotates opaque identities and epoch; retired evidence cannot reopen it.
	v, e = s1.Command(ctx, creds[caller], current.ID, "reconnect", "reconnect")
	check(e, "")
	if v.Epoch != 2 || v.MediaActive {
		t.Fatal("reconnect epoch")
	}
	check(s2.Ingest(ctx, live.Event{ID: access.ID(), Type: "participant_joined", SessionID: tokenA.Room, RoomSID: aEvent.RoomSID, AccountID: tokenA.Identity, ParticipantSID: "late", ParticipantKind: "standard", ConnectionState: "active", At: time.Now().UTC()}), "")
	drain()
	newA, e := s2.Token(ctx, creds[caller], current.ID)
	check(e, "")
	if newA.Room == tokenA.Room || newA.Identity == tokenA.Identity {
		t.Fatal("stale token epoch reused")
	}
	newB, e := s2.Token(ctx, creds[callee], current.ID)
	check(e, "")
	check(s1.Ingest(ctx, join(newA, "PA_A2")), "")
	check(s2.Ingest(ctx, join(newB, "PA_B2")), "")
	// Social block and call termination share the pair transaction. Unblock does not restore friendship/call.
	_, e = sg.Mutate(ctx, creds[callee], ids[caller], "call-block", social.Request{Action: "block"})
	check(e, "")
	_, e = s1.Token(ctx, creds[caller], current.ID)
	check(e, apperror.Forbidden)
	_, e = s2.Read(ctx, creds[callee], current.ID)
	check(e, apperror.Forbidden)
	_, e = s1.Command(ctx, creds[caller], current.ID, "cancel", "blocked-terminal-replay")
	check(e, apperror.Forbidden)
	_, e = s1.Command(ctx, creds[caller], current.ID, "reconnect", "reconnect")
	check(e, apperror.Forbidden)
	page, e := s2.History(ctx, creds[callee], "", 50)
	check(e, "")
	for _, c := range page.Items {
		if c.ID == current.ID {
			t.Fatal("blocked history leak")
		}
	}
	inbox, e = ws.Poll(ctx, creds[callee], "", "", 50)
	check(e, "")
	raw, e = json.Marshal(inbox)
	check(e, "")
	if strings.Contains(string(raw), current.ID) {
		t.Fatal("blocked notification replay")
	}
	check(s1.Report(ctx, creds[callee], current.ID, "report", "abuse"), "")
	check(s2.Report(ctx, creds[callee], current.ID, "report", "abuse"), "")
	check(s2.Report(ctx, creds[callee], current.ID, "report", "spam"), apperror.Conflict)
	drain()
	var state, reason string
	var slots int
	if e = op.QueryRow(ctx, "SELECT state,reason,(SELECT count(*) FROM app.private_call_slots WHERE call_id=c.id) FROM app.private_calls c WHERE id=$1", current.ID).Scan(&state, &reason, &slots); e != nil || state != "ended" || reason != "policy_revoked" || slots != 0 {
		t.Fatal("atomic block cleanup", e, state, reason, slots)
	}
	_, e = sg.Mutate(ctx, creds[callee], ids[caller], "call-unblock", social.Request{Action: "unblock"})
	check(e, "")
	_, e = s1.Start(ctx, creds[caller], current.Conversation, "video", "blocked-new")
	check(e, apperror.Forbidden)
	t.Log("epoch rotation, block, replay and exact room cleanup passed")
	// Use the other still-friend pair for video, cancellation, missed timeout and provider recovery.
	free := 2
	if caller == 2 {
		free = 0
	}
	conv := conversations[free/2]
	start := func(key string) calling.Call {
		t.Helper()
		v, e := s1.Start(ctx, creds[free], conv, "video", key)
		check(e, "")
		if v.State != "ringing" {
			t.Fatal("expected ringing", v.State)
		}
		return v
	}
	v = start("cancel-call")
	ended, e := s2.Command(ctx, creds[free], v.ID, "cancel", "cancel")
	check(e, "")
	retry, e := s1.Command(ctx, creds[free], v.ID, "cancel", "cancel")
	check(e, "")
	if retry.Revision != ended.Revision || ended.State != "cancelled" {
		t.Fatal("cancel retry")
	}
	drain()
	v = start("missed-call")
	exec("UPDATE app.private_calls SET deadline=clock_timestamp()-interval '1 second',next_recovery_at=clock_timestamp()-interval '1 hour' WHERE id=$1", v.ID)
	check(s2.Recover(ctx), "")
	missed, e := s2.Read(ctx, creds[free], v.ID)
	check(e, "")
	if missed.State != "missed" || missed.Reason != "unanswered" || missed.DurationMS != 0 {
		t.Fatal("missed")
	}
	drain()
	v = start("provider-failure")
	_, e = s2.Command(ctx, creds[1], v.ID, "accept", "video-accept")
	check(e, "")
	provider.mu.Lock()
	provider.failCreate = true
	provider.mu.Unlock()
	worked, e = dispatcher.Step(ctx, []string{"private_call"})
	check(e, "")
	if !worked {
		t.Fatal("missing durable create")
	}
	_, e = s1.Token(ctx, creds[free], v.ID)
	check(e, apperror.ServiceUnavailable)
	provider.mu.Lock()
	provider.failCreate = false
	provider.mu.Unlock()
	exec("UPDATE app.delivery_outbox SET available_at=clock_timestamp() WHERE topic='private_call' AND payload->>'call_id'=$1 AND state='pending'", v.ID)
	drain()
	videoA, e := s1.Token(ctx, creds[free], v.ID)
	check(e, "")
	videoB, e := s2.Token(ctx, creds[1], v.ID)
	check(e, "")
	check(s1.Ingest(ctx, join(videoA, "PA_VA")), "")
	check(s2.Ingest(ctx, join(videoB, "PA_VB")), "")
	// Verified disconnect/rejoin and provider-unknown reconciliation preserve first connection time.
	left := join(videoB, "PA_VB")
	left.Type = "participant_left"
	check(s1.Ingest(ctx, left), "")
	disconnected, e := s2.Read(ctx, creds[free], v.ID)
	check(e, "")
	if disconnected.State != "reconnecting" || disconnected.MediaActive {
		t.Fatal("disconnect state")
	}
	check(s2.Ingest(ctx, join(videoB, "PA_VB")), "")
	provider.mu.Lock()
	provider.failSnapshot = true
	provider.mu.Unlock()
	exec("UPDATE app.private_calls SET next_recovery_at=clock_timestamp()-interval '1 hour' WHERE id=$1", v.ID)
	check(s2.Recover(ctx), "")
	uncertain, e := s1.Read(ctx, creds[free], v.ID)
	check(e, "")
	if uncertain.State != "reconnecting" || uncertain.StateReason != "provider_unknown" {
		t.Fatal("provider failure reconnect", uncertain.State, uncertain.StateReason)
	}
	provider.mu.Lock()
	provider.failSnapshot = false
	provider.rooms[videoA.Room] = live.Snapshot{Exists: true, RoomSID: "RM_" + videoA.Room, Capacity: 2, Participants: []live.Participant{{Identity: videoA.Identity, SID: "PA_VA", Kind: "standard", ConnectionState: "active"}, {Identity: videoB.Identity, SID: "PA_VB", Kind: "standard", ConnectionState: "active"}}}
	provider.mu.Unlock()
	exec("UPDATE app.private_calls SET next_recovery_at=clock_timestamp()-interval '1 hour' WHERE id=$1", v.ID)
	check(s1.Recover(ctx), "")
	restored, e := s2.Read(ctx, creds[free], v.ID)
	check(e, "")
	if restored.State != "connected" || restored.Connected == nil || !restored.Connected.Equal(*disconnected.Connected) {
		t.Fatal("trusted recovery first-connection invariant")
	}
	// Unexpected media publication closes the room. It never grants screen sharing.
	track := join(videoA, "PA_VA")
	track.Type = "track_published"
	track.Track = live.Track{ID: "TR_forbidden", Source: "screen_share"}
	check(s2.Ingest(ctx, track), "")
	failed, e := s1.Read(ctx, creds[free], v.ID)
	check(e, "")
	if failed.State != "failed" || failed.Reason != "unauthorized_source" {
		t.Fatal("source policy")
	}
	drain()
	// Explicit default-deny staff permission, participant reports do not grant inspection.
	check(s1.Terminate(ctx, creds[free], v.ID, "moderate", "Synthetic termination"), apperror.Forbidden)
	// Current restricted/deleted/banned peer gates, token/session revocation, cursor bounds.
	for _, status := range []string{"restricted"} {
		exec("UPDATE app.identity_accounts SET status=$2 WHERE id=$1", ids[1], status)
		_, e = s1.Start(ctx, creds[free], conv, "audio", "restricted-"+status)
		check(e, apperror.Forbidden)
		exec("UPDATE app.identity_accounts SET status='active' WHERE id=$1", ids[1])
	}
	exec("UPDATE app.identity_installations SET restricted=true WHERE id=$1", inst[free])
	_, e = s1.Start(ctx, creds[free], conv, "audio", "device-banned")
	if e == nil {
		t.Fatal("restricted installation authenticated")
	}
	exec("UPDATE app.identity_installations SET restricted=false WHERE id=$1", inst[free])
	// Hard deletion of retained participants is blocked by foreign keys; missing credentials cannot authorize.
	if _, e = op.Exec(ctx, "DELETE FROM app.identity_accounts WHERE id=$1", ids[free]); e == nil {
		t.Fatal("retained account erased")
	}
	_, e = s1.Start(ctx, access.Credentials{Access: strings.Repeat("z", 43), Installation: inst[free]}, conv, "audio", "missing-account")
	check(e, apperror.Unauthenticated)
	v = start("revoked-session")
	_, e = s1.Command(ctx, creds[1], v.ID, "accept", "revoked-accept")
	check(e, "")
	drain()
	exec("UPDATE app.identity_sessions SET revoked=true WHERE id=$1", sessions[free])
	_, e = s1.Token(ctx, creds[free], v.ID)
	check(e, apperror.Unauthenticated)
	exec("UPDATE app.private_calls SET next_recovery_at=clock_timestamp()-interval '1 hour' WHERE id=$1", v.ID)
	check(s2.Recover(ctx), "")
	drain()
	if e = op.QueryRow(ctx, "SELECT state,reason FROM app.private_calls WHERE id=$1", v.ID).Scan(&state, &reason); e != nil || state != "ended" || reason != "session_revoked" {
		t.Fatal("revoked recovery", e, state, reason)
	}
	exec("UPDATE app.identity_sessions SET revoked=false WHERE id=$1", sessions[free])
	// Explicit callee responses and selected-session hangup are separate terminal transitions.
	for _, action := range []string{"reject", "busy"} {
		v = start("explicit-" + action)
		r, e := s2.Command(ctx, creds[1], v.ID, action, "response-"+action)
		check(e, "")
		want := action
		if action == "reject" {
			want = "rejected"
		}
		if r.State != want {
			t.Fatal("response state", r.State)
		}
		drain()
	}
	v = start("moderated-call")
	exec("INSERT INTO app.access_overrides(account_id,action,allowed,expires_at) VALUES($1,'calls.terminate',true,clock_timestamp()+interval '5 minutes')", ids[free])
	check(s1.Terminate(ctx, creds[free], v.ID, "terminate-once", "Synthetic call safety report"), "")
	check(s2.Terminate(ctx, creds[free], v.ID, "terminate-once", "Synthetic call safety report"), "")
	var audits int
	if e = op.QueryRow(ctx, "SELECT count(*) FROM app.access_audit WHERE actor=$1 AND target=$2 AND action='calls.terminate'", ids[free], v.ID).Scan(&audits); e != nil || audits != 1 {
		t.Fatal("termination audit retry", e, audits)
	}
	drain()
	v = start("hangup-call")
	_, e = s2.Command(ctx, creds[1], v.ID, "accept", "hangup-accept")
	check(e, "")
	r, e := s1.Command(ctx, creds[free], v.ID, "hangup", "hangup")
	check(e, "")
	if r.State != "ended" || r.Connected != nil || r.DurationMS != 0 {
		t.Fatal("hangup before media")
	}
	drain()
	// Strict authenticated API returns match the standalone contract with safe real DTOs.
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h, e := callinghttp.New(s1, logger)
	check(e, "")
	base, e := config.Load(func(string) (string, bool) { return "", false })
	check(e, "")
	router, e := httpserver.NewRouter(base.HTTP, logger, httpserver.NewLifecycle(nil), h.Mount)
	check(e, "")
	fixtures := []map[string]any{}
	for _, f := range []struct{ path, schema string }{{"/api/v1/calls/" + v.ID, "CallResponse"}, {"/api/v1/calls?limit=2", "HistoryResponse"}} {
		req := httptest.NewRequest("GET", f.path, nil)
		req.Header.Set("Authorization", "Bearer "+creds[free].Access)
		req.Header.Set("X-Installation-ID", creds[free].Installation)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("calling API", w.Code)
		}
		var body map[string]any
		if e = json.Unmarshal(w.Body.Bytes(), &body); e != nil {
			t.Fatal(e)
		}
		fixtures = append(fixtures, map[string]any{"schema": f.schema, "body": body})
	}
	rawFixtures, e := json.Marshal(fixtures)
	check(e, "")
	if e = os.WriteFile("/private/tmp/biho-calling-actual.json", rawFixtures, 0600); e != nil {
		t.Fatal(e)
	}
	t.Log("terminal responses, audited termination, authenticated API contracts passed")
	page, e = s1.History(ctx, creds[free], "", 2)
	check(e, "")
	if !page.More || page.Next == nil || len(page.Items) != 2 {
		t.Fatal("cursor first page")
	}
	next, e := s2.History(ctx, creds[free], *page.Next, 2)
	check(e, "")
	for _, a := range page.Items {
		for _, b := range next.Items {
			if a.ID == b.ID {
				t.Fatal("cursor overlap")
			}
		}
	}
	_, e = s1.History(ctx, creds[free], "forged", 2)
	check(e, apperror.ValidationFailed)
	disabled, e := callingpg.New(p1, false, limits, provider, "https://rtc.invalid")
	check(e, "")
	_, e = disabled.Start(ctx, creds[free], conv, "audio", "disabled")
	check(e, apperror.Forbidden)
	// App role cannot modify evidence or already-terminal immutable timing metadata.
	_, e = p1.Exec(ctx, "UPDATE app.private_calls SET duration_ms=duration_ms+1 WHERE id=$1", v.ID)
	if e == nil {
		t.Fatal("terminal metadata mutable")
	}
	_, e = p1.Exec(ctx, "DELETE FROM app.private_call_evidence WHERE call_id=$1", v.ID)
	if e == nil {
		t.Fatal("evidence erasable")
	}
	after := messengerFinancialReceipt(t, ctx, op)
	if before != after {
		t.Fatal("financial records changed")
	}
	t.Logf("PASS two-instance lifecycle/busy/device/epoch/replay/block/source/retry/timeout/revocation/privacy;14 financial tables unchanged SHA256=%s", after)
}

func callingCleanup(t *testing.T, op *pgx.Conn, ids, inst []string, manifestPath string) {
	clean, done := context.WithTimeout(context.Background(), 45*time.Second)
	defer done()
	tx, e := op.Begin(clean)
	if e != nil {
		t.Error("cleanup begin, manifest retained", e)
		return
	}
	defer tx.Rollback(clean)
	calls := "SELECT id FROM app.private_calls WHERE caller_id=ANY($1::text[]) OR callee_id=ANY($1::text[])"
	convs := "SELECT id FROM app.messenger_conversations WHERE low_id=ANY($1::text[]) OR high_id=ANY($1::text[])"
	sqls := []string{"DELETE FROM app.delivery_outbox WHERE topic='private_call' AND payload->>'call_id' IN(" + calls + ") OR topic='push' AND payload->>'installation_id'=ANY($2::text[])", "DELETE FROM app.notifications WHERE account_id=ANY($1::text[])", "DELETE FROM app.push_devices WHERE account_id=ANY($1::text[])", "DELETE FROM app.notification_preferences WHERE account_id=ANY($1::text[])", "DELETE FROM app.ws_connections WHERE account_id=ANY($1::text[])", "DELETE FROM app.messenger_events WHERE conversation_id IN(" + convs + ")"}
	for _, table := range []string{"call_payment_intents", "call_billing_events", "call_billing_receipts", "call_billing_snapshots", "private_call_reports", "private_call_segments", "private_call_evidence", "private_call_events", "private_call_history", "private_call_rooms", "private_call_slots", "private_call_members"} {
		sqls = append(sqls, "DELETE FROM app."+table+" WHERE call_id IN("+calls+")")
	}
	sqls = append(sqls, "DELETE FROM app.private_call_commands WHERE actor_id=ANY($1::text[])", "DELETE FROM app.private_calls WHERE id IN("+calls+")", "DELETE FROM app.call_price_quotes WHERE actor_id=ANY($1::text[])", "DELETE FROM app.messenger_members WHERE conversation_id IN("+convs+")", "DELETE FROM app.messenger_conversations WHERE id IN("+convs+")", "DELETE FROM app.messenger_commands WHERE actor_id=ANY($1::text[])", "DELETE FROM app.social_commands WHERE actor_id=ANY($1::text[])", "DELETE FROM app.access_audit WHERE actor=ANY($1::text[])", "DELETE FROM app.access_assignments WHERE account_id=ANY($1::text[])", "DELETE FROM app.access_overrides WHERE account_id=ANY($1::text[])", "DELETE FROM app.social_edges WHERE owner_id=ANY($1::text[]) OR peer_id=ANY($1::text[])", "DELETE FROM app.social_block_history WHERE actor_id=ANY($1::text[]) OR target_id=ANY($1::text[])", "DELETE FROM app.call_price_commands WHERE actor_id=ANY($1::text[])", "UPDATE app.call_price_heads SET version_id=CASE call_type WHEN 'audio' THEN '00000000000000000000000000002401' ELSE '00000000000000000000000000002402' END WHERE version_id IN(SELECT id FROM app.call_price_versions WHERE actor_id=ANY($1::text[]))", "DELETE FROM app.call_price_versions WHERE actor_id=ANY($1::text[])", "DELETE FROM app.identity_sessions WHERE account_id=ANY($1::text[])", "DELETE FROM app.identity_accounts WHERE id=ANY($1::text[])", "DELETE FROM app.identity_installations WHERE id=ANY($2::text[])", "DELETE FROM app.identity_rate_limits WHERE scope_hash=ANY($3::text[])")
	hashes := []string{}
	for _, id := range ids {
		for _, scope := range []string{"social:", "profiles-access:", "private-call-start:"} {
			hashes = append(hashes, identity.Digest(scope+id))
		}
	}
	batch := &pgx.Batch{}
	for _, sql := range sqls {
		batch.Queue("WITH fixture AS(SELECT $1::text[],$2::text[],$3::text[]) "+sql, ids, inst, hashes)
	}
	if e = tx.SendBatch(clean, batch).Close(); e != nil {
		t.Error("exact cleanup failed, manifest retained", e)
		return
	}
	var residue int
	if e = tx.QueryRow(clean, "SELECT (SELECT count(*) FROM app.identity_accounts WHERE id=ANY($1::text[]))+(SELECT count(*) FROM app.private_calls WHERE caller_id=ANY($1::text[]) OR callee_id=ANY($1::text[]))+(SELECT count(*) FROM app.notifications WHERE account_id=ANY($1::text[]))", ids).Scan(&residue); e != nil || residue != 0 {
		t.Error("cleanup residue", e)
		return
	}
	if e = tx.Commit(clean); e != nil {
		t.Error(e)
		return
	}
	if e = os.Remove(manifestPath); e != nil {
		t.Error(e)
	}
}
