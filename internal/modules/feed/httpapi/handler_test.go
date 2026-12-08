package httpapi

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/feed"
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
	feed.API
	imageCalls, commands int
	last                 feed.Command
}

func (f *fake) Command(_ context.Context, _ access.Credentials, id, key string, c feed.Command) (feed.Result, error) {
	f.commands++
	f.last = c
	return feed.Result{}, feed.Fail(apperror.Forbidden)
}
func (f *fake) Image(context.Context, access.Credentials, string, string) (string, error) {
	f.imageCalls++
	if f.imageCalls > 1 {
		return "", feed.Fail(apperror.Forbidden)
	}
	return strings.Repeat("a", 32), nil
}

type media struct{ reads int }

func (m *media) ReadFeedImage(context.Context, string, bool) ([]byte, error) {
	m.reads++
	return []byte("private image bytes must not escape"), nil
}
func TestStrictBoundaryAndRevocationDuringImageRead(t *testing.T) {
	for _, v := range []struct {
		body   string
		status int
	}{{`{"text":"বাংলা 😀"}`, 403}, {`{"text":"x","actor_id":"forged"}`, 400}, {`{"text":"x","text":"y"}`, 400}, {`{"text":null}`, 400}, {`{"text":"x","public_url":"https://forged.invalid"}`, 400}} {
		f, m := &fake{}, &media{}
		l := slog.New(slog.NewTextHandler(io.Discard, nil))
		h, _ := New(f, m, l)
		cfg, _ := config.Load(func(string) (string, bool) { return "", false })
		r, _ := httpserver.NewRouter(cfg.HTTP, l, httpserver.NewLifecycle(nil), h.Mount)
		q := httptest.NewRequest("POST", "/api/v1/feed/posts", strings.NewReader(v.body))
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("Idempotency-Key", "test")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, q)
		if w.Code != v.status {
			t.Fatalf("status%d want%d", w.Code, v.status)
		}
		if f.commands > 0 && f.last.Visibility != "only_me" {
			t.Fatal("nonprivate default")
		}
		q = httptest.NewRequest("GET", "/api/v1/feed/posts/"+strings.Repeat("b", 32)+"/images/"+strings.Repeat("a", 32), nil)
		w = httptest.NewRecorder()
		r.ServeHTTP(w, q)
		if w.Code != 403 || m.reads != 1 || strings.Contains(w.Body.String(), "private image bytes") {
			t.Fatal("image authorization changed during IO")
		}
	}
}
