package httpapi

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/calling"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	"github.com/Faysal9991/mega-backend/internal/platform/httpserver"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
)

type pricingFake struct {
	calling.API
	calling.PricingAPI
	changes int
}

func (p *pricingFake) ChangePrice(_ context.Context, _ access.Credentials, _, _ string, in calling.PriceChange) (calling.Price, error) {
	p.changes++
	return calling.Price{}, calling.Fail(apperror.Forbidden)
}
func TestPricingTransportCannotApproveMoney(t *testing.T) {
	for _, v := range []struct {
		body   string
		status int
	}{{`{"previous_policy_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","rate_units_per_minute":0,"charges_requested":false,"reason":"Synthetic"}`, 403}, {`{"previous_policy_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","rate_units_per_minute":10,"charges_requested":true,"charges_enabled":true,"reason":"Synthetic"}`, 400}, {`{"previous_policy_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","rate_units_per_minute":10,"charges_requested":true,"payer_id":"forged","reason":"Synthetic"}`, 400}, {`{"previous_policy_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","rate_units_per_minute":10,"reason":"Synthetic"}`, 422}, {`{"previous_policy_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","charges_requested":false,"reason":"Synthetic"}`, 422}, {`{"previous_policy_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","rate_units_per_minute":1.5,"charges_requested":true,"reason":"Synthetic"}`, 400}} {
		p := &pricingFake{}
		log := slog.New(slog.NewTextHandler(io.Discard, nil))
		h, e := New(p, log)
		if e != nil {
			t.Fatal(e)
		}
		cfg, _ := config.Load(func(string) (string, bool) { return "", false })
		r, e := httpserver.NewRouter(cfg.HTTP, log, httpserver.NewLifecycle(nil), h.Mount)
		if e != nil {
			t.Fatal(e)
		}
		q := httptest.NewRequest("PUT", "/api/v1/admin/calls/pricing/audio", strings.NewReader(v.body))
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("Idempotency-Key", "synthetic")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, q)
		if w.Code != v.status || p.changes != map[bool]int{true: 1, false: 0}[v.status == 403] {
			t.Fatalf("status%d want%d calls%d", w.Code, v.status, p.changes)
		}
	}
}
