//go:build integration

package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	packagehttp "github.com/Faysal9991/mega-backend/internal/modules/packages/httpapi"
	"github.com/Faysal9991/mega-backend/internal/platform/httpserver"
	"github.com/go-chi/chi/v5"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	deliverypg "github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/packages"
	"github.com/Faysal9991/mega-backend/internal/modules/packages/postgres/packagessql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type visualObject struct {
	data []byte
	mime string
}
type visualStore struct {
	mu      sync.Mutex
	objects map[string]visualObject
}

func (s *visualStore) Presign(_ context.Context, k, m string, _ int64, _ string, _ time.Duration) (string, http.Header, error) {
	return "https://upload.example.invalid/" + k, http.Header{"Content-Type": {m}}, nil
}
func (s *visualStore) Head(_ context.Context, k string) (delivery.Object, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.objects[k]
	if !ok {
		return delivery.Object{}, errors.New("missing fixture")
	}
	return delivery.Object{Size: int64(len(v.data)), ContentType: v.mime, ETag: delivery.Hash(string(v.data))}, nil
}
func (s *visualStore) Read(_ context.Context, k, etag string, max int64) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.objects[k]
	if int64(len(v.data)) > max || delivery.Hash(string(v.data)) != etag {
		return nil, errors.New("bounded fixture")
	}
	return bytes.Clone(v.data), nil
}
func (s *visualStore) Put(_ context.Context, k string, b []byte, m string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[k] = visualObject{bytes.Clone(b), m}
	return nil
}
func (s *visualStore) Delete(_ context.Context, k string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, k)
	return nil
}

func testVisualsAndGrants(t *testing.T, ctx context.Context, operator *pgx.Conn, pool *pgxpool.Pool, cfg config.DatabaseConfig, r *Repository, root, user, staff access.Credentials, low, high packages.Definition, account string) {
	t.Helper()
	otherPool, e := platform.Open(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer otherPool.Close()
	other, e := New(otherPool, nil)
	if e != nil {
		t.Fatal(e)
	}
	store := &visualStore{objects: map[string]visualObject{}}
	media, e := deliverypg.New(pool, nil, store, config.DeliveryConfig{MediaEnabled: true, Prefix: "visual-fixture/" + access.ID(), PublicURL: "https://media.example.invalid", Timeout: 5 * time.Second, DatabaseTimeout: 30 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	assets, keys := []string{}, []string{}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 60*time.Second)
		defer done()
		tx, e := operator.Begin(clean)
		if e != nil {
			t.Error("visual cleanup begin")
			return
		}
		defer tx.Rollback(context.Background())
		for _, sql := range []string{"DELETE FROM app.package_visual_heads WHERE package_id=ANY($1::text[])", "DELETE FROM app.package_visual_versions WHERE package_id=ANY($1::text[])"} {
			if _, e = tx.Exec(clean, sql, []string{low.ID, high.ID}); e != nil {
				t.Error("visual history cleanup", e)
				return
			}
		}
		if _, e = tx.Exec(clean, "DELETE FROM app.delivery_outbox WHERE aggregate_id=ANY($1::text[])", assets); e != nil {
			t.Error(e)
			return
		}
		if _, e = tx.Exec(clean, "DELETE FROM app.delivery_commands WHERE actor_id=$1 AND key=ANY($2::text[])", root.Installation, keys); e != nil {
			t.Error(e)
			return
		}
		if _, e = tx.Exec(clean, "DELETE FROM app.delivery_assets WHERE id=ANY($1::text[])", assets); e != nil {
			t.Error(e)
			return
		}
		if e = tx.Commit(clean); e != nil {
			t.Error(e)
		}
	}()
	deny := func(e error) {
		t.Helper()
		if apperror.Public(e).Code() != apperror.Forbidden {
			t.Fatal("expected authorization denial", failureClass(e))
		}
	}
	command := func(kind, id string, c access.Credentials, v *packages.VisualConfig, g *packages.GrantOptions, target string) (any, error) {
		return r.Execute(ctx, c, packages.Command{Kind: kind, ID: id, Target: target, Visuals: v, Grant: g, Key: access.ID(), Reason: "Synthetic package visual/grant evidence"})
	}
	var before string
	financial := func() string {
		t.Helper()
		var v string
		if e := operator.QueryRow(ctx, "SELECT jsonb_build_object('balances',(SELECT jsonb_agg(jsonb_build_array(id,balance) ORDER BY id) FROM app.wallet_accounts),'entries',(SELECT count(*) FROM app.wallet_entries),'purchases',(SELECT count(*) FROM app.package_purchases),'profit',(SELECT count(*) FROM app.package_profit))::text").Scan(&v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	before = financial()
	upload := func(purpose, packageID string, animated bool) delivery.Asset {
		t.Helper()
		var b bytes.Buffer
		mime := "image/png"
		if animated {
			mime = "image/gif"
			f := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.Transparent, color.White})
			f.SetColorIndex(0, 0, 1)
			if e := gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{f, f}, Delay: []int{5, 5}}); e != nil {
				t.Fatal(e)
			}
		} else {
			f := image.NewNRGBA(image.Rect(0, 0, 8, 8))
			f.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
			if e := png.Encode(&b, f); e != nil {
				t.Fatal(e)
			}
		}
		sum := sha256.Sum256(b.Bytes())
		in := delivery.Upload{Purpose: purpose, Target: packageID, ContentType: mime, Size: int64(b.Len()), SHA256: base64.StdEncoding.EncodeToString(sum[:])}
		if _, e := media.Upload(ctx, user, access.ID(), in); apperror.Public(e).Code() != apperror.Forbidden {
			t.Fatal("unauthorized upload", e)
		}
		key := access.ID()
		keys = append(keys, key)
		intent, e := media.Upload(ctx, root, key, in)
		if e != nil {
			t.Fatal("upload intent", failureClass(e))
		}
		assets = append(assets, intent.Asset.ID)
		if _, e := command("visuals", packageID, root, &packages.VisualConfig{Assets: map[string]string{"logo": intent.Asset.ID}}, nil, ""); e == nil {
			t.Fatal("pending asset attached")
		}
		path := strings.TrimPrefix(intent.URL, "https://upload.example.invalid/")
		if e = store.Put(ctx, path, b.Bytes(), mime); e != nil {
			t.Fatal(e)
		}
		approved, e := media.Complete(ctx, root, intent.Asset.ID)
		if e != nil || approved.State != "ready" {
			t.Fatal("approval", failureClass(e))
		}
		if approved.Format != map[bool]string{false: "png", true: "gif"}[animated] || approved.Version != approved.ID || animated && approved.Frames != 2 {
			t.Fatal("approved animation metadata")
		}
		return approved
	}
	frame := upload("profile_frame", low.ID, false)
	logo := upload("package_logo", high.ID, true)
	for _, change := range []string{"UPDATE app.delivery_assets SET state='failed' WHERE id=$1", "UPDATE app.delivery_assets SET state='ready',owner_id=$2 WHERE id=$1"} {
		if _, e = operator.Exec(ctx, change+" AND $2::text<>''", frame.ID, account); e != nil {
			t.Fatal(e)
		}
		if _, e = command("visuals", low.ID, root, &packages.VisualConfig{Assets: map[string]string{"profile_frame": frame.ID}}, nil, ""); apperror.Public(e).Code() != apperror.Conflict {
			t.Fatal("failed/foreign asset attached", e)
		}
	}
	if _, e = operator.Exec(ctx, "UPDATE app.delivery_assets SET owner_id=$2 WHERE id=$1", frame.ID, root.Installation); e != nil {
		t.Fatal(e)
	}
	highPrevious := ""
	for _, kind := range []string{"vehicle", "overlay", "corrupt"} {
		data, e := os.ReadFile("../../../../tests/compat/flutter_svga/assets/" + map[string]string{"vehicle": "vehicle", "overlay": "overlay", "corrupt": "vehicle"}[kind] + ".svga")
		if e != nil {
			t.Fatal(e)
		}
		purpose, category := "vehicle_effect", "vehicle"
		if kind == "overlay" {
			purpose, category = "profile_frame", "profile_frame"
		}
		if kind == "corrupt" {
			data = []byte("invalid SVGA")
		}
		sum := sha256.Sum256(data)
		key := access.ID()
		keys = append(keys, key)
		intent, e := media.Upload(ctx, root, key, delivery.Upload{Purpose: purpose, Target: high.ID, ContentType: "application/x-svga", Size: int64(len(data)), SHA256: base64.StdEncoding.EncodeToString(sum[:])})
		if e != nil {
			t.Fatal("SVGA intent", failureClass(e))
		}
		assets = append(assets, intent.Asset.ID)
		objectKey := strings.TrimPrefix(intent.URL, "https://upload.example.invalid/")
		if e = store.Put(ctx, objectKey, data, "application/x-svga"); e != nil {
			t.Fatal(e)
		}
		approved, e := media.Complete(ctx, root, intent.Asset.ID)
		if kind == "corrupt" {
			if apperror.Public(e).Code() != apperror.ValidationFailed {
				t.Fatal("corrupt SVGA approval", e)
			}
			if _, e = command("visuals", high.ID, root, &packages.VisualConfig{Previous: highPrevious, Assets: map[string]string{category: intent.Asset.ID}}, nil, ""); apperror.Public(e).Code() != apperror.Conflict {
				t.Fatal("failed SVGA attached", e)
			}
			continue
		}
		if e != nil || approved.Format != "svga" || approved.ProcessingProfile != "svga-2x-bitmap-v1" || approved.FPS != 10 || approved.Frames != 3 || approved.DecodedPixels <= 0 || approved.OverlayEligible != (kind == "overlay") {
			t.Fatal("SVGA metadata", failureClass(e))
		}
		v, e := command("visuals", high.ID, root, &packages.VisualConfig{Previous: highPrevious, Assets: map[string]string{category: approved.ID}}, nil, "")
		if e != nil {
			t.Fatal("SVGA attachment", failureClass(e))
		}
		highPrevious = v.(packages.VisualVersion).ID
	}
	lowVisual := packages.VisualConfig{Priority: 1, BubbleColor: "#aAbBcC", Assets: map[string]string{"profile_frame": frame.ID}}
	if _, e = command("visuals", low.ID, user, &lowVisual, nil, ""); e == nil {
		t.Fatal("unauthorized assignment")
	}
	if _, e = command("visuals", high.ID, root, &packages.VisualConfig{Assets: map[string]string{"profile_frame": frame.ID}}, nil, ""); e == nil {
		t.Fatal("cross-package asset attached")
	}
	if _, e = command("visuals", low.ID, root, &packages.VisualConfig{Assets: map[string]string{"logo": frame.ID}}, nil, ""); e == nil {
		t.Fatal("wrong-purpose asset attached")
	}
	lowResult, e := command("visuals", low.ID, root, &lowVisual, nil, "")
	if e != nil {
		t.Fatal(e)
	}
	lowVersion := lowResult.(packages.VisualVersion)
	highResult, e := command("visuals", high.ID, root, &packages.VisualConfig{Previous: highPrevious, Priority: 10, Assets: map[string]string{"logo": logo.ID}}, nil, "")
	if e != nil {
		t.Fatal(e)
	}
	highVersion := highResult.(packages.VisualVersion)
	if _, e = command("visuals", low.ID, root, &lowVisual, nil, ""); apperror.Public(e).Code() != apperror.Conflict {
		t.Fatal("stale visual CAS", e)
	}
	_, e = command("grant", low.ID, staff, nil, nil, account)
	deny(e)
	grantKey := access.ID()
	grantCommand := packages.Command{Kind: "grant", ID: low.ID, Target: account, Key: grantKey, Reason: "Synthetic duplicate free grant"}
	initial, e := r.Execute(ctx, root, grantCommand)
	if e != nil {
		t.Fatal(e)
	}
	grant := initial.(packages.Entitlement)
	retry, e := other.Execute(ctx, root, grantCommand)
	if e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(retry)
	if e != nil {
		t.Fatal(e)
	}
	var repeated packages.Entitlement
	if e = json.Unmarshal(b, &repeated); e != nil || repeated.ID != grant.ID {
		t.Fatal("grant replay", e)
	}
	var duplicateWG sync.WaitGroup
	duplicateErrors := make(chan error, 2)
	for range 2 {
		duplicateWG.Go(func() { _, e := other.Execute(ctx, root, grantCommand); duplicateErrors <- e })
	}
	duplicateWG.Wait()
	close(duplicateErrors)
	for e := range duplicateErrors {
		if e != nil {
			t.Fatal("concurrent retry", e)
		}
	}
	days := int32(1)
	grantCommand.Grant = &packages.GrantOptions{DurationDays: &days}
	if _, e = other.Execute(ctx, root, grantCommand); apperror.Public(e).Code() != apperror.Conflict {
		t.Fatal("grant payload rebinding", e)
	}
	highGrantResult, e := command("grant", high.ID, root, nil, nil, account)
	if e != nil {
		t.Fatal(e)
	}
	highGrant := highGrantResult.(packages.Entitlement)
	benefits := func() []map[string]any {
		t.Helper()
		p, e := other.Read(ctx, user, packages.Query{Kind: "effective.visuals", Limit: 50})
		if e != nil {
			t.Fatal(e)
		}
		b, e := json.Marshal(p.Items)
		if e != nil {
			t.Fatal(e)
		}
		var values []map[string]any
		if e = json.Unmarshal(b, &values); e != nil {
			t.Fatal(e)
		}
		return values
	}
	if e := other.guard.Authorized(ctx, user, "", false, "", func(ctx context.Context, _ pgx.Tx, u access.Unit) error {
		p, e := u.Profile(ctx, account)
		if e != nil {
			return e
		}
		if len(p.PackageVisuals) != 3 {
			return errors.New("profile visual projection missing")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	ph, e := packagehttp.New(other, other.guard, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if e != nil {
		t.Fatal(e)
	}
	base, e := config.Load(func(k string) (string, bool) {
		if k == "APP_ENV" {
			return "test", true
		}
		if k == "HTTP_REQUEST_TIMEOUT" {
			return "30s", true
		}
		return "", false
	})
	if e != nil {
		t.Fatal(e)
	}
	router, e := httpserver.NewRouter(base.HTTP, slog.New(slog.NewTextHandler(io.Discard, nil)), httpserver.NewLifecycle(nil), func(r chi.Router) { ph.Mount(r) })
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(router)
	defer server.Close()
	request, e := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v1/identity/me/package-visuals", nil)
	if e != nil {
		t.Fatal(e)
	}
	request.Header.Set("Authorization", "Bearer "+user.Access)
	request.Header.Set("X-Installation-ID", user.Installation)
	client := &http.Client{Timeout: 35 * time.Second}
	defer client.CloseIdleConnections()
	response, e := client.Do(request)
	if e != nil {
		t.Fatal("mobile visual transport unavailable")
	}
	defer response.Body.Close()
	var envelope struct {
		Success   bool              `json:"success"`
		Code      string            `json:"code"`
		Data      []json.RawMessage `json:"data"`
		RequestID string            `json:"request_id"`
	}
	if e = json.NewDecoder(io.LimitReader(response.Body, 16384)).Decode(&envelope); e != nil || response.StatusCode != 200 || !envelope.Success || len(envelope.Data) != 3 || envelope.RequestID == "" || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("mobile approved projection envelope", e)
	}
	values := benefits()
	if len(values) != 3 {
		t.Fatal("missing per-category fallback", len(values))
	}
	for _, v := range values {
		expected := low.ID
		if v["category"] == "logo" {
			expected = high.ID
		}
		if v["package_id"] != expected {
			t.Fatal("wrong category winner")
		}
	}
	visualAnswers := make(chan packages.VisualVersion, 2)
	visualErrors := make(chan error, 2)
	var visualWG sync.WaitGroup
	for i, repository := range []*Repository{r, other} {
		visualWG.Go(func() {
			v, e := repository.Execute(ctx, root, packages.Command{Kind: "visuals", ID: high.ID, Visuals: &packages.VisualConfig{Previous: highVersion.ID, Priority: 10, BubbleColor: []string{"#123456", "#456789"}[i], Assets: map[string]string{"logo": logo.ID}}, Key: access.ID(), Reason: "Synthetic concurrent visual CAS"})
			if e == nil {
				visualAnswers <- v.(packages.VisualVersion)
			}
			visualErrors <- e
		})
	}
	visualWG.Wait()
	close(visualAnswers)
	close(visualErrors)
	wins, conflicts := 0, 0
	for v := range visualAnswers {
		highVersion = v
		wins++
	}
	for e := range visualErrors {
		if e != nil {
			if apperror.Public(e).Code() != apperror.Conflict {
				t.Fatal(e)
			}
			conflicts++
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatal("concurrent visual update lost CAS", wins, conflicts)
	}
	// Exactly the same priority: immutable package ID ascending breaks ties.
	update := packages.VisualConfig{Previous: highVersion.ID, Priority: 1, BubbleColor: "#112233", Assets: map[string]string{"logo": logo.ID}}
	if _, e = command("visuals", high.ID, root, &update, nil, ""); e != nil {
		t.Fatal(e)
	}
	for _, v := range benefits() {
		if v["category"] == "bubble_color" {
			expected := low.ID
			if high.ID < low.ID {
				expected = high.ID
			}
			if v["package_id"] != expected {
				t.Fatal("nondeterministic tie")
			}
		}
	}
	if _, e = other.Execute(ctx, root, packages.Command{Kind: "visuals", ID: low.ID, Visuals: &packages.VisualConfig{Previous: lowVersion.ID, Priority: 2, Assets: map[string]string{}}, Key: access.ID(), Reason: "Synthetic remove visuals"}); e != nil {
		t.Fatal(e)
	}
	for _, v := range benefits() {
		if v["category"] == "profile_frame" {
			t.Fatal("removed current visual persisted")
		}
	}
	// A new free term must not move the existing paid/direct renewal boundary.
	now := time.Now().UTC().Truncate(time.Microsecond)
	start, e := packagessql.New(pool).RenewalStart(ctx, packagessql.RenewalStartParams{AccountID: account, PackageID: low.ID, Now: stamp(now)})
	if e != nil || !start.Time.Equal(now) {
		t.Fatal("free grant changed paid queue", e)
	}
	if _, e = command("revoke", grant.ID, user, nil, nil, ""); e == nil {
		t.Fatal("unauthorized revocation")
	}
	extension := &packages.GrantOptions{DurationDays: &days, Previous: grant.OperationID}
	first, e := command("extend", grant.ID, root, nil, extension, "")
	if e != nil {
		t.Fatal(e)
	}
	extended := first.(packages.GrantOperation)
	if !extended.StartsAt.Equal(grant.ExpiresAt) || !extended.ExpiresAt.Equal(grant.ExpiresAt.Add(24*time.Hour)) {
		t.Fatal("extension rewrote base period")
	}
	if _, e = other.Execute(ctx, root, packages.Command{Kind: "extend", ID: grant.ID, Grant: extension, Key: access.ID(), Reason: "Synthetic stale extension"}); apperror.Public(e).Code() != apperror.Conflict {
		t.Fatal("extension CAS", e)
	}
	if _, e = command("revoke", grant.ID, root, nil, nil, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = command("extend", grant.ID, root, nil, &packages.GrantOptions{DurationDays: &days, Previous: extended.ID}, ""); apperror.Public(e).Code() != apperror.Conflict {
		t.Fatal("revoked extension", e)
	}
	page, e := other.Read(ctx, root, packages.Query{Kind: "grant.history", ID: grant.ID, Limit: 50})
	if e != nil || len(page.Items.([]packages.GrantOperation)) != 3 {
		t.Fatal("grant history", e)
	}
	firstHistory, e := other.Read(ctx, root, packages.Query{Kind: "grant.history", ID: grant.ID, Limit: 1})
	if e != nil || !firstHistory.More || firstHistory.Items.([]packages.GrantOperation)[0].Revision != 1 {
		t.Fatal("grant history first page", e)
	}
	secondHistory, e := other.Read(ctx, root, packages.Query{Kind: "grant.history", ID: grant.ID, Cursor: firstHistory.Next, Limit: 1})
	if e != nil || secondHistory.Items.([]packages.GrantOperation)[0].Revision != 2 {
		t.Fatal("grant history revision cursor", e)
	}
	ownGrants, e := other.Read(ctx, user, packages.Query{Kind: "grants", Limit: 1})
	if e != nil || len(ownGrants.Items.([]any)) != 1 || !ownGrants.More {
		t.Fatal("own grant history", e)
	}
	var revoked int
	if e = operator.QueryRow(ctx, "SELECT count(*) FROM app.package_revocations r JOIN app.package_grant_operations o ON o.entitlement_id=r.entitlement_id WHERE o.grant_id=$1", grant.ID).Scan(&revoked); e != nil || revoked != 2 {
		t.Fatal("root revocation missed segment", e)
	}
	if _, e = command("revoke", highGrant.ID, root, nil, nil, ""); e != nil {
		t.Fatal(e)
	}
	if len(benefits()) != 0 {
		t.Fatal("revoked visuals active")
	}
	future := time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)
	scheduledResult, e := command("grant", high.ID, root, nil, &packages.GrantOptions{StartsAt: future, DurationDays: &days}, account)
	if e != nil {
		t.Fatal(e)
	}
	scheduled := scheduledResult.(packages.Entitlement)
	if !scheduled.StartsAt.Equal(future) || len(benefits()) != 0 {
		t.Fatal("scheduled grant active early")
	}
	if _, e = command("revoke", scheduled.ID, root, nil, nil, ""); e != nil {
		t.Fatal(e)
	}

	// Concurrent administrators create separate grants; revoking one must retain
	// the other. Permission fixture is scoped to this parent's exact synthetic role.
	var staffRole string
	if e = operator.QueryRow(ctx, "SELECT r.id FROM app.access_roles r JOIN app.access_assignments a ON a.role_id=r.id WHERE a.account_id=$1 AND r.name='Synthetic moderator '||r.id", staff.Installation).Scan(&staffRole); e != nil {
		t.Fatal(e)
	}
	if _, e = operator.Exec(ctx, "INSERT INTO app.access_role_permissions(role_id,permission) VALUES($1,'packages.grant'),($1,'packages.revoke')", staffRole); e != nil {
		t.Fatal(e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 15*time.Second)
		defer done()
		if _, e := operator.Exec(clean, "DELETE FROM app.access_role_permissions WHERE role_id=$1 AND permission IN('packages.grant','packages.revoke')", staffRole); e != nil {
			t.Error(e)
		}
	}()
	type answer struct {
		value any
		err   error
	}
	answers := make(chan answer, 2)
	var wg sync.WaitGroup
	for _, c := range []access.Credentials{root, staff} {
		wg.Go(func() {
			v, e := other.Execute(ctx, c, packages.Command{Kind: "grant", ID: high.ID, Target: account, Key: "same-key-distinct-admins", Reason: "Synthetic concurrent administrator grant"})
			answers <- answer{v, e}
		})
	}
	wg.Wait()
	close(answers)
	overlaps := []packages.Entitlement{}
	for a := range answers {
		if a.err != nil {
			t.Fatal(a.err)
		}
		overlaps = append(overlaps, a.value.(packages.Entitlement))
	}
	if len(overlaps) != 2 || overlaps[0].ID == overlaps[1].ID {
		t.Fatal("concurrent actor-scoped grants merged")
	}
	if _, e = command("revoke", overlaps[0].ID, root, nil, nil, ""); e != nil {
		t.Fatal(e)
	}
	if len(benefits()) == 0 {
		t.Fatal("revoking one grant removed unrelated grant benefits")
	}
	if _, e = other.Execute(ctx, staff, packages.Command{Kind: "revoke", ID: overlaps[1].ID, GrantOnly: true, Key: access.ID(), Reason: "Synthetic independent grant revocation"}); e != nil {
		t.Fatal(e)
	}
	if len(benefits()) != 0 {
		t.Fatal("revoked overlapping visuals persisted")
	}
	// Expiration is read-time authority, without a maintenance job.
	expiredResult, e := command("grant", high.ID, root, nil, nil, account)
	if e != nil {
		t.Fatal(e)
	}
	expired := expiredResult.(packages.Entitlement)
	if _, e = operator.Exec(ctx, "UPDATE app.package_entitlements SET expires_at=clock_timestamp() WHERE id=$1", expired.ID); e != nil {
		t.Fatal(e)
	}
	if len(benefits()) != 0 {
		t.Fatal("expired visual still active")
	}
	if _, e = command("revoke", expired.ID, root, nil, nil, ""); e != nil {
		t.Fatal(e)
	}
	if financial() != before {
		t.Fatal("free grants affected Wallet/profit/purchases")
	}
	var auditCount int
	if e = operator.QueryRow(ctx, "SELECT count(*) FROM app.access_audit WHERE actor=$1 AND target=$2 AND action IN('packages.grant','packages.extend','packages.revoke')", root.Installation, grant.ID).Scan(&auditCount); e != nil || auditCount != 3 {
		t.Fatal("immutable grant audit", e)
	}
	t.Log("Controlled Media PNG/GIF/SVGA pipeline, READY/purpose/CAS, per-category resolution, schedules/replay/extensions/root revocation and zero financial effects exercised; real Garage not tested in this suite")
}
