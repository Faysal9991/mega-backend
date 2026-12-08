//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	deliverypg "github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/feed"
	feedhttp "github.com/Faysal9991/mega-backend/internal/modules/feed/httpapi"
	feedpg "github.com/Faysal9991/mega-backend/internal/modules/feed/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	realtimepg "github.com/Faysal9991/mega-backend/internal/modules/realtime/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/social"
	socialpg "github.com/Faysal9991/mega-backend/internal/modules/social/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	"github.com/Faysal9991/mega-backend/internal/platform/httpserver"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestIntegrationFeed(t *testing.T) {
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" {
		t.Fatal("acknowledged isolated database required")
	}
	load := func(prefix, role string) config.DatabaseConfig {
		c, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv(prefix + k) }, config.Test)
		if e != nil || c.Name != "biho_live_test" || c.User != role || (c.SSLMode != "require" && c.SSLMode != "verify-full") {
			t.Fatal("isolated settings")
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
		t.Fatal("isolated operator")
	}
	defer op.Close(context.Background())
	var db, role string
	if op.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role) != nil || db != "biho_live_test" || role != "biho_live_test_migrator" {
		t.Fatal("actual guard")
	}
	before := messengerFinancialReceipt(t, ctx, op)
	if e = os.WriteFile("/private/tmp/biho-feed-before.sha256", []byte(before), 0600); e != nil {
		t.Fatal(e)
	}
	var pendingPush bool
	if op.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM app.delivery_outbox WHERE topic='push' AND state IN('pending','running'))").Scan(&pendingPush) != nil || pendingPush {
		t.Fatal("unrelated push jobs cannot be safely isolated")
	}
	var exists bool
	if op.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM app.feed_posts)").Scan(&exists) != nil || exists {
		t.Fatal("unrelated Feed content cannot be isolated")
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
	s1, e := feedpg.New(p1, 30*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	s2, e := feedpg.New(p2, 30*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	sg, e := socialpg.New(p1, 30*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	ws, e := realtimepg.New(p2)
	if e != nil {
		t.Fatal(e)
	}
	ids := []string{access.ID(), access.ID(), access.ID(), access.ID()}
	inst := []string{access.ID(), access.ID(), access.ID(), access.ID()}
	sessions := []string{access.ID(), access.ID(), access.ID(), access.ID()}
	creds := make([]access.Credentials, 4)
	for i := range creds {
		creds[i] = access.Credentials{Access: strings.Repeat("f", 11) + access.ID(), Installation: inst[i]}
	}
	manifest, e := os.CreateTemp("", "biho-feed-fixture-*.json")
	if e != nil {
		t.Fatal(e)
	}
	manifestPath := manifest.Name()
	if json.NewEncoder(manifest).Encode(map[string]any{"accounts": ids, "installations": inst, "sessions": sessions}) != nil {
		t.Fatal("manifest")
	}
	if manifest.Close() != nil {
		t.Fatal("manifest close")
	}
	defer feedCleanup(t, op, ids, inst, manifestPath)
	check := func(e error, want apperror.Code) {
		t.Helper()
		if want == "" && e != nil || want != "" && (e == nil || apperror.Public(e).Code() != want) {
			t.Fatalf("want%s got%v", want, e)
		}
	}
	exec := func(sql string, args ...any) { t.Helper(); _, e := op.Exec(ctx, sql, args...); check(e, "") }
	seed := &pgx.Batch{}
	for i, id := range ids {
		seed.Queue("INSERT INTO app.identity_accounts(id) VALUES($1)", id)
		seed.Queue("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic Feed','')", id)
		seed.Queue("INSERT INTO app.identity_installations(id) VALUES($1)", inst[i])
		seed.Queue("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$2,$3,$4,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", sessions[i], id, inst[i], identity.Digest(creds[i].Access))
	}
	check(op.SendBatch(ctx, seed).Close(), "")
	objects := &messengerObjects{data: map[string][]byte{}}
	key := bytes.Repeat([]byte{4}, 32)
	dr, e := deliverypg.New(p1, nil, objects, config.DeliveryConfig{MediaEnabled: true, Prefix: "feed-fixture-" + access.ID(), PublicURL: "https://public.invalid", Timeout: time.Second, DatabaseTimeout: 30 * time.Second, TokenKey: config.Secret(base64.StdEncoding.EncodeToString(key))})
	check(e, "")
	var pixels bytes.Buffer
	check(png.Encode(&pixels, image.NewNRGBA(image.Rect(0, 0, 2, 2))), "")
	data := pixels.Bytes()
	sum := sha256.Sum256(data)
	checksum := base64.StdEncoding.EncodeToString(sum[:])
	upload := func(purpose, key string) string {
		t.Helper()
		u, e := dr.Upload(ctx, creds[0], key, delivery.Upload{Purpose: purpose, ContentType: "image/png", Size: int64(len(data)), SHA256: checksum})
		check(e, "")
		var objectKey string
		check(op.QueryRow(ctx, "SELECT object_key FROM app.delivery_assets WHERE id=$1", u.Asset.ID).Scan(&objectKey), "")
		objects.mu.Lock()
		objects.data[objectKey] = append([]byte(nil), data...)
		objects.mu.Unlock()
		a, e := dr.Complete(ctx, creds[0], u.Asset.ID)
		check(e, "")
		if a.State != "ready" || a.URL != "" || a.ThumbnailURL != "" {
			t.Fatal("private media approval")
		}
		return a.ID
	}
	// Existing Media processor and object privacy, not fabricated READY approvals.
	img := upload("feed_image", "feed-image")
	img2 := upload("feed_image", "feed-image-two")
	msgImg := upload("messenger_image", "messenger-image")
	_, e = dr.ReadPrivate(ctx, img, false)
	check(e, apperror.NotFound)
	_, e = dr.ReadFeedImage(ctx, msgImg, false)
	check(e, apperror.NotFound)
	run := func(s *feedpg.Store, a int, id, key string, in feed.Command, want apperror.Code) feed.Result {
		t.Helper()
		v, e := s.Command(ctx, creds[a], id, key, in)
		check(e, want)
		return v
	}
	only := run(s1, 0, "", "private", feed.Command{Action: "create", Text: "private Bengali গোপন 😀", Visibility: "only_me"}, "")
	_, e = s2.Get(ctx, creds[1], only.Post)
	check(e, apperror.NotFound)
	run(s1, 1, "", "foreign-image", feed.Command{Action: "create", Images: []string{img, img2}, Visibility: "public"}, apperror.ValidationFailed)
	run(s1, 0, "", "messenger-leak", feed.Command{Action: "create", Images: []string{msgImg}, Visibility: "public"}, apperror.ValidationFailed)
	root := run(s1, 0, "", "public", feed.Command{Action: "create", Text: "বাংলা English 😀 public", Images: []string{img, img2}, Visibility: "public"}, "")
	b, e := s2.Get(ctx, creds[1], root.Post)
	check(e, "")
	if strings.Contains(string(b), "approved/") || strings.Contains(string(b), "private Bengali") {
		t.Fatal("storage/private content leak")
	}
	_, e = sg.Privacy(ctx, creds[1], &social.Privacy{FriendRequests: "everyone", Presence: "nobody"})
	check(e, "")
	req, e := sg.Mutate(ctx, creds[0], ids[1], "feed-friend", social.Request{Action: "send"})
	check(e, "")
	_, e = sg.Mutate(ctx, creds[1], ids[0], "feed-accept", social.Request{Action: "accept", RequestID: req.RequestID})
	check(e, "")
	_, e = sg.Mutate(ctx, creds[2], ids[0], "feed-follow", social.Request{Action: "follow"})
	check(e, "")
	exec("INSERT INTO app.notification_preferences(account_id,account_event) VALUES($1,true)", ids[0])
	cipher, e := delivery.Seal(key, "synthetic-feed-push-token", inst[0])
	check(e, "")
	exec("INSERT INTO app.push_devices(installation_id,account_id,session_id,platform,token_hash,token_cipher) VALUES($1,$2,$3,'android',$4,$5)", inst[0], ids[0], sessions[0], identity.Digest("synthetic-feed-push-token"), cipher)
	// Two nodes, one actor/key; one reaction and one notification survive retries.
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, s := range []*feedpg.Store{s1, s2} {
		wg.Add(1)
		go func(s *feedpg.Store) {
			defer wg.Done()
			_, e := s.Command(ctx, creds[1], root.Post, "like-once", feed.Command{Action: "react", Emoji: "👍"})
			errs <- e
		}(s)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		check(e, "")
	}
	run(s2, 1, root.Post, "like-no-op", feed.Command{Action: "react", Emoji: "👍"}, "")
	run(s2, 2, root.Post, "like-two", feed.Command{Action: "react", Emoji: "❤️"}, "")
	b, e = s1.Get(ctx, creds[0], root.Post)
	check(e, "")
	var post map[string]any
	check(json.Unmarshal(b, &post), "")
	if post["reaction_count"] != float64(2) {
		t.Fatal("reaction counter", string(b))
	}
	run(s1, 1, root.Post, "unlike", feed.Command{Action: "react"}, "")
	run(s1, 1, root.Post, "like-once", feed.Command{Action: "react", Emoji: "❤️"}, apperror.Conflict)
	// Concurrent comment inserts; fixed depth, safe tombstones and aggregate counters.
	results := make(chan feed.Result, 2)
	errs = make(chan error, 2)
	for i, s := range []*feedpg.Store{s1, s2} {
		wg.Add(1)
		go func(i int, s *feedpg.Store) {
			defer wg.Done()
			v, e := s.Command(ctx, creds[i+1], root.Post, "comment-once", feed.Command{Action: "comment", Text: "Concurrent মন্তব্য 😀"})
			results <- v
			errs <- e
		}(i, s)
	}
	wg.Wait()
	close(errs)
	close(results)
	for e := range errs {
		check(e, "")
	}
	parent := ""
	for v := range results {
		if v.Comment == nil {
			t.Fatal("comment result")
		}
		parent = *v.Comment
	}
	reply := run(s1, 0, root.Post, "reply", feed.Command{Action: "comment", Text: "reply", Parent: parent, Mentions: []string{ids[1]}}, "")
	child := run(s2, 1, root.Post, "child", feed.Command{Action: "comment", Text: "child", Parent: *reply.Comment}, "")
	run(s1, 2, root.Post, "too-deep", feed.Command{Action: "comment", Text: "no", Parent: *child.Comment}, apperror.ValidationFailed)
	run(s1, 0, root.Post, "delete-parent", feed.Command{Action: "delete_comment", Comment: parent}, "")
	comments, e := s2.Comments(ctx, creds[1], root.Post, "", 20)
	check(e, "")
	raw, e := json.Marshal(comments)
	check(e, "")
	if !strings.Contains(string(raw), `"deleted":true`) {
		t.Fatal("missing tombstone")
	}
	b, e = s1.Get(ctx, creds[0], root.Post)
	check(e, "")
	check(json.Unmarshal(b, &post), "")
	if post["comment_count"] != float64(3) {
		t.Fatal("comment counter")
	}
	share := run(s1, 1, "", "share", feed.Command{Action: "share", Original: root.Post, Text: "attributed share", Visibility: "public"}, "")
	b, e = s2.Get(ctx, creds[2], share.Post)
	check(e, "")
	if !strings.Contains(string(b), ids[0]) || !strings.Contains(string(b), root.Post) {
		t.Fatal("original attribution")
	}
	_, e = s2.Image(ctx, creds[2], share.Post, img)
	check(e, "")
	run(s1, 0, root.Post, "friends-only", feed.Command{Action: "edit", Text: "friend-only secret", Images: []string{img, img2}, Visibility: "friends", Revision: 1}, "")
	_, e = s2.Get(ctx, creds[2], share.Post)
	check(e, apperror.NotFound)
	following, e := s2.List(ctx, creds[2], "following", "", "", 20)
	check(e, "")
	raw, e = json.Marshal(following)
	check(e, "")
	if strings.Contains(string(raw), "friend-only secret") || strings.Contains(string(raw), root.Post) {
		t.Fatal("follow bypassed privacy")
	}
	_, e = s2.Get(ctx, creds[1], share.Post)
	check(e, "")
	run(s1, 0, root.Post, "stale-edit", feed.Command{Action: "edit", Text: "stale", Visibility: "public", Revision: 1}, apperror.Conflict)
	run(s1, 0, root.Post, "public-again", feed.Command{Action: "edit", Text: "public again", Images: []string{img, img2}, Visibility: "public", Revision: 2}, "")
	run(s2, 2, root.Post, "hide", feed.Command{Action: "hide"}, "")
	_, e = s1.Get(ctx, creds[2], share.Post)
	check(e, apperror.NotFound)
	run(s2, 2, root.Post, "hide", feed.Command{Action: "hide"}, "")
	run(s2, 2, root.Post, "unhide", feed.Command{Action: "unhide"}, "")
	run(s2, 2, root.Post, "report", feed.Command{Action: "report", Reason: "abuse"}, "")
	// Public, friends, following and profile lists are cursor-bound and omit Only Me.
	for _, mode := range []string{"public", "friends", "following", "profile"} {
		profile := ""
		if mode == "profile" {
			profile = ids[0]
		}
		page, e := s1.List(ctx, creds[1], mode, profile, "", 1)
		check(e, "")
		raw, e = json.Marshal(page)
		check(e, "")
		if strings.Contains(string(raw), only.Post) || strings.Contains(string(raw), "private Bengali") {
			t.Fatal("private feed leak")
		}
		if page.More && page.Next != nil {
			next, e := s2.List(ctx, creds[1], mode, profile, *page.Next, 1)
			check(e, "")
			for _, a := range page.Items {
				for _, b := range next.Items {
					if bytes.Equal(a, b) {
						t.Fatal("cursor overlap")
					}
				}
			}
		}
	}
	t.Log("PASS posts/images/Unicode, two-instance retries/counters/comments/depth/shares/privacy/keysets")
	// Existing inbox and generic FCM: no content in payload, current subject checks.
	inbox, e := ws.Poll(ctx, creds[0], "", "", 50)
	check(e, "")
	raw, e = json.Marshal(inbox)
	check(e, "")
	if !strings.Contains(string(raw), "feed_event") || strings.Contains(string(raw), "Concurrent মন্তব্য") || strings.Contains(string(raw), "public again") {
		t.Fatal("private notification contents")
	}
	push := &notificationPush{}
	dispatcher := deliverypg.Dispatcher{Repo: dr, Push: push, Workers: 1}
	for range 15 {
		worked, e := dispatcher.Step(ctx, []string{"push"})
		check(e, "")
		if !worked {
			break
		}
	}
	if push.calls == 0 || push.kind != "account_event" {
		t.Fatal("generic eligible push")
	}
	// Actual API/Media projection, strict actor injection and current authorization.
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h, e := feedhttp.New(s1, dr, logger)
	check(e, "")
	base, e := config.Load(func(string) (string, bool) { return "", false })
	check(e, "")
	router, e := httpserver.NewRouter(base.HTTP, logger, httpserver.NewLifecycle(nil), h.Mount)
	check(e, "")
	fixtures := []map[string]any{}
	for _, v := range []struct{ path, schema string }{{"/api/v1/feed/posts/" + root.Post, "PostResponse"}, {"/api/v1/feed?mode=public&limit=2", "PageResponse"}, {"/api/v1/feed/posts/" + root.Post + "/comments?limit=2", "CommentsResponse"}} {
		r := httptest.NewRequest("GET", v.path, nil)
		r.Header.Set("Authorization", "Bearer "+creds[1].Access)
		r.Header.Set("X-Installation-ID", inst[1])
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal("actual API", w.Code)
		}
		var body map[string]any
		check(json.Unmarshal(w.Body.Bytes(), &body), "")
		fixtures = append(fixtures, map[string]any{"schema": v.schema, "body": body})
	}
	b, e = json.Marshal(fixtures)
	check(e, "")
	check(os.WriteFile("/private/tmp/biho-feed-actual.json", b, 0600), "")
	r := httptest.NewRequest("GET", "/api/v1/feed/posts/"+share.Post+"/images/"+img, nil)
	r.Header.Set("Authorization", "Bearer "+creds[1].Access)
	r.Header.Set("X-Installation-ID", inst[1])
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-store" || w.Header().Get("Content-Type") != "image/png" {
		t.Fatal("private image proxy", w.Code)
	}
	// Account restrictions, block changes and explicit moderation have precedence.
	exec("UPDATE app.identity_accounts SET status='restricted' WHERE id=$1", ids[0])
	_, e = s2.Get(ctx, creds[1], root.Post)
	check(e, apperror.NotFound)
	exec("UPDATE app.identity_accounts SET status='active' WHERE id=$1", ids[0])
	_, e = sg.Mutate(ctx, creds[0], ids[1], "feed-block", social.Request{Action: "block"})
	check(e, "")
	_, e = s2.Get(ctx, creds[1], share.Post)
	check(e, apperror.NotFound)
	_, e = s2.Image(ctx, creds[1], share.Post, img)
	check(e, apperror.NotFound)
	run(s2, 1, root.Post, "like-once", feed.Command{Action: "react", Emoji: "👍"}, apperror.NotFound)
	_, e = s2.Get(ctx, creds[2], share.Post)
	check(e, apperror.NotFound)
	run(s1, 1, share.Post, "remove-own-share", feed.Command{Action: "delete"}, "")
	check(s1.Moderate(ctx, creds[3], only.Post, "", "mod-denied", "Synthetic moderation"), apperror.Forbidden)
	exec("INSERT INTO app.access_overrides(account_id,action,allowed,expires_at) VALUES($1,'feed.posts.moderate',true,clock_timestamp()+interval '1 hour')", ids[3])
	_, e = s1.Get(ctx, creds[3], only.Post)
	check(e, apperror.NotFound)
	check(s1.Moderate(ctx, creds[3], only.Post, "", "mod-once", "Synthetic moderation"), "")
	check(s2.Moderate(ctx, creds[3], only.Post, "", "mod-once", "Synthetic moderation"), "")
	check(s1.Moderate(ctx, creds[3], root.Post, *child.Comment, "no-comment-permission", "Synthetic moderation"), apperror.Forbidden)
	var audits int
	check(op.QueryRow(ctx, "SELECT count(*) FROM app.access_audit WHERE actor=$1 AND action='feed.posts.moderate'", ids[3]).Scan(&audits), "")
	if audits != 1 {
		t.Fatal("moderation audit retry")
	}
	run(s1, 0, root.Post, "delete-root", feed.Command{Action: "delete"}, "")
	_, e = s2.Get(ctx, creds[2], root.Post)
	check(e, apperror.NotFound)
	inbox, e = ws.Poll(ctx, creds[0], "", "", 50)
	check(e, "")
	raw, e = json.Marshal(inbox)
	check(e, "")
	if strings.Contains(string(raw), "feed_event") {
		t.Fatal("deleted notification replay")
	}
	var self bool
	check(op.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM app.notifications WHERE kind='feed_event' AND account_id=payload->>'actor_id')").Scan(&self), "")
	if self {
		t.Fatal("self notification")
	}
	_, e = p1.Exec(ctx, "UPDATE app.feed_posts SET reaction_count=100 WHERE id=$1", root.Post)
	if e == nil {
		t.Fatal("counter writable outside owner trigger")
	}
	after := messengerFinancialReceipt(t, ctx, op)
	if before != after {
		t.Fatal("financial fingerprint changed")
	}
	t.Logf("PASS notification/Media/privacy/moderation/replay and14 financial tables unchanged SHA256=%s", after)
}
func feedCleanup(t *testing.T, op *pgx.Conn, ids, inst []string, manifest string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	tx, e := op.Begin(ctx)
	if e != nil {
		t.Error("fixture cleanup begin; manifest retained", e)
		return
	}
	defer tx.Rollback(ctx)
	posts := "SELECT id FROM app.feed_posts WHERE author_id=ANY($1::text[])"
	sqls := []string{"DELETE FROM app.delivery_outbox WHERE topic='push' AND payload->>'installation_id'=ANY($2::text[]) OR topic='media_gc' AND payload->>'asset_id' IN(SELECT id FROM app.delivery_assets WHERE owner_id=ANY($1::text[]))", "DELETE FROM app.notifications WHERE account_id=ANY($1::text[])", "DELETE FROM app.push_devices WHERE account_id=ANY($1::text[])", "DELETE FROM app.notification_preferences WHERE account_id=ANY($1::text[])", "DELETE FROM app.ws_connections WHERE account_id=ANY($1::text[])", "DELETE FROM app.access_audit WHERE actor=ANY($1::text[])"}
	for _, table := range []string{"feed_commands", "feed_reports", "feed_hidden", "feed_mentions", "feed_reactions", "feed_edits", "feed_images", "feed_comments"} {
		sqls = append(sqls, "DELETE FROM app."+table+" WHERE post_id IN("+posts+")")
	}
	sqls = append(sqls, "DELETE FROM app.feed_posts WHERE original_id IS NOT NULL AND author_id=ANY($1::text[])", "DELETE FROM app.feed_posts WHERE author_id=ANY($1::text[])", "DELETE FROM app.delivery_commands WHERE actor_id=ANY($1::text[])", "DELETE FROM app.delivery_assets WHERE owner_id=ANY($1::text[])", "DELETE FROM app.social_commands WHERE actor_id=ANY($1::text[])", "DELETE FROM app.social_edges WHERE owner_id=ANY($1::text[]) OR peer_id=ANY($1::text[])", "DELETE FROM app.social_block_history WHERE actor_id=ANY($1::text[]) OR target_id=ANY($1::text[])", "DELETE FROM app.access_overrides WHERE account_id=ANY($1::text[])", "DELETE FROM app.identity_sessions WHERE account_id=ANY($1::text[])", "DELETE FROM app.identity_accounts WHERE id=ANY($1::text[])", "DELETE FROM app.identity_installations WHERE id=ANY($2::text[])", "DELETE FROM app.identity_rate_limits WHERE scope_hash=ANY($3::text[])")
	hashes := []string{}
	for _, id := range ids {
		for _, scope := range []string{"social:", "profiles-access:", "feed-write:"} {
			hashes = append(hashes, identity.Digest(scope+id))
		}
	}
	batch := &pgx.Batch{}
	for _, sql := range sqls {
		batch.Queue("WITH fixture AS(SELECT $1::text[],$2::text[],$3::text[]) "+sql, ids, inst, hashes)
	}
	if e = tx.SendBatch(ctx, batch).Close(); e != nil {
		t.Error("exact cleanup failed; manifest retained", e)
		return
	}
	var residue bool
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM app.identity_accounts WHERE id=ANY($1::text[])) OR EXISTS(SELECT 1 FROM app.feed_posts WHERE author_id=ANY($1::text[])) OR EXISTS(SELECT 1 FROM app.notifications WHERE account_id=ANY($1::text[]))", ids).Scan(&residue); e != nil || residue {
		t.Error("fixture residue", e)
		return
	}
	if e = tx.Commit(ctx); e != nil {
		t.Error(e)
		return
	}
	if e = os.Remove(manifest); e != nil {
		t.Error(e)
	}
}
