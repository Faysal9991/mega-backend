// Package httpapi exposes only authenticated participant Messenger operations.
package httpapi

import (
	"context"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/messenger"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/response"
	"github.com/Faysal9991/mega-backend/internal/platform/validation"
	"github.com/go-chi/chi/v5"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type Media interface {
	ReadPrivate(context.Context, string, bool) ([]byte, error)
}
type Handler struct {
	s     messenger.Store
	media Media
	w     *response.Writer
	d     *validation.Decoder
}

func New(s messenger.Store, m Media, l *slog.Logger) (*Handler, error) {
	if s == nil {
		return nil, errors.New("messenger: store required")
	}
	w, e := response.New(l)
	if e != nil {
		return nil, e
	}
	d, e := validation.NewNonNullSnakeCaseDecoder(20 << 10)
	if e != nil {
		return nil, e
	}
	return &Handler{s, m, w, d}, nil
}
func cred(r *http.Request) access.Credentials {
	a, i := r.Header.Values("Authorization"), r.Header.Values("X-Installation-ID")
	if len(a) != 1 || len(i) != 1 || !strings.HasPrefix(a[0], "Bearer ") {
		return access.Credentials{}
	}
	return access.Credentials{Access: strings.TrimPrefix(a[0], "Bearer "), Installation: i[0]}
}
func (h *Handler) write(w http.ResponseWriter, r *http.Request, v any, e error, o response.Options) {
	w.Header().Set("Cache-Control", "no-store")
	var err error
	if e != nil {
		if apperror.Public(e).Code() == apperror.RateLimited {
			w.Header().Set("Retry-After", "60")
		}
		err = h.w.Error(w, r, e)
	} else {
		err = h.w.Success(w, r, 200, "MESSENGER_REQUEST_COMPLETED", v, o)
	}
	if err != nil {
		panic(http.ErrAbortHandler)
	}
}
func (h *Handler) Mount(r chi.Router) {
	r.Post("/messenger/conversations", h.open)
	r.Get("/messenger/conversations", func(w http.ResponseWriter, r *http.Request) { h.list(w, r, "conversations") })
	for _, kind := range []string{"messages", "events"} {
		r.Get("/messenger/conversations/{id}/"+kind, func(w http.ResponseWriter, r *http.Request) { h.list(w, r, chi.URLParam(r, "id")+"/"+kind) })
	}
	r.Post("/messenger/conversations/{id}/commands", h.command)
	r.Put("/messenger/conversations/{id}/typing", h.typing)
	r.Get("/messenger/conversations/{id}/presence", func(w http.ResponseWriter, r *http.Request) {
		v, e := h.s.Presence(r.Context(), cred(r), chi.URLParam(r, "id"))
		h.write(w, r, v, e, response.Options{})
	})
	r.Get("/messenger/conversations/{id}/messages/{message_id}/attachment", h.attachment)
}
func (h *Handler) open(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Peer string `json:"peer_id"`
	}
	e := h.d.Decode(r, &in)
	var out messenger.Result
	if e == nil {
		out, e = h.s.Open(r.Context(), cred(r), in.Peer)
	}
	h.write(w, r, out, e, response.Options{})
}

// Pointer presence rejects irrelevant fields even when their value is empty/zero.
type commandBody struct {
	Action   *string `json:"action"`
	Text     *string `json:"text"`
	Asset    *string `json:"asset_id"`
	Reply    *string `json:"reply_id"`
	Message  *string `json:"message_id"`
	Revision *int64  `json:"revision"`
	Through  *int64  `json:"through_seq"`
	Emoji    *string `json:"emoji"`
	Reason   *string `json:"reason"`
}

func (b commandBody) command() (messenger.Command, error) {
	c := messenger.Command{}
	if b.Action == nil {
		return c, messenger.Fail(apperror.ValidationFailed)
	}
	c.Action = *b.Action
	allowed := map[string]bool{}
	switch c.Action {
	case "send":
		allowed = map[string]bool{"text": true, "asset": true, "reply": true}
	case "edit":
		allowed = map[string]bool{"message": true, "revision": true, "text": true}
	case "delete_everyone":
		allowed = map[string]bool{"message": true, "revision": true}
	case "delete_self":
		allowed = map[string]bool{"message": true}
	case "react":
		allowed = map[string]bool{"message": true, "emoji": true}
	case "seen", "delivered":
		allowed = map[string]bool{"through": true}
	case "report":
		allowed = map[string]bool{"message": true, "reason": true}
	default:
		return c, messenger.Fail(apperror.ValidationFailed)
	}
	present := map[string]bool{"text": b.Text != nil, "asset": b.Asset != nil, "reply": b.Reply != nil, "message": b.Message != nil, "revision": b.Revision != nil, "through": b.Through != nil, "emoji": b.Emoji != nil, "reason": b.Reason != nil}
	for key, yes := range present {
		if yes && !allowed[key] {
			return c, messenger.Fail(apperror.ValidationFailed)
		}
	}
	if b.Text != nil {
		c.Text = *b.Text
	}
	if b.Asset != nil {
		c.AssetID = *b.Asset
	}
	if b.Reply != nil {
		c.ReplyID = *b.Reply
	}
	if b.Message != nil {
		c.MessageID = *b.Message
	}
	if b.Revision != nil {
		c.Revision = *b.Revision
	}
	if b.Through != nil {
		c.ThroughSeq = *b.Through
	}
	if b.Emoji != nil {
		c.Emoji = *b.Emoji
	}
	if b.Reason != nil {
		c.Reason = *b.Reason
	}
	return c, nil
}
func (h *Handler) command(w http.ResponseWriter, r *http.Request) {
	var body commandBody
	e := h.d.Decode(r, &body)
	var in messenger.Command
	if e == nil {
		in, e = body.command()
	}
	if len(r.Header.Values("Idempotency-Key")) != 1 {
		e = messenger.Fail(apperror.ValidationFailed)
	}
	var out messenger.Result
	if e == nil {
		out, e = h.s.Command(r.Context(), cred(r), chi.URLParam(r, "id"), r.Header.Get("Idempotency-Key"), in)
	}
	h.write(w, r, out, e, response.Options{})
}
func (h *Handler) typing(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Active *bool `json:"active"`
	}
	e := h.d.Decode(r, &in)
	if e == nil && in.Active == nil {
		e = messenger.Fail(apperror.ValidationFailed)
	}
	if e == nil {
		e = h.s.Typing(r.Context(), cred(r), chi.URLParam(r, "id"), *in.Active)
	}
	h.write(w, r, map[string]bool{"accepted": e == nil}, e, response.Options{})
}
func (h *Handler) list(w http.ResponseWriter, r *http.Request, resource string) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		e = messenger.Fail(apperror.ValidationFailed)
	}
	for k, v := range q {
		if len(v) != 1 || (k != "cursor" && k != "limit") {
			e = messenger.Fail(apperror.ValidationFailed)
		}
	}
	limit := 20
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			e = messenger.Fail(apperror.ValidationFailed)
		} else {
			limit = n
		}
	}
	var out messenger.Page
	if e == nil {
		out, e = h.s.List(r.Context(), cred(r), resource, q.Get("cursor"), limit)
	}
	h.write(w, r, out, e, response.Options{Meta: &response.Meta{Pagination: response.Pagination{Limit: limit, NextCursor: out.Next, HasMore: out.More}}})
}
func (h *Handler) attachment(w http.ResponseWriter, r *http.Request) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		e = messenger.Fail(apperror.ValidationFailed)
	}
	for k, v := range q {
		if k != "preview" || len(v) != 1 || (v[0] != "true" && v[0] != "false") {
			e = messenger.Fail(apperror.ValidationFailed)
		}
	}
	var id string
	if e == nil {
		id, e = h.s.Attachment(r.Context(), cred(r), chi.URLParam(r, "id"), chi.URLParam(r, "message_id"))
	}
	if e == nil && h.media == nil {
		e = messenger.Fail(apperror.ServiceUnavailable)
	}
	var data []byte
	if e == nil {
		data, e = h.media.ReadPrivate(r.Context(), id, q.Get("preview") == "true")
	}
	if e == nil {
		var current string
		current, e = h.s.Attachment(r.Context(), cred(r), chi.URLParam(r, "id"), chi.URLParam(r, "message_id"))
		if e == nil && current != id {
			e = messenger.Fail(apperror.Forbidden)
		}
	}
	if e != nil {
		h.write(w, r, nil, e, response.Options{})
		return
	}
	w.Header().Set("Cache-Control", "private,no-store")
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", `inline; filename="attachment.png"`)
	w.WriteHeader(200)
	if _, e = w.Write(data); e != nil {
		panic(http.ErrAbortHandler)
	}
}
