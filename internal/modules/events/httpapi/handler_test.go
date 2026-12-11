package httpapi

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/events"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	"github.com/Faysal9991/mega-backend/internal/platform/httpserver"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
)

type fake struct {
	events.API
	calls  int
	cred   access.Credentials
	staff  bool
	reads  int
	revoke bool
}

func (f *fake) Command(_ context.Context, c access.Credentials, id, key string, in events.Command, staff bool) (events.Result, error) {
	f.calls++
	f.cred = c
	f.staff = staff
	if c.Access == "" {
		return events.Result{}, events.Fail(apperror.Unauthenticated)
	}
	return events.Result{Event: id, Revision: 1, State: "draft"}, nil
}
func (f *fake) Poster(context.Context, access.Credentials, string) (string, error) {
	f.reads++
	if f.revoke && f.reads > 1 {
		return "", events.Fail(apperror.NotFound)
	}
	return access.ID(), nil
}
func (f *fake) ReadEventPoster(context.Context, string, bool) ([]byte, error) {
	return []byte("privatePNG"), nil
}
func TestBoundedAPI(t *testing.T) {
	f := &fake{}
	h, e := New(f, f, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if e != nil {
		t.Fatal(e)
	}
	cfg, _ := config.Load(func(string) (string, bool) { return "", false })
	r, e := httpserver.NewRouter(cfg.HTTP, slog.New(slog.NewTextHandler(io.Discard, nil)), httpserver.NewLifecycle(nil), h.Mount)
	if e != nil {
		t.Fatal(e)
	}
	id := access.ID()
	for _, tc := range []struct {
		body, path string
		status     int
		auth       bool
	}{{`{"action":"publish","expected_revision":1}`, "/events/" + id + "/commands", 200, true}, {`{"action":"publish","actor_id":"forged"}`, "/events/" + id + "/commands", 400, true}, {`{"action":null}`, "/events", 400, true}, {strings.Repeat("x", 16385), "/events", 413, true}, {`{"action":"cancel","expected_revision":1,"reason":"test"}`, "/admin/events/" + id + "/commands", 200, true}, {`{"action":"publish","expected_revision":1}`, "/events/" + id + "/commands", 401, false}} {
		req := httptest.NewRequest("POST", "/api/v1"+tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "api-test")
		if tc.auth {
			req.Header.Set("Authorization", "Bearer "+strings.Repeat("a", 43))
			req.Header.Set("X-Installation-ID", access.ID())
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("want%d got%d body%s", tc.status, w.Code, w.Body.String())
		}
	}
	if f.calls != 3 {
		t.Fatal("decoder bypass", f.calls)
	}
	if f.cred.Access != "" {
		t.Fatal("unauthenticated credentials invented")
	}
}
func TestPosterReauthorization(t *testing.T) {
	f := &fake{revoke: true}
	h, e := New(f, f, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if e != nil {
		t.Fatal(e)
	}
	cfg, _ := config.Load(func(string) (string, bool) { return "", false })
	r, e := httpserver.NewRouter(cfg.HTTP, slog.New(slog.NewTextHandler(io.Discard, nil)), httpserver.NewLifecycle(nil), h.Mount)
	if e != nil {
		t.Fatal(e)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/events/"+access.ID()+"/poster", nil))
	if w.Code != 404 || strings.Contains(w.Body.String(), "privatePNG") || f.reads != 2 {
		t.Fatal("media crossed revoked authorization", w.Code)
	}
}
