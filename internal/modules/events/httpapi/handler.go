package httpapi

import (
	"context"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/events"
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
	ReadEventPoster(context.Context, string, bool) ([]byte, error)
}
type Handler struct {
	api   events.API
	media Media
	w     *response.Writer
	d     *validation.Decoder
}

func New(a events.API, m Media, l *slog.Logger) (*Handler, error) {
	if a == nil || m == nil {
		return nil, errors.New("events: dependencies required")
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
		err = h.w.Success(w, r, 200, "EVENT_REQUEST_COMPLETED", v, opts)
	}
	if err != nil {
		panic(http.ErrAbortHandler)
	}
}
func key(r *http.Request) (string, error) {
	if len(r.Header.Values("Idempotency-Key")) != 1 || r.URL.RawQuery != "" {
		return "", events.Fail(apperror.ValidationFailed)
	}
	return r.Header.Get("Idempotency-Key"), nil
}
func (h *Handler) command(w http.ResponseWriter, r *http.Request, id string, staff bool) {
	var in events.Command
	e := h.d.Decode(r, &in)
	k, ke := key(r)
	if ke != nil {
		e = ke
	}
	if id == "" && in.Action == "" {
		in.Action = "create"
	}
	if in.Details != nil && in.Details.Visibility == "" {
		in.Details.Visibility = "invite_only"
	}
	var v events.Result
	if e == nil {
		v, e = h.api.Command(r.Context(), credentials(r), id, k, in, staff)
	}
	h.write(w, r, v, e, response.Options{})
}
func (h *Handler) Mount(r chi.Router) {
	r.Post("/events", func(w http.ResponseWriter, r *http.Request) { h.command(w, r, "", false) })
	r.Post("/events/{id}/commands", func(w http.ResponseWriter, r *http.Request) { h.command(w, r, chi.URLParam(r, "id"), false) })
	r.Post("/admin/events/{id}/commands", func(w http.ResponseWriter, r *http.Request) { h.command(w, r, chi.URLParam(r, "id"), true) })
	r.Get("/events/categories", func(w http.ResponseWriter, r *http.Request) {
		var v any
		var e error
		if r.URL.RawQuery != "" {
			e = events.Fail(apperror.ValidationFailed)
		} else {
			v, e = h.api.Categories(r.Context(), credentials(r))
		}
		h.write(w, r, v, e, response.Options{})
	})
	r.Put("/admin/events/categories", func(w http.ResponseWriter, r *http.Request) {
		var in events.CategoryChange
		e := h.d.Decode(r, &in)
		k, ke := key(r)
		if ke != nil {
			e = ke
		}
		if e == nil {
			e = h.api.Category(r.Context(), credentials(r), k, in)
		}
		h.write(w, r, map[string]bool{"updated": e == nil}, e, response.Options{})
	})
	r.Get("/events/{id}", func(w http.ResponseWriter, r *http.Request) {
		var v any
		var e error
		if r.URL.RawQuery != "" {
			e = events.Fail(apperror.ValidationFailed)
		} else {
			v, e = h.api.Get(r.Context(), credentials(r), chi.URLParam(r, "id"))
		}
		h.write(w, r, v, e, response.Options{})
	})
	r.Get("/events", func(w http.ResponseWriter, r *http.Request) {
		q, l, e := pageQuery(r, true)
		var p events.Page
		if e == nil {
			mode := q.Get("mode")
			if mode == "" {
				mode = "upcoming"
			}
			p, e = h.api.List(r.Context(), credentials(r), mode, q.Get("cursor"), l)
		}
		h.page(w, r, p, l, e)
	})
	for _, kind := range []string{"attendees", "performers"} {
		r.Get("/events/{id}/"+kind, func(w http.ResponseWriter, r *http.Request) {
			q, l, e := pageQuery(r, false)
			var p events.Page
			if e == nil {
				p, e = h.api.People(r.Context(), credentials(r), chi.URLParam(r, "id"), kind, q.Get("cursor"), l)
			}
			h.page(w, r, p, l, e)
		})
	}
	r.Get("/events/{id}/poster", h.poster)
}
func pageQuery(r *http.Request, mode bool) (url.Values, int, error) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		return q, 0, events.Fail(apperror.ValidationFailed)
	}
	for k, v := range q {
		if len(v) != 1 || k != "limit" && k != "cursor" && (!mode || k != "mode") {
			return q, 0, events.Fail(apperror.ValidationFailed)
		}
	}
	l := 10
	if v := q.Get("limit"); v != "" {
		l, e = strconv.Atoi(v)
	}
	if e != nil || l < 1 || l > 20 || len(q.Get("cursor")) > 256 {
		return q, 0, events.Fail(apperror.ValidationFailed)
	}
	return q, l, nil
}
func (h *Handler) page(w http.ResponseWriter, r *http.Request, p events.Page, l int, e error) {
	h.write(w, r, map[string]any{"items": p.Items}, e, response.Options{Meta: &response.Meta{Pagination: response.Pagination{Limit: l, NextCursor: p.Next, HasMore: p.More}}})
}
func (h *Handler) poster(w http.ResponseWriter, r *http.Request) {
	var e error
	if r.URL.RawQuery != "" {
		e = events.Fail(apperror.ValidationFailed)
	}
	id := chi.URLParam(r, "id")
	asset := ""
	if e == nil {
		asset, e = h.api.Poster(r.Context(), credentials(r), id)
	}
	var b []byte
	if e == nil {
		b, e = h.media.ReadEventPoster(r.Context(), asset, false)
	}
	if e == nil {
		current, er := h.api.Poster(r.Context(), credentials(r), id)
		e = er
		if current != asset && e == nil {
			e = events.Fail(apperror.Forbidden)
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
