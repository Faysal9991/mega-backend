package httpapi

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/calling"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	"github.com/Faysal9991/mega-backend/internal/platform/httpserver"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
)

type denied struct {
	calling.API
	called bool
	proof  access.Credentials
}

func (s *denied) Start(_ context.Context, c access.Credentials, _, _, _ string) (calling.Call, error) {
	s.called = true
	s.proof = c
	return calling.Call{}, calling.Fail(apperror.Unauthenticated)
}
func TestStrictCallingBoundary(t *testing.T) {
	for _, v := range []struct {
		body, path string
		key        bool
		want       int
	}{
		{`{"conversation_id":"a","call_type":"audio"}`, "/calls", true, 401},
		{`{"conversation_id":"a","call_type":"audio","actor_id":"forged"}`, "/calls", true, 400},
		{`{"conversation_id":"a","call_type":"audio","call_type":"video"}`, "/calls", true, 400},
		{`null`, "/calls", true, 400}, {`{"conversation_id":null}`, "/calls", true, 400}, {`{}`, "/calls", false, 422},
		{`{}`, "/calls?actor_id=forged", true, 422}, {`{"x":"` + strings.Repeat("x", 2100) + `"}`, "/calls", true, 413},
	} {
		s := &denied{}
		h, e := New(s, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if e != nil {
			t.Fatal(e)
		}
		cfg, _ := config.Load(func(string) (string, bool) { return "", false })
		r, e := httpserver.NewRouter(cfg.HTTP, slog.New(slog.NewTextHandler(io.Discard, nil)), httpserver.NewLifecycle(nil), h.Mount)
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest("POST", "/api/v1"+v.path, strings.NewReader(v.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer synthetic")
		req.Header.Add("Authorization", "Bearer duplicate")
		req.Header.Set("X-Installation-ID", strings.Repeat("a", 32))
		if v.key {
			req.Header.Set("Idempotency-Key", "key")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != v.want || s.called != (v.want == 401) || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status %d want%d called%t body%s", w.Code, v.want, s.called, w.Body.String())
		}
		if s.called && s.proof.Access != "" {
			t.Fatal("duplicate credential accepted")
		}
	}
}
