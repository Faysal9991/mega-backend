package httpapi

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/messenger"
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
	messenger.Store
	attachments int
}

func (f *fake) Command(_ context.Context, c access.Credentials, _, _ string, in messenger.Command) (messenger.Result, error) {
	if !in.Validate(messenger.DefaultLimits()) {
		return messenger.Result{}, messenger.Fail(apperror.ValidationFailed)
	}
	if c.Access == "" {
		return messenger.Result{}, messenger.Fail(apperror.Unauthenticated)
	}
	return messenger.Result{}, messenger.Fail(apperror.Forbidden)
}
func (f *fake) Attachment(context.Context, access.Credentials, string, string) (string, error) {
	f.attachments++
	if f.attachments == 1 {
		return strings.Repeat("b", 32), nil
	}
	return "", messenger.Fail(apperror.Forbidden)
}

type media struct{ calls int }

func (m *media) ReadPrivate(context.Context, string, bool) ([]byte, error) {
	m.calls++
	return []byte("private bytes must never escape"), nil
}
func TestStrictCommandsAndAttachmentRevocation(t *testing.T) {
	f, m := &fake{}, &media{}
	l := slog.New(slog.NewTextHandler(io.Discard, nil))
	h, e := New(f, m, l)
	if e != nil {
		t.Fatal(e)
	}
	cfg, e := config.Load(func(string) (string, bool) { return "", false })
	if e != nil {
		t.Fatal(e)
	}
	r, e := httpserver.NewRouter(cfg.HTTP, l, httpserver.NewLifecycle(nil), h.Mount)
	if e != nil {
		t.Fatal(e)
	}
	path := "/api/v1/messenger/conversations/" + strings.Repeat("a", 32) + "/commands"
	for _, v := range []struct {
		body string
		want int
	}{{`{"action":"send","text":"hello"}`, 403}, {`{"action":"send","text":"বাংলা 😀"}`, 403}, {`{"action":"send","text":""}`, 422}, {`{"action":"send","text":null}`, 400}, {`{"action":"send","text":"x","actor_id":"forged"}`, 400}, {`{"action":"send","text":"x","vip_style":"gold"}`, 400}, {`{"Action":"send","text":"x"}`, 400}, {`{"action":"send","action":"seen"}`, 400}, {`{"action":"send","asset_id":"forged"}`, 422}} {
		q := httptest.NewRequest("POST", path, strings.NewReader(v.body))
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("Authorization", "Bearer stub")
		q.Header.Set("X-Installation-ID", "stub")
		q.Header.Set("Idempotency-Key", "key")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, q)
		if w.Code != v.want {
			t.Fatalf("%s got%d want%d", v.body, w.Code, v.want)
		}
		if strings.Contains(w.Body.String(), "private bytes") {
			t.Fatal("content leak")
		}
	}
	q := httptest.NewRequest("GET", "/api/v1/messenger/conversations/"+strings.Repeat("a", 32)+"/messages/"+strings.Repeat("c", 32)+"/attachment", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, q)
	if w.Code != 403 || m.calls != 1 || strings.Contains(w.Body.String(), "private bytes") {
		t.Fatal("permission change during object read leaked binary")
	}
}
