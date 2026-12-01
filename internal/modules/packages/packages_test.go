package packages

import (
	"bytes"
	"encoding/json"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"testing"
)

func TestPurchasablePowerBoundary(t *testing.T) {
	d := Definition{Code: "celebrity", Name: "Celebrity", Price: 100, Duration: 3600, Powers: []string{"room.seat.self_join", "benefit.badge"}, Active: true}
	if e := d.Validate(); e != nil {
		t.Fatal(e)
	}
	for _, p := range access.Capabilities() {
		d.Powers = []string{p.Action}
		e := d.Validate()
		if (e == nil) != p.PackageSafe {
			t.Fatalf("power boundary %s", p.Action)
		}
	}
	d.Powers = []string{}
	d.Price = 0
	if d.Validate() == nil {
		t.Fatal("free invalid configuration")
	}
	d.Price = 1
	d.Duration = 1
	if d.Validate() == nil {
		t.Fatal("invalid duration")
	}
}

func TestVisualValidationAndLegacyFingerprint(t *testing.T) {
	for _, c := range []VisualConfig{{Priority: -1}, {BubbleColor: "#aabbcc;url(x)"}, {Assets: map[string]string{"owner": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}, {Assets: map[string]string{"badge": "../key"}}} {
		if c.Validate() == nil {
			t.Fatal("invalid visual config")
		}
	}
	v := VisualConfig{BubbleColor: "#aAbBcC"}
	if v.Validate() != nil || v.Canonical().BubbleColor != "#AABBCC" {
		t.Fatal("color canonicalization")
	}
	old := struct {
		Kind, ID, Target, Key, Reason string
		Definition                    *Definition
	}{Kind: "grant", ID: "a", Target: "b", Key: "key", Reason: "reason"}
	legacy, e := json.Marshal(old)
	if e != nil {
		t.Fatal(e)
	}
	current, e := json.Marshal(Command{Kind: old.Kind, ID: old.ID, Target: old.Target, Key: old.Key, Reason: old.Reason})
	if e != nil || !bytes.Equal(legacy, current) {
		t.Fatal("historical command fingerprint changed", e)
	}
	zero := int32(0)
	if (GrantOptions{DurationDays: &zero}).Validate() == nil {
		t.Fatal("nonpositive free duration")
	}
}
