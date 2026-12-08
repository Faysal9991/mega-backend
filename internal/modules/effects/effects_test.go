package effects

import (
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"testing"
	"time"
)

func TestConfigurationBounds(t *testing.T) {
	base := Change{Type: "rocket_launch", Name: "Rocket 🚀", Asset: access.ID(), Format: "svga", DurationMS: 1000, Priority: 10, Enabled: true, Triggers: []string{"admin_test"}, ValidUntil: time.Now().Add(time.Hour), Reason: "Approved metadata"}
	if !base.Valid() {
		t.Fatal("valid configuration")
	}
	for _, typ := range []string{"birthday_celebration", "party_fireworks", "host_entrance", "gift_celebration", "future_custom"} {
		c := base
		c.Type = typ
		if !c.Valid() {
			t.Fatal("custom type")
		}
	}
	for _, mutate := range []func(*Change){func(c *Change) { c.DurationMS = 30001 }, func(c *Change) { c.Priority = -1 }, func(c *Change) { c.Format = "svg" }, func(c *Change) { c.Triggers = []string{"gift"} }, func(c *Change) { c.Triggers = []string{"admin_test", "admin_test"} }, func(c *Change) { c.Asset = "https://forged.invalid" }, func(c *Change) { c.Name = "\n" }, func(c *Change) { c.Reason = "" }} {
		c := base
		mutate(&c)
		if c.Valid() {
			t.Fatal("unsafe configuration")
		}
	}
}
func TestTriggersCannotClaimPayment(t *testing.T) {
	r := Request{Room: access.ID(), Session: access.ID(), Category: "admin_test", Reason: "Explicit test"}
	if !r.Valid() {
		t.Fatal("valid test")
	}
	r.Category = "gift"
	if r.Valid() {
		t.Fatal("client can claim gift settlement")
	}
	r.Category = "scheduled_event"
	if r.Valid() {
		t.Fatal("missing event")
	}
	r.Scheduled = access.ID()
	if !r.Valid() {
		t.Fatal("valid event reference")
	}
	r.Category = "host_entrance"
	if r.Valid() {
		t.Fatal("irrelevant event")
	}
}
