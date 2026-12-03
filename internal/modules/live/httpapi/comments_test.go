package httpapi

import (
	"context"
	"encoding/json"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/requestmeta"
	"github.com/go-chi/chi/v5"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

type commentFake struct {
	fakeService
	command live.CommentCommand
	err     error
}

func (f *commentFake) CommentCommand(_ context.Context, _ access.Credentials, c live.CommentCommand) (live.CommentEvent, error) {
	f.called++
	f.command = c
	return live.CommentEvent{}, f.err
}
func (f *commentFake) CommentHistory(context.Context, access.Credentials, string, string, string, int) (live.CommentPage, error) {
	f.called++
	return live.CommentPage{Events: []live.CommentEvent{}}, f.err
}
func TestCommentsStrictTransport(t *testing.T) {
	id := strings.Repeat("a", 32)
	session := strings.Repeat("b", 32)
	for _, c := range []struct {
		method, path, body string
		status             int
		kind               string
	}{
		{"POST", "/rooms/" + id + "/comments", `{"session_id":"` + session + `","text":"বাংলা 👨‍👩‍👧‍👦"}`, 202, "comment.created"},
		{"PUT", "/rooms/" + id + "/comment-mutes/" + id, `{"session_id":"` + session + `","muted":false,"reason":"review"}`, 202, "comment.unmuted"},
		{"DELETE", "/rooms/" + id + "/comments/" + id, `{"session_id":"` + session + `","reason":"review"}`, 202, "comment.deleted"},
		{"POST", "/rooms/" + id + "/comments", `{"session_id":"` + session + `","text":"ok","visuals":[]}`, 400, ""},
		{"POST", "/rooms/" + id + "/comments", `{"session_id":"` + session + `","text":null}`, 400, ""},
		{"POST", "/rooms/" + id + "/comments", `{"session_id":"` + session + `","text":"x","text":"y"}`, 400, ""},
		{"POST", "/rooms/" + id + "/comments", `{"session_id":"` + session + `","text":"\n"}`, 422, ""},
		{"PUT", "/rooms/" + id + "/comment-mutes/" + id, `{"session_id":"` + session + `","reason":"review"}`, 422, ""},
		{"GET", "/rooms/" + id + "/comments?session_id=" + session + "&bad=%ZZ", "", 422, ""},
		{"GET", "/rooms/" + id + "/comments?session_id=" + session + "&limit=0", "", 422, ""},
		{"GET", "/rooms/" + id + "/comments?session_id=" + session + "&cursor=01", "", 422, ""},
		{"GET", "/rooms/" + id + "/comments?session_id=" + session + "&cursor=9223372036854775808", "", 422, ""},
	} {
		f := &commentFake{}
		h, e := New(f, func(*http.Request) (live.Event, error) { return live.Event{}, nil }, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if e != nil {
			t.Fatal(e)
		}
		router := chi.NewRouter()
		router.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(&tracked{ResponseWriter: w}, r.WithContext(requestmeta.WithID(r.Context(), "comment-test")))
			})
		})
		h.Mount(router)
		r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", "comment-test")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != c.status || c.kind != "" && f.command.Kind != c.kind || c.kind == "" && f.called != 0 {
			t.Fatalf("contract method=%s status=%d wanted=%d calls=%d", c.method, w.Code, c.status, f.called)
		}
	}
	for _, code := range []apperror.Code{apperror.Unauthenticated, apperror.Forbidden, apperror.RateLimited, apperror.ServiceUnavailable} {
		f := &commentFake{err: live.Fail(code)}
		h, _ := New(f, func(*http.Request) (live.Event, error) { return live.Event{}, nil }, slog.New(slog.NewTextHandler(io.Discard, nil)))
		router := chi.NewRouter()
		router.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(&tracked{ResponseWriter: w}, r.WithContext(requestmeta.WithID(r.Context(), "comment-test")))
			})
		})
		h.Mount(router)
		r := httptest.NewRequest("POST", "/rooms/"+id+"/comments", strings.NewReader(`{"session_id":"`+session+`","text":"hello"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", "errors")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code < 400 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("unsafe auth envelope")
		}
	}
}

func TestCommentEventFixtureMatchesWriter(t *testing.T) {
	raw, e := os.ReadFile("../../../../contracts/openapi/fixtures/room_comments.json")
	if e != nil {
		t.Fatal(e)
	}
	var fixtures []struct {
		Schema string          `json:"schema"`
		Body   json.RawMessage `json:"body"`
	}
	if json.Unmarshal(raw, &fixtures) != nil {
		t.Fatal("fixtures")
	}
	var event live.CommentEvent
	for _, f := range fixtures {
		if f.Schema == "CommentEvent" {
			if json.Unmarshal(f.Body, &event) != nil {
				t.Fatal("event fixture")
			}
		}
	}
	if event.ID == "" {
		t.Fatal("missing event")
	}
	f := &commentWireFake{event: event}
	h, _ := New(f, func(*http.Request) (live.Event, error) { return live.Event{}, nil }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(&tracked{ResponseWriter: w}, r.WithContext(requestmeta.WithID(r.Context(), "comment-fixture")))
		})
	})
	h.Mount(router)
	r := httptest.NewRequest("POST", "/rooms/"+event.RoomID+"/comments", strings.NewReader(`{"session_id":"`+event.SessionID+`","text":"বাংলা 🙂"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Idempotency-Key", "event-fixture")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(w.Body.Bytes(), &envelope) != nil || w.Code != 202 {
		t.Fatal("event response")
	}
	expected, _ := json.Marshal(event)
	if string(expected) != string(envelope.Data) {
		t.Fatal("writer changed event fixture/int64 sequence")
	}
}

type commentWireFake struct {
	commentFake
	event live.CommentEvent
}

func (f *commentWireFake) CommentCommand(context.Context, access.Credentials, live.CommentCommand) (live.CommentEvent, error) {
	return f.event, nil
}
