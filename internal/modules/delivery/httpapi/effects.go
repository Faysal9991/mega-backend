package httpapi

import (
	"context"
	"encoding/json"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	"github.com/Faysal9991/mega-backend/internal/modules/effects"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/response"
	"github.com/Faysal9991/mega-backend/internal/platform/validation"
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/url"
	"strconv"
)

type EffectsService interface {
	PutEffect(context.Context, access.Credentials, string, string, effects.Change) (any, error)
	Effect(context.Context, access.Credentials, string) (any, error)
	Effects(context.Context, access.Credentials, string, int) (delivery.Page, error)
	TriggerEffect(context.Context, access.Credentials, string, string, effects.Request) (any, error)
	ActiveEffects(context.Context, access.Credentials, string, string, int64) ([]json.RawMessage, error)
	LinkEffect(context.Context, access.Credentials, string, string, string, string) (any, error)
}

func effectKey(r *http.Request) (string, error) {
	if len(r.Header.Values("Idempotency-Key")) != 1 || r.URL.RawQuery != "" {
		return "", delivery.Fail(apperror.ValidationFailed)
	}
	return r.Header.Get("Idempotency-Key"), nil
}
func (h *Handler) mountEffects(router chi.Router, s EffectsService) {
	decoder, e := validation.NewNonNullSnakeCaseDecoder(16384)
	if e != nil {
		panic(e)
	}
	change := func(w http.ResponseWriter, r *http.Request) {
		var in effects.Change
		e := decoder.Decode(r, &in)
		key, ke := effectKey(r)
		if ke != nil {
			e = ke
		}
		var out any
		if e == nil {
			out, e = s.PutEffect(r.Context(), Credentials(r), chi.URLParam(r, "id"), key, in)
		}
		h.write(w, r, 200, out, e, response.Options{})
	}
	router.Post("/admin/effects", change)
	router.Put("/admin/effects/{id}", change)
	router.Get("/admin/effects/{id}", func(w http.ResponseWriter, r *http.Request) {
		var out any
		var e error
		if r.URL.RawQuery != "" {
			e = delivery.Fail(apperror.ValidationFailed)
		} else {
			out, e = s.Effect(r.Context(), Credentials(r), chi.URLParam(r, "id"))
		}
		h.write(w, r, 200, out, e, response.Options{})
	})
	router.Get("/admin/effects", func(w http.ResponseWriter, r *http.Request) {
		q, e := url.ParseQuery(r.URL.RawQuery)
		if e != nil {
			e = delivery.Fail(apperror.ValidationFailed)
		}
		limit := 10
		for k, v := range q {
			if len(v) != 1 || k != "cursor" && k != "limit" {
				e = delivery.Fail(apperror.ValidationFailed)
			}
		}
		if q.Get("limit") != "" {
			var er error
			limit, er = strconv.Atoi(q.Get("limit"))
			if er != nil {
				e = delivery.Fail(apperror.ValidationFailed)
			}
		}
		var p delivery.Page
		if e == nil {
			p, e = s.Effects(r.Context(), Credentials(r), q.Get("cursor"), limit)
		}
		var next *string
		if p.More {
			next = &p.Next
		}
		h.write(w, r, 200, map[string]any{"items": p.Data}, e, response.Options{Meta: &response.Meta{Pagination: response.Pagination{Limit: limit, NextCursor: next, HasMore: p.More}}})
	})
	router.Post("/admin/effects/{id}/test", func(w http.ResponseWriter, r *http.Request) {
		var in effects.Request
		e := decoder.Decode(r, &in)
		key, ke := effectKey(r)
		if ke != nil {
			e = ke
		}
		var out any
		if e == nil {
			out, e = s.TriggerEffect(r.Context(), Credentials(r), chi.URLParam(r, "id"), key, in)
		}
		h.write(w, r, 200, out, e, response.Options{})
	})
	router.Put("/admin/effects/{id}/event-link", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Event  string `json:"event_id"`
			Reason string `json:"reason"`
		}
		e := decoder.Decode(r, &in)
		key, ke := effectKey(r)
		if ke != nil {
			e = ke
		}
		var out any
		if e == nil {
			out, e = s.LinkEffect(r.Context(), Credentials(r), chi.URLParam(r, "id"), in.Event, key, in.Reason)
		}
		h.write(w, r, 200, out, e, response.Options{})
	})
	router.Get("/rooms/{id}/effects", func(w http.ResponseWriter, r *http.Request) {
		q, e := url.ParseQuery(r.URL.RawQuery)
		if e != nil {
			e = delivery.Fail(apperror.ValidationFailed)
		}
		for k, v := range q {
			if len(v) != 1 || k != "session_id" && k != "after_sequence" {
				e = delivery.Fail(apperror.ValidationFailed)
			}
		}
		after := int64(0)
		if q.Get("after_sequence") != "" {
			var er error
			after, er = strconv.ParseInt(q.Get("after_sequence"), 10, 64)
			if er != nil {
				e = delivery.Fail(apperror.ValidationFailed)
			}
		}
		var out any
		if e == nil {
			out, e = s.ActiveEffects(r.Context(), Credentials(r), chi.URLParam(r, "id"), q.Get("session_id"), after)
		}
		h.write(w, r, 200, map[string]any{"items": out}, e, response.Options{})
	})
}
