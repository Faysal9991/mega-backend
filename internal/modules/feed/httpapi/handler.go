package httpapi

import (
	"context"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/feed"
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
	ReadFeedImage(context.Context, string, bool) ([]byte, error)
}
type Handler struct {
	api   feed.API
	media Media
	w     *response.Writer
	d     *validation.Decoder
}

func New(a feed.API, m Media, l *slog.Logger) (*Handler, error) {
	if a == nil || m == nil {
		return nil, errors.New("feed: dependencies required")
	}
	w, e := response.New(l)
	if e != nil {
		return nil, e
	}
	d, e := validation.NewNonNullSnakeCaseDecoder(16384)
	if e != nil {
		return nil, e
	}
	return &Handler{a, m, w, d}, nil
}
func credentials(r *http.Request) access.Credentials {
	a, i := r.Header.Values("Authorization"), r.Header.Values("X-Installation-ID")
	if len(a) != 1 || len(i) != 1 || !strings.HasPrefix(a[0], "Bearer ") {
		return access.Credentials{}
	}
	return access.Credentials{Access: strings.TrimPrefix(a[0], "Bearer "), Installation: i[0]}
}
func (h *Handler) write(w http.ResponseWriter, r *http.Request, v any, e error, opts response.Options) {
	w.Header().Set("Cache-Control", "no-store")
	var err error
	if e != nil {
		if apperror.Public(e).Code() == apperror.RateLimited {
			w.Header().Set("Retry-After", "60")
		}
		if apperror.Public(e).Code() == apperror.ServiceUnavailable {
			w.Header().Set("Retry-After", "1")
		}
		err = h.w.Error(w, r, e)
	} else {
		err = h.w.Success(w, r, 200, "FEED_REQUEST_COMPLETED", v, opts)
	}
	if err != nil {
		panic(http.ErrAbortHandler)
	}
}
func commandKey(r *http.Request) (string, error) {
	if len(r.Header.Values("Idempotency-Key")) != 1 {
		return "", feed.Fail(apperror.ValidationFailed)
	}
	return r.Header.Get("Idempotency-Key"), nil
}
func (h *Handler) Mount(r chi.Router) {
	r.Post("/feed/posts", func(w http.ResponseWriter, r *http.Request) { h.command(w, r, "") })
	r.Post("/feed/posts/{id}/commands", func(w http.ResponseWriter, r *http.Request) { h.command(w, r, chi.URLParam(r, "id")) })
	r.Get("/feed/posts/{id}", func(w http.ResponseWriter, r *http.Request) {
		var v any
		var e error
		if r.URL.RawQuery != "" {
			e = feed.Fail(apperror.ValidationFailed)
		} else {
			v, e = h.api.Get(r.Context(), credentials(r), chi.URLParam(r, "id"))
		}
		h.write(w, r, v, e, response.Options{})
	})
	r.Get("/feed", func(w http.ResponseWriter, r *http.Request) {
		q, limit, e := pageQuery(r, true)
		var p feed.Page
		if e == nil {
			mode := q.Get("mode")
			if mode == "" {
				mode = "public"
			}
			p, e = h.api.List(r.Context(), credentials(r), mode, q.Get("profile_id"), q.Get("cursor"), limit)
		}
		h.page(w, r, p, limit, e)
	})
	r.Get("/feed/posts/{id}/comments", func(w http.ResponseWriter, r *http.Request) {
		q, limit, e := pageQuery(r, false)
		var p feed.Page
		if e == nil {
			p, e = h.api.Comments(r.Context(), credentials(r), chi.URLParam(r, "id"), q.Get("cursor"), limit)
		}
		h.page(w, r, p, limit, e)
	})
	r.Get("/feed/posts/{id}/images/{asset}", h.image)
	r.Put("/admin/feed/posts/{id}/moderation", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Comment string `json:"comment_id"`
			Reason  string `json:"reason"`
		}
		e := h.d.Decode(r, &in)
		k, ke := commandKey(r)
		if ke != nil {
			e = ke
		}
		if r.URL.RawQuery != "" {
			e = feed.Fail(apperror.ValidationFailed)
		}
		if e == nil {
			e = h.api.Moderate(r.Context(), credentials(r), chi.URLParam(r, "id"), in.Comment, k, in.Reason)
		}
		h.write(w, r, map[string]bool{"moderated": e == nil}, e, response.Options{})
	})
}
func (h *Handler) command(w http.ResponseWriter, r *http.Request, id string) {
	var in feed.Command
	e := h.d.Decode(r, &in)
	key, ke := commandKey(r)
	if ke != nil {
		e = ke
	}
	if r.URL.RawQuery != "" {
		e = feed.Fail(apperror.ValidationFailed)
	}
	if id == "" {
		if in.Action == "" {
			in.Action = "create"
		}
		if (in.Action == "create" || in.Action == "share") && in.Visibility == "" {
			in.Visibility = "only_me"
		}
	}
	var v feed.Result
	if e == nil {
		v, e = h.api.Command(r.Context(), credentials(r), id, key, in)
	}
	h.write(w, r, v, e, response.Options{})
}
func pageQuery(r *http.Request, feedPage bool) (url.Values, int, error) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		return q, 0, feed.Fail(apperror.ValidationFailed)
	}
	for k, v := range q {
		if len(v) != 1 || k != "limit" && k != "cursor" && (!feedPage || k != "mode" && k != "profile_id") {
			return q, 0, feed.Fail(apperror.ValidationFailed)
		}
	}
	limit := 10
	if v := q.Get("limit"); v != "" {
		limit, e = strconv.Atoi(v)
		if e != nil {
			return q, 0, feed.Fail(apperror.ValidationFailed)
		}
	}
	return q, limit, nil
}
func (h *Handler) page(w http.ResponseWriter, r *http.Request, p feed.Page, limit int, e error) {
	h.write(w, r, map[string]any{"items": p.Items}, e, response.Options{Meta: &response.Meta{Pagination: response.Pagination{Limit: limit, NextCursor: p.Next, HasMore: p.More}}})
}
func (h *Handler) image(w http.ResponseWriter, r *http.Request) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		e = feed.Fail(apperror.ValidationFailed)
	}
	for k, v := range q {
		if k != "preview" || len(v) != 1 || v[0] != "true" && v[0] != "false" {
			e = feed.Fail(apperror.ValidationFailed)
		}
	}
	asset := ""
	if e == nil {
		asset, e = h.api.Image(r.Context(), credentials(r), chi.URLParam(r, "id"), chi.URLParam(r, "asset"))
	}
	var b []byte
	if e == nil {
		b, e = h.media.ReadFeedImage(r.Context(), asset, q.Get("preview") == "true")
	}
	if e == nil {
		current, er := h.api.Image(r.Context(), credentials(r), chi.URLParam(r, "id"), chi.URLParam(r, "asset"))
		e = er
		if current != asset && e == nil {
			e = feed.Fail(apperror.Forbidden)
		}
	}
	if e != nil {
		h.write(w, r, nil, e, response.Options{})
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if _, e = w.Write(b); e != nil {
		panic(http.ErrAbortHandler)
	}
}
