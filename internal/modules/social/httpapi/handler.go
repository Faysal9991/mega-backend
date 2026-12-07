// Package httpapi exposes actor-scoped Social resources.
package httpapi

import (
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/social"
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

type Handler struct {
	s social.Store
	w *response.Writer
	d *validation.Decoder
}

func New(s social.Store, l *slog.Logger) (*Handler, error) {
	if s == nil {
		return nil, errors.New("social: store required")
	}
	w, e := response.New(l)
	if e != nil {
		return nil, e
	}
	d, e := validation.NewNonNullSnakeCaseDecoder(1024)
	if e != nil {
		return nil, e
	}
	return &Handler{s, w, d}, nil
}
func credentials(r *http.Request) access.Credentials {
	a := r.Header.Get("Authorization")
	if !strings.HasPrefix(a, "Bearer ") || len(r.Header.Values("Authorization")) != 1 || len(r.Header.Values("X-Installation-ID")) != 1 {
		return access.Credentials{}
	}
	return access.Credentials{Access: strings.TrimPrefix(a, "Bearer "), Installation: r.Header.Get("X-Installation-ID")}
}
func (h *Handler) write(w http.ResponseWriter, r *http.Request, code string, v any, e error, o response.Options) {
	w.Header().Set("Cache-Control", "no-store")
	var err error
	if e != nil {
		if apperror.Public(e).Code() == apperror.RateLimited {
			w.Header().Set("Retry-After", "60")
		}
		err = h.w.Error(w, r, e)
	} else {
		err = h.w.Success(w, r, 200, code, v, o)
	}
	if err != nil {
		panic(http.ErrAbortHandler)
	}
}
func (h *Handler) Mount(r chi.Router) {
	r.Get("/social/privacy", h.privacy)
	r.Put("/social/privacy", h.privacy)
	r.Get("/social/counts", func(w http.ResponseWriter, r *http.Request) {
		v, e := h.s.Counts(r.Context(), credentials(r))
		h.write(w, r, "SOCIAL_COUNTS_FETCHED", v, e, response.Options{})
	})
	r.Get("/social/users/{account_id}", func(w http.ResponseWriter, r *http.Request) {
		v, e := h.s.Relationship(r.Context(), credentials(r), chi.URLParam(r, "account_id"))
		h.write(w, r, "SOCIAL_RELATIONSHIP_FETCHED", v, e, response.Options{})
	})
	r.Put("/social/users/{account_id}/relationship", h.mutate)
	for _, kind := range []string{"friends", "incoming", "outgoing", "followers", "following", "blocks", "online_friends"} {
		r.Get("/social/"+kind, func(w http.ResponseWriter, r *http.Request) { h.list(w, r, kind) })
	}
}
func (h *Handler) privacy(w http.ResponseWriter, r *http.Request) {
	var in *social.Privacy
	var e error
	if r.Method == http.MethodPut {
		in = &social.Privacy{}
		e = h.d.Decode(r, in)
	}
	var v social.Privacy
	if e == nil {
		v, e = h.s.Privacy(r.Context(), credentials(r), in)
	}
	h.write(w, r, "SOCIAL_PRIVACY_FETCHED", v, e, response.Options{})
}
func (h *Handler) mutate(w http.ResponseWriter, r *http.Request) {
	var in social.Request
	e := h.d.Decode(r, &in)
	var v social.Relationship
	if len(r.Header.Values("Idempotency-Key")) != 1 {
		e = social.Fail(apperror.ValidationFailed)
	}
	if e == nil {
		v, e = h.s.Mutate(r.Context(), credentials(r), chi.URLParam(r, "account_id"), r.Header.Get("Idempotency-Key"), in)
	}
	h.write(w, r, "SOCIAL_RELATIONSHIP_UPDATED", v, e, response.Options{})
}
func (h *Handler) list(w http.ResponseWriter, r *http.Request, kind string) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	limit := 20
	if e != nil {
		e = social.Fail(apperror.ValidationFailed)
	}
	for k, v := range q {
		if (k != "cursor" && k != "limit") || len(v) != 1 {
			e = social.Fail(apperror.ValidationFailed)
		}
	}
	if raw := q.Get("limit"); raw != "" {
		var err error
		limit, err = strconv.Atoi(raw)
		if err != nil {
			e = social.Fail(apperror.ValidationFailed)
		}
	}
	var p social.Page
	if e == nil {
		p, e = h.s.List(r.Context(), credentials(r), kind, q.Get("cursor"), limit)
	}
	h.write(w, r, "SOCIAL_LIST_FETCHED", p, e, response.Options{Meta: &response.Meta{Pagination: response.Pagination{Limit: limit, NextCursor: p.Next, HasMore: p.More}}})
}
