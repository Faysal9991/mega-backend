package httpapi

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/social"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	"github.com/Faysal9991/mega-backend/internal/platform/httpserver"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
)

type fixture struct{ social.Store }

func (f fixture) Mutate(_ context.Context, c access.Credentials, _, _ string, _ social.Request) (social.Relationship, error) {
	if c.Access == "" {
		return social.Relationship{}, social.Fail(apperror.Unauthenticated)
	}
	return social.Relationship{}, social.Fail(apperror.Forbidden)
}
func (f fixture) Privacy(_ context.Context, _ access.Credentials, in *social.Privacy) (social.Privacy, error) {
	if in != nil && !in.Valid() {
		return social.Privacy{}, social.Fail(apperror.ValidationFailed)
	}
	return social.Privacy{FriendRequests: "nobody", Presence: "nobody"}, nil
}
func (f fixture) List(_ context.Context, _ access.Credentials, _, _ string, limit int) (social.Page, error) {
	if limit < 1 || limit > 100 {
		return social.Page{}, social.Fail(apperror.ValidationFailed)
	}
	return social.Page{Items: []social.Entry{}}, nil
}
func TestHTTPStrictSocial(t *testing.T) {
	l := slog.New(slog.NewTextHandler(io.Discard, nil))
	h, e := New(fixture{}, l)
	if e != nil {
		t.Fatal(e)
	}
	cfg, e := config.Load(func(string) (string, bool) { return "", false })
	if e != nil {
		t.Fatal(e)
	}
	router, e := httpserver.NewRouter(cfg.HTTP, l, httpserver.NewLifecycle(nil), h.Mount)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []struct {
		method, path, body string
		want               int
	}{
		{"GET", "/privacy", "", 200}, {"PUT", "/privacy", `{"friend_requests":"everyone","presence":"friends"}`, 200}, {"PUT", "/privacy", `{"friend_requests":"everyone","presence":"everyone"}`, 422}, {"PUT", "/privacy", `{"friend_requests":null,"presence":"friends"}`, 400}, {"PUT", "/privacy", `{"FriendRequests":"everyone"}`, 400},
		{"PUT", "/users/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/relationship", `{"action":"send","actor_id":"forged"}`, 400},
		{"PUT", "/users/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/relationship", `{"action":"send"}`, 403},
		{"PUT", "/users/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/relationship", `{"action":"send","action":"accept"}`, 400},
		{"GET", "/friends", "", 200}, {"GET", "/followers?limit=101", "", 422}, {"GET", "/followers?limit=1&limit=2", "", 422}, {"GET", "/followers?cursor=%GG", "", 422}, {"GET", "/followers?account_id=other", "", 422},
	} {
		r := httptest.NewRequest(v.method, "/api/v1/social"+v.path, strings.NewReader(v.body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer test")
		r.Header.Set("X-Installation-ID", "test")
		r.Header.Set("Idempotency-Key", "test-key")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != v.want {
			t.Fatalf("%s %s got %d want %d: %s", v.method, v.path, w.Code, v.want, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("missing private cache policy")
		}
		if v.path == "/friends" && !strings.Contains(w.Body.String(), `"items":[]`) {
			t.Fatal("null collection")
		}
	}
	r := httptest.NewRequest("PUT", "/api/v1/social/users/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/relationship", strings.NewReader(`{"action":"send"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Idempotency-Key", "key")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("missing auth accepted", w.Code)
	}
}
