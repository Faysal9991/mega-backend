package httpapi

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	"github.com/Faysal9991/mega-backend/internal/modules/effects"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/requestmeta"
	"github.com/go-chi/chi/v5"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type effectStub struct {
	Service
	EffectsService
	calls int
}

func (s *effectStub) PutEffect(context.Context, access.Credentials, string, string, effects.Change) (any, error) {
	s.calls++
	return nil, delivery.Fail(apperror.Forbidden)
}
func (s *effectStub) TriggerEffect(context.Context, access.Credentials, string, string, effects.Request) (any, error) {
	s.calls++
	return nil, delivery.Fail(apperror.Forbidden)
}
func TestEffectStrictBoundary(t *testing.T) {
	s := &effectStub{}
	h, e := New(s, &walletStub{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if e != nil {
		t.Fatal(e)
	}
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { next.ServeHTTP(&testTracked{ResponseWriter: w}, r) })
	})
	h.Mount(r)
	for _, tc := range []struct {
		body   string
		status int
	}{{`{"effect_type":"rocket_launch"}`, 403}, {`{"asset_id":null}`, 400}, {`{"actor_id":"forged"}`, 400}, {`{"diamond_price":10}`, 400}, {`{"enabled":true,"enabled":false}`, 400}, {strings.Repeat("x", 16385), 413}} {
		q := httptest.NewRequest("POST", "/admin/effects", strings.NewReader(tc.body))
		q = q.WithContext(requestmeta.WithID(q.Context(), "effect-test"))
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("Idempotency-Key", "effect-test")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, q)
		if w.Code != tc.status {
			t.Fatalf("want%d got%d", tc.status, w.Code)
		}
	}
	if s.calls != 1 {
		t.Fatal("decoder bypass")
	}
}
