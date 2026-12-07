//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/calling"
	callinghttp "github.com/Faysal9991/mega-backend/internal/modules/calling/httpapi"
	callingpg "github.com/Faysal9991/mega-backend/internal/modules/calling/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	deliverypg "github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/modules/messenger"
	messengerpg "github.com/Faysal9991/mega-backend/internal/modules/messenger/postgres"
	realtimepg "github.com/Faysal9991/mega-backend/internal/modules/realtime/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/social"
	socialpg "github.com/Faysal9991/mega-backend/internal/modules/social/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/wallet"
	walletpg "github.com/Faysal9991/mega-backend/internal/modules/wallet/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	"github.com/Faysal9991/mega-backend/internal/platform/httpserver"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestIntegrationCallPricing(t *testing.T) {
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" {
		t.Fatal("isolated acknowledgement")
	}
	load := func(prefix, role string) config.DatabaseConfig {
		c, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv(prefix + k) }, config.Test)
		if e != nil || c.Name != "biho_live_test" || c.User != role || (c.SSLMode != "require" && c.SSLMode != "verify-full") {
			t.Fatal("isolated configuration")
		}
		c.MaxConns = 4
		return c
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	cc, e := platform.ConnectionConfig(load("TEST_MIGRATION_", "biho_live_test_migrator"))
	if e != nil {
		t.Fatal(e)
	}
	op, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal("operator")
	}
	defer op.Close(context.Background())
	var db, role string
	if op.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role) != nil || db != "biho_live_test" || role != "biho_live_test_migrator" {
		t.Fatal("actual target")
	}
	before := messengerFinancialReceipt(t, ctx, op)
	var unsafe bool
	if op.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM app.call_price_versions WHERE actor_id IS NOT NULL) OR EXISTS(SELECT 1 FROM app.private_calls)").Scan(&unsafe) != nil || unsafe {
		t.Fatal("unrelated pricing/calls cannot be safely isolated")
	}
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
	l := calling.DefaultLimits()
	l.Database = 30 * time.Second
	l.Ring = time.Minute
	l.Connect = 2 * time.Minute
	l.Reconnect = time.Minute
	l.StartsPerMinute = 10
	s1, e := callingpg.New(p1, true, l, provider, "https://rtc.invalid")
	if e != nil {
		t.Fatal(e)
	}
	s2, e := callingpg.New(p2, true, l, provider, "https://rtc.invalid")
	if e != nil {
		t.Fatal(e)
	}
	w1, e := walletpg.New(p1, nil)
	if e != nil {
		t.Fatal(e)
	}
	w2, e := walletpg.New(p2, nil)
	if e != nil {
		t.Fatal(e)
	}
	s1.WithPayments(w1)
	s2.WithPayments(w2)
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
	dr, e := deliverypg.New(p2, nil, nil, config.DeliveryConfig{DatabaseTimeout: 30 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	dispatcher := deliverypg.Dispatcher{Repo: dr, Calls: s2, Workers: 1}
	ids := []string{access.ID(), access.ID(), access.ID()}
	inst := []string{access.ID(), access.ID(), access.ID()}
	sessions := []string{access.ID(), access.ID(), access.ID()}
	creds := make([]access.Credentials, 3)
	for i := range creds {
		creds[i] = access.Credentials{Access: strings.Repeat("p", 11) + access.ID(), Installation: inst[i]}
	}
	m, e := os.CreateTemp("", "biho-call-pricing-fixture-*.json")
	if e != nil {
		t.Fatal(e)
	}
	manifest := m.Name()
	if json.NewEncoder(m).Encode(map[string]any{"accounts": ids, "installations": inst, "sessions": sessions}) != nil {
		t.Fatal("manifest")
	}
	if m.Close() != nil {
		t.Fatal("manifest close")
	}
	defer callingCleanup(t, op, ids, inst, manifest)
	check := func(e error, want apperror.Code) {
		t.Helper()
		if want == "" && e != nil || want != "" && (e == nil || apperror.Public(e).Code() != want) {
			t.Fatalf("want%s got%v", want, e)
		}
	}
	exec := func(sql string, args ...any) { t.Helper(); _, e := op.Exec(ctx, sql, args...); check(e, "") }
	batch := &pgx.Batch{}
	for i, id := range ids {
		batch.Queue("INSERT INTO app.identity_accounts(id) VALUES($1)", id)
		batch.Queue("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic Pricing','')", id)
		batch.Queue("INSERT INTO app.identity_installations(id) VALUES($1)", inst[i])
		batch.Queue("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$2,$3,$4,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", sessions[i], id, inst[i], identity.Digest(creds[i].Access))
	}
	check(op.SendBatch(ctx, batch).Close(), "")
	_, e = s1.Price(ctx, creds[2], "audio")
	check(e, apperror.Forbidden)
	exec("INSERT INTO app.access_overrides(account_id,action,allowed,expires_at) VALUES($1,'calls.pricing.read',true,clock_timestamp()+interval '1 hour')", ids[2])
	audio, e := s1.Price(ctx, creds[2], "audio")
	check(e, "")
	_, e = s1.ChangePrice(ctx, creds[2], "audio", "no-write", calling.PriceChange{Previous: audio.ID, Rate: 10, Reason: "Synthetic reason"})
	check(e, apperror.Forbidden)
	exec("INSERT INTO app.access_overrides(account_id,action,allowed,expires_at) VALUES($1,'calls.pricing.write',true,clock_timestamp()+interval '1 hour')", ids[2])
	video, e := s2.Price(ctx, creds[2], "video")
	check(e, "")
	audio, e = s1.ChangePrice(ctx, creds[2], "audio", "audio-disabled", calling.PriceChange{Previous: audio.ID, Rate: 10, Reason: "Synthetic audio metadata"})
	check(e, "")
	video, e = s2.ChangePrice(ctx, creds[2], "video", "video-requested", calling.PriceChange{Previous: video.ID, Rate: 20, Requested: true, Reason: "Synthetic video metadata"})
	check(e, "")
	retry, e := s1.ChangePrice(ctx, creds[2], "video", "video-requested", calling.PriceChange{Previous: *video.Previous, Rate: 20, Requested: true, Reason: "Synthetic video metadata"})
	check(e, "")
	if retry.ID != video.ID {
		t.Fatal("price retry duplicated version")
	}
	_, e = s1.ChangePrice(ctx, creds[2], "video", "video-requested", calling.PriceChange{Previous: *video.Previous, Rate: 21, Requested: true, Reason: "Synthetic video metadata"})
	check(e, apperror.Conflict)
	if audio.Enabled || video.Enabled || audio.Unit != "unassigned" || video.Approval != "unapproved" {
		t.Fatal("financial gate")
	}
	_, e = sg.Privacy(ctx, creds[1], &social.Privacy{FriendRequests: "everyone", Presence: "nobody"})
	check(e, "")
	r, e := sg.Mutate(ctx, creds[0], ids[1], "pricing-friend", social.Request{Action: "send"})
	check(e, "")
	_, e = sg.Mutate(ctx, creds[1], ids[0], "pricing-accept", social.Request{Action: "accept", RequestID: r.RequestID})
	check(e, "")
	conv, e := ms.Open(ctx, creds[0], ids[1])
	check(e, "")
	cipher, e := delivery.Seal(bytes.Repeat([]byte{5}, 32), "synthetic-pricing-push-token", inst[1])
	check(e, "")
	exec("INSERT INTO app.notification_preferences(account_id,account_event) VALUES($1,true)", ids[1])
	exec("INSERT INTO app.push_devices(installation_id,account_id,session_id,platform,token_hash,token_cipher) VALUES($1,$2,$3,'android',$4,$5)", inst[1], ids[1], sessions[1], identity.Digest("synthetic-pricing-push-token"), cipher)
	oldQuote, e := s1.Quote(ctx, creds[0], conv.ConversationID, "audio", "old-quote")
	check(e, "")
	// Two instances and distinct keys/CAS: one version wins, no lost update.
	type result struct {
		p calling.Price
		e error
	}
	ch := make(chan result, 2)
	var wg sync.WaitGroup
	for i, s := range []*callingpg.Store{s1, s2} {
		wg.Add(1)
		go func(i int, s *callingpg.Store) {
			defer wg.Done()
			p, e := s.ChangePrice(ctx, creds[2], "audio", fmt.Sprintf("cas-%d", i), calling.PriceChange{Previous: audio.ID, Rate: int64(50 + i), Requested: true, Reason: "Synthetic concurrent metadata"})
			ch <- result{p, e}
		}(i, s)
	}
	wg.Wait()
	close(ch)
	wins, conflicts := 0, 0
	var active calling.Price
	for v := range ch {
		if v.e == nil {
			wins++
			active = v.p
		} else {
			check(v.e, apperror.Conflict)
			conflicts++
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatal("price CAS")
	}
	unchanged, e := s1.Price(ctx, creds[2], "video")
	check(e, "")
	if unchanged.ID != video.ID {
		t.Fatal("audio/video coupling")
	}
	_, e = s1.StartQuoted(ctx, creds[0], conv.ConversationID, "audio", oldQuote.ID, "stale-start")
	check(e, apperror.Conflict)
	stale, e := s2.Quote(ctx, creds[0], conv.ConversationID, "audio", "old-quote")
	check(e, "")
	if stale.Valid || !stale.Expires.Equal(oldQuote.Expires) {
		t.Fatal("stale retry refreshed")
	}
	expiry, e := s1.Quote(ctx, creds[0], conv.ConversationID, "audio", "expiry")
	check(e, "")
	exec("UPDATE app.call_price_quotes SET expires_at=created_at+interval '1 microsecond' WHERE id=$1", expiry.ID)
	_, e = s1.StartQuoted(ctx, creds[0], conv.ConversationID, "audio", expiry.ID, "expired-start")
	check(e, apperror.Conflict)
	quote, e := s1.Quote(ctx, creds[0], conv.ConversationID, "audio", "fresh")
	check(e, "")
	_, e = s2.StartQuoted(ctx, creds[1], conv.ConversationID, "audio", quote.ID, "foreign-quote")
	check(e, apperror.NotFound)
	_, e = s1.StartQuoted(ctx, creds[0], conv.ConversationID, "video", quote.ID, "wrong-type")
	check(e, apperror.Conflict)
	type started struct {
		c calling.Call
		e error
	}
	starts := make(chan started, 2)
	for _, s := range []*callingpg.Store{s1, s2} {
		wg.Add(1)
		go func(s *callingpg.Store) {
			defer wg.Done()
			v, e := s.StartQuoted(ctx, creds[0], conv.ConversationID, "audio", quote.ID, "start-once")
			starts <- started{v, e}
		}(s)
	}
	wg.Wait()
	close(starts)
	var call calling.Call
	for v := range starts {
		check(v.e, "")
		if call.ID != "" && call.ID != v.c.ID {
			t.Fatal("duplicate calls")
		}
		call = v.c
	}
	receipt, e := s2.Receipt(ctx, creds[0], call.ID)
	check(e, "")
	if receipt.State != "blocked_policy" || receipt.Policy.ID != active.ID || receipt.Amount != nil || receipt.BillableMS != nil || receipt.Payer != nil || receipt.FinancialEffect != "none" {
		t.Fatal("snapshot/gate receipt")
	}
	_, e = s1.Receipt(ctx, creds[2], call.ID)
	check(e, apperror.NotFound)
	_, e = s1.Command(ctx, creds[1], call.ID, "accept", "price-call-accept")
	check(e, "")
	provider.mu.Lock()
	provider.failCreate = true
	provider.mu.Unlock()
	worked, e := dispatcher.Step(ctx, []string{"private_call"})
	check(e, "")
	if !worked {
		t.Fatal("create not durable")
	}
	var retryPending, billingPush bool
	check(op.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM app.delivery_outbox WHERE topic='private_call' AND payload->>'call_id'=$1 AND state='pending' AND error_code='PROVIDER_UNAVAILABLE')", call.ID).Scan(&retryPending), "")
	if !retryPending {
		t.Fatal("provider failure not durably retried")
	}
	check(op.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM app.delivery_outbox o JOIN app.notifications n ON n.id=o.payload->>'notification_id' WHERE o.topic='push' AND n.kind='call_billing' AND n.account_id=ANY($1::text[]))", ids).Scan(&billingPush), "")
	if billingPush {
		t.Fatal("billing queued offline push")
	}
	// Durable idempotent intents use Wallet denial, never choose the actor as payer.
	type intended struct {
		v calling.Intent
		e error
	}
	intents := make(chan intended, 2)
	for _, s := range []*callingpg.Store{s1, s2} {
		wg.Add(1)
		go func(s *callingpg.Store) {
			defer wg.Done()
			v, e := s.PaymentIntent(ctx, creds[0], call.ID, "reserve", "intent-once")
			intents <- intended{v, e}
		}(s)
	}
	wg.Wait()
	close(intents)
	once := ""
	for v := range intents {
		check(v.e, "")
		if once != "" && once != v.v.ID {
			t.Fatal("duplicate intents")
		}
		once = v.v.ID
		if v.v.State != "blocked_policy" || v.v.WalletOperation != nil {
			t.Fatal("fake reservation")
		}
	}
	_, e = s2.PaymentIntent(ctx, creds[0], call.ID, "charge", "intent-once")
	check(e, apperror.Conflict)
	for _, action := range []string{"charge", "settle", "refund"} {
		check(w1.PrivateCallPayment(ctx, creds[0], wallet.PrivateCallPayment{CallID: call.ID, PolicyID: active.ID, Action: action, Key: "wallet-gate-" + action}), wallet.ConfigurationRequired)
	}
	t.Log("PASS permissions/CAS/type isolation/stale/expired quotes/concurrent calls/intents; Wallet gate never inspects an unapproved payer balance")
	current, e := s1.ChangePrice(ctx, creds[2], "audio", "disable-head", calling.PriceChange{Previous: active.ID, Rate: 99, Reason: "Disable requested charges"})
	check(e, "")
	receipt, e = s2.Receipt(ctx, creds[0], call.ID)
	check(e, "")
	if receipt.Policy.ID != active.ID {
		t.Fatal("call repriced")
	}
	receipt, e = s1.Receipt(ctx, creds[0], call.ID)
	check(e, "")
	if receipt.Evidence != "not_available" || receipt.BillableMS != nil {
		t.Fatal("accept billed")
	}
	exec("UPDATE app.private_calls SET deadline=clock_timestamp()-interval '1 second' WHERE id=$1", call.ID)
	_, e = s1.Read(ctx, creds[0], call.ID)
	check(e, "")
	provider.mu.Lock()
	provider.failCreate = false
	provider.mu.Unlock()
	exec("UPDATE app.delivery_outbox SET available_at=clock_timestamp() WHERE topic='private_call' AND payload->>'call_id'=$1", call.ID)
	drain := func() {
		t.Helper()
		for range 15 {
			ok, e := dispatcher.Step(ctx, []string{"private_call"})
			check(e, "")
			if !ok {
				return
			}
		}
		t.Fatal("unbounded jobs")
	}
	drain()
	receipt, e = s1.Receipt(ctx, creds[0], call.ID)
	check(e, "")
	if receipt.State != "closed_no_charge" || receipt.Amount != nil {
		t.Fatal("provider outage charged")
	}
	// Disabled head creates a fresh immutable no-charge snapshot without a quote.
	free, e := s2.Start(ctx, creds[0], conv.ConversationID, "audio", "disabled-start")
	check(e, "")
	disabled, e := s1.Receipt(ctx, creds[0], free.ID)
	check(e, "")
	if disabled.State != "disabled" || disabled.Policy.ID != current.ID {
		t.Fatal("disabled policy")
	}
	_, e = s2.Command(ctx, creds[0], free.ID, "cancel", "disabled-cancel")
	check(e, "")
	drain()
	// Connection observations and gaps never become billable proof.
	vcall, e := s1.Start(ctx, creds[0], conv.ConversationID, "video", "video-start")
	check(e, "")
	_, e = s2.Command(ctx, creds[1], vcall.ID, "accept", "video-accept")
	check(e, "")
	drain()
	var room string
	check(op.QueryRow(ctx, "SELECT room_name FROM app.private_call_rooms WHERE call_id=$1 AND epoch=1", vcall.ID).Scan(&room), "")
	rows, e := op.Query(ctx, "SELECT identity FROM app.private_call_members WHERE call_id=$1 ORDER BY account_id", vcall.ID)
	check(e, "")
	identities := []string{}
	for rows.Next() {
		var v string
		check(rows.Scan(&v), "")
		identities = append(identities, v)
	}
	rows.Close()
	if len(identities) != 2 {
		t.Fatal("members")
	}
	var leave live.Event
	for i, id := range identities {
		event := live.Event{ID: access.ID(), Type: "participant_joined", SessionID: room, RoomSID: "RM_" + room, AccountID: id, ParticipantSID: fmt.Sprintf("PA_price_%d", i), ParticipantKind: "standard", ConnectionState: "active", At: time.Now().UTC()}
		check(s1.Ingest(ctx, event), "")
		leave = event
	}
	connected, e := s2.Receipt(ctx, creds[0], vcall.ID)
	check(e, "")
	if connected.Evidence != "unproven" || connected.BillableMS != nil {
		t.Fatal("sampled presence billed")
	}
	leave.ID = access.ID()
	leave.Type = "participant_left"
	leave.At = time.Now().UTC()
	check(s2.Ingest(ctx, leave), "")
	gap, e := s1.Receipt(ctx, creds[0], vcall.ID)
	check(e, "")
	if gap.Evidence != "discontinuous" || gap.Amount != nil {
		t.Fatal("gap billed")
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h, e := callinghttp.New(s1, logger)
	check(e, "")
	base, e := config.Load(func(string) (string, bool) { return "", false })
	check(e, "")
	router, e := httpserver.NewRouter(base.HTTP, logger, httpserver.NewLifecycle(nil), h.Mount)
	check(e, "")
	userReq := httptest.NewRequest("GET", "/api/v1/calls/"+vcall.ID+"/billing", nil)
	userReq.Header.Set("Authorization", "Bearer "+creds[0].Access)
	userReq.Header.Set("X-Installation-ID", inst[0])
	userRec := httptest.NewRecorder()
	router.ServeHTTP(userRec, userReq)
	if userRec.Code != 200 {
		t.Fatal("actual user receipt", userRec.Code)
	}
	var userBody map[string]any
	check(json.Unmarshal(userRec.Body.Bytes(), &userBody), "")
	inbox, e := ws.Poll(ctx, creds[0], "", "", 50)
	check(e, "")
	raw, e := json.Marshal(inbox)
	check(e, "")
	if !strings.Contains(string(raw), "call_billing") || strings.Contains(string(raw), "Synthetic concurrent metadata") || strings.Contains(string(raw), ids[2]) {
		t.Fatal("safe billing hints")
	}
	_, e = sg.Mutate(ctx, creds[1], ids[0], "billing-block", social.Request{Action: "block"})
	check(e, "")
	_, e = s2.Receipt(ctx, creds[0], vcall.ID)
	check(e, apperror.Forbidden)
	_, e = s2.PaymentIntent(ctx, creds[0], call.ID, "reserve", "intent-once")
	check(e, apperror.Forbidden)
	inbox, e = ws.Poll(ctx, creds[0], "", "", 50)
	check(e, "")
	raw, e = json.Marshal(inbox)
	check(e, "")
	if strings.Contains(string(raw), "call_billing") {
		t.Fatal("blocked billing replay")
	}
	drain()
	// Actual strict API projection excludes admin audit details and all monetary fields remain null.
	req := httptest.NewRequest("GET", "/api/v1/admin/calls/pricing/audio", nil)
	req.Header.Set("Authorization", "Bearer "+creds[2].Access)
	req.Header.Set("X-Installation-ID", inst[2])
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("actual policy API", rec.Code)
	}
	var body map[string]any
	check(json.Unmarshal(rec.Body.Bytes(), &body), "")
	fixtures := []map[string]any{{"schema": "PriceResponse", "body": body}, {"schema": "ReceiptResponse", "body": userBody}}
	b, e := json.Marshal(fixtures)
	check(e, "")
	check(os.WriteFile("/private/tmp/biho-call-pricing-actual.json", b, 0600), "")
	history, e := s2.Prices(ctx, creds[2], "audio", "", 2)
	check(e, "")
	if !history.More || history.Next == nil || len(history.Items) != 2 {
		t.Fatal("indexed price history")
	}
	next, e := s1.Prices(ctx, creds[2], "audio", *history.Next, 2)
	check(e, "")
	for _, a := range history.Items {
		for _, b := range next.Items {
			if a.ID == b.ID {
				t.Fatal("cursor overlap")
			}
		}
	}
	_, e = p1.Exec(ctx, "UPDATE app.call_price_versions SET rate=1 WHERE id=$1", active.ID)
	if e == nil {
		t.Fatal("mutable price")
	}
	_, e = p1.Exec(ctx, "UPDATE app.call_billing_receipts SET revision=revision+1,call_revision=call_revision+1 WHERE call_id=$1", call.ID)
	if e == nil {
		t.Fatal("mutable terminal receipt")
	}
	after := messengerFinancialReceipt(t, ctx, op)
	if before != after {
		t.Fatal("financial fingerprints changed")
	}
	t.Logf("PASS receipts/missing/discontinuous media/provider failure/disabled engine/private replay;14 financial fingerprints unchanged SHA256=%s", after)
}
