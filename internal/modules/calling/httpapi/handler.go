package httpapi

import (
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/calling"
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
	api calling.API
	w   *response.Writer
	d   *validation.Decoder
}

func New(api calling.API, l *slog.Logger) (*Handler, error) {
	if api == nil {
		return nil, errors.New("calling: service required")
	}
	w, e := response.New(l)
	if e != nil {
		return nil, e
	}
	d, e := validation.NewNonNullSnakeCaseDecoder(2048)
	if e != nil {
		return nil, e
	}
	return &Handler{api, w, d}, nil
}
func credentials(r *http.Request) access.Credentials {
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
		switch apperror.Public(e).Code() {
		case apperror.RateLimited:
			w.Header().Set("Retry-After", "60")
		case apperror.ServiceUnavailable:
			w.Header().Set("Retry-After", "1")
		}
		err = h.w.Error(w, r, e)
	} else {
		err = h.w.Success(w, r, 200, "CALL_REQUEST_COMPLETED", v, o)
	}
	if err != nil {
		panic(http.ErrAbortHandler)
	}
}
func key(r *http.Request) (string, error) {
	if len(r.Header.Values("Idempotency-Key")) != 1 {
		return "", calling.Fail(apperror.ValidationFailed)
	}
	return r.Header.Get("Idempotency-Key"), nil
}
func (h *Handler) Mount(r chi.Router) {
	if p, ok := h.api.(calling.PricingAPI); ok {
		h.mountPricing(r, p)
	}
	r.Post("/calls", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Conversation string `json:"conversation_id"`
			Type         string `json:"call_type"`
			Quote        string `json:"quote_id,omitempty"`
		}
		e := h.d.Decode(r, &in)
		k, ke := key(r)
		if ke != nil {
			e = ke
		}
		if r.URL.RawQuery != "" {
			e = calling.Fail(apperror.ValidationFailed)
		}
		var v calling.Call
		if e == nil {
			if in.Quote == "" {
				v, e = h.api.Start(r.Context(), credentials(r), in.Conversation, in.Type, k)
			} else if p, ok := h.api.(calling.PricingAPI); ok {
				v, e = p.StartQuoted(r.Context(), credentials(r), in.Conversation, in.Type, in.Quote, k)
			} else {
				e = calling.Fail(apperror.ServiceUnavailable)
			}
		}
		h.write(w, r, v, e, response.Options{})
	})
	r.Get("/calls", h.history)
	r.Get("/calls/{id}", func(w http.ResponseWriter, r *http.Request) {
		var v calling.Call
		var e error
		if r.URL.RawQuery != "" {
			e = calling.Fail(apperror.ValidationFailed)
		} else {
			v, e = h.api.Read(r.Context(), credentials(r), chi.URLParam(r, "id"))
		}
		h.write(w, r, v, e, response.Options{})
	})
	r.Post("/calls/{id}/commands", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Action string `json:"action"`
		}
		e := h.d.Decode(r, &in)
		k, ke := key(r)
		if ke != nil {
			e = ke
		}
		if r.URL.RawQuery != "" {
			e = calling.Fail(apperror.ValidationFailed)
		}
		var v calling.Call
		if e == nil {
			v, e = h.api.Command(r.Context(), credentials(r), chi.URLParam(r, "id"), in.Action, k)
		}
		h.write(w, r, v, e, response.Options{})
	})
	r.Post("/calls/{id}/token", func(w http.ResponseWriter, r *http.Request) {
		var in struct{}
		e := h.d.Decode(r, &in)
		if r.URL.RawQuery != "" {
			e = calling.Fail(apperror.ValidationFailed)
		}
		var v calling.Token
		if e == nil {
			v, e = h.api.Token(r.Context(), credentials(r), chi.URLParam(r, "id"))
		}
		h.write(w, r, v, e, response.Options{})
	})
	r.Post("/calls/{id}/reports", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		e := h.d.Decode(r, &in)
		k, ke := key(r)
		if ke != nil {
			e = ke
		}
		if r.URL.RawQuery != "" {
			e = calling.Fail(apperror.ValidationFailed)
		}
		if e == nil {
			e = h.api.Report(r.Context(), credentials(r), chi.URLParam(r, "id"), k, in.Reason)
		}
		h.write(w, r, map[string]bool{"reported": e == nil}, e, response.Options{})
	})
	r.Put("/admin/calls/{id}/termination", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		e := h.d.Decode(r, &in)
		k, ke := key(r)
		if ke != nil {
			e = ke
		}
		if r.URL.RawQuery != "" {
			e = calling.Fail(apperror.ValidationFailed)
		}
		if e == nil {
			e = h.api.Terminate(r.Context(), credentials(r), chi.URLParam(r, "id"), k, in.Reason)
		}
		h.write(w, r, map[string]bool{"accepted": e == nil}, e, response.Options{})
	})
}
func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		e = calling.Fail(apperror.ValidationFailed)
	}
	for k, v := range q {
		if (k != "cursor" && k != "limit") || len(v) != 1 {
			e = calling.Fail(apperror.ValidationFailed)
		}
	}
	limit := 20
	if raw := q.Get("limit"); raw != "" {
		var err error
		limit, err = strconv.Atoi(raw)
		if err != nil {
			e = calling.Fail(apperror.ValidationFailed)
		}
	}
	var p calling.Page
	if e == nil {
		p, e = h.api.History(r.Context(), credentials(r), q.Get("cursor"), limit)
	}
	h.write(w, r, p, e, response.Options{Meta: &response.Meta{Pagination: response.Pagination{Limit: limit, NextCursor: p.Next, HasMore: p.More}}})
}
