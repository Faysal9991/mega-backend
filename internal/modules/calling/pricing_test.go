package calling

import (
	"math"
	"testing"
)

func TestBillingAcceptanceGate(t *testing.T) {
	for _, v := range []struct {
		request, end bool
		want         string
	}{{false, false, "disabled"}, {true, false, "blocked_policy"}, {true, true, "closed_no_charge"}, {false, true, "closed_no_charge"}} {
		if got := BillingState(v.request, v.end); got != v.want {
			t.Fatal(got)
		}
	}
	for _, v := range []struct {
		connected, gap bool
		want           string
	}{{false, false, "not_available"}, {false, true, "not_available"}, {true, false, "unproven"}, {true, true, "discontinuous"}} {
		if got := EvidenceState(v.connected, v.gap); got != v.want {
			t.Fatal(got)
		}
	}
}
func TestPriceValidation(t *testing.T) {
	p := PriceChange{Previous: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Rate: math.MaxInt64, Reason: "Synthetic price metadata"}
	if !p.Valid() {
		t.Fatal("int64 exact metadata")
	}
	p.Rate = -1
	if p.Valid() {
		t.Fatal("negative rate")
	}
	p.Rate = 0
	p.Reason = ""
	if p.Valid() {
		t.Fatal("audit reason missing")
	}
}
