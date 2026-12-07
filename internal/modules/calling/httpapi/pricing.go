package httpapi

import (
	"github.com/Faysal9991/mega-backend/internal/modules/calling"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/response"
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/url"
	"strconv"
)

func (h *Handler) mountPricing(r chi.Router, p calling.PricingAPI) {
	r.Get("/admin/calls/pricing/{kind}", func(w http.ResponseWriter, r *http.Request) {
		var v calling.Price
		var e error
		if r.URL.RawQuery != "" {
			e = calling.Fail(apperror.ValidationFailed)
		} else {
			v, e = p.Price(r.Context(), credentials(r), chi.URLParam(r, "kind"))
		}
		h.write(w, r, v, e, response.Options{})
	})
	r.Put("/admin/calls/pricing/{kind}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Previous  string `json:"previous_policy_id"`
			Rate      *int64 `json:"rate_units_per_minute"`
			Requested *bool  `json:"charges_requested"`
			Reason    string `json:"reason"`
		}
		e := h.d.Decode(r, &in)
		k, ke := key(r)
		if ke != nil {
			e = ke
		}
		if in.Rate == nil || in.Requested == nil || r.URL.RawQuery != "" {
			e = calling.Fail(apperror.ValidationFailed)
		}
		var v calling.Price
		if e == nil {
			v, e = p.ChangePrice(r.Context(), credentials(r), chi.URLParam(r, "kind"), k, calling.PriceChange{Previous: in.Previous, Rate: *in.Rate, Requested: *in.Requested, Reason: in.Reason})
		}
		h.write(w, r, v, e, response.Options{})
	})
	r.Get("/admin/calls/pricing/{kind}/history", func(w http.ResponseWriter, r *http.Request) {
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
		var page calling.PricePage
		if e == nil {
			page, e = p.Prices(r.Context(), credentials(r), chi.URLParam(r, "kind"), q.Get("cursor"), limit)
		}
		h.write(w, r, page, e, response.Options{Meta: &response.Meta{Pagination: response.Pagination{Limit: limit, NextCursor: page.Next, HasMore: page.More}}})
	})
	r.Post("/call-quotes", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Conversation string `json:"conversation_id"`
			Type         string `json:"call_type"`
		}
		e := h.d.Decode(r, &in)
		k, ke := key(r)
		if ke != nil {
			e = ke
		}
		if r.URL.RawQuery != "" {
			e = calling.Fail(apperror.ValidationFailed)
		}
		var v calling.Quote
		if e == nil {
			v, e = p.Quote(r.Context(), credentials(r), in.Conversation, in.Type, k)
		}
		h.write(w, r, v, e, response.Options{})
	})
	r.Get("/calls/{id}/billing", func(w http.ResponseWriter, r *http.Request) {
		var v calling.Receipt
		var e error
		if r.URL.RawQuery != "" {
			e = calling.Fail(apperror.ValidationFailed)
		} else {
			v, e = p.Receipt(r.Context(), credentials(r), chi.URLParam(r, "id"))
		}
		h.write(w, r, v, e, response.Options{})
	})
	r.Post("/calls/{id}/billing/intents", func(w http.ResponseWriter, r *http.Request) {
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
		var v calling.Intent
		if e == nil {
			v, e = p.PaymentIntent(r.Context(), credentials(r), chi.URLParam(r, "id"), in.Action, k)
		}
		h.write(w, r, v, e, response.Options{})
	})
}
