package calling

import (
	"testing"
	"time"
)

func TestTransitions(t *testing.T) {
	for _, v := range []struct {
		s, a string
		c    bool
		want string
	}{
		{"ringing", "accept", false, "accepted"}, {"ringing", "reject", false, "rejected"}, {"ringing", "busy", false, "busy"}, {"ringing", "cancel", true, "cancelled"}, {"accepted", "hangup", false, "ended"}, {"connecting", "reconnect", true, "reconnecting"}, {"connected", "hangup", true, "ended"}, {"reconnecting", "reconnect", false, "reconnecting"},
		{"ringing", "accept", true, ""}, {"ringing", "cancel", false, ""}, {"ringing", "hangup", true, ""}, {"accepted", "accept", false, ""}, {"ended", "accept", false, ""}, {"connected", "reject", false, ""}, {"ringing", "forged", true, ""},
	} {
		got, e := Next(v.s, v.a, v.c)
		if got != v.want || (e != nil) != (v.want == "") {
			t.Fatalf("%+v got %s %v", v, got, e)
		}
	}
	for _, s := range []string{"rejected", "cancelled", "busy", "missed", "ended", "failed"} {
		if !Terminal(s) {
			t.Fatal(s)
		}
		for _, a := range []string{"accept", "hangup", "reconnect", "cancel"} {
			if _, e := Next(s, a, true); e == nil {
				t.Fatal("terminal reopened")
			}
		}
	}
}
func TestLimits(t *testing.T) {
	l := DefaultLimits()
	if !l.Valid() {
		t.Fatal("defaults")
	}
	l.TokenTTL = 2 * time.Minute
	if l.Valid() {
		t.Fatal("token bound")
	}
	l = DefaultLimits()
	l.Database = time.Hour
	if l.Valid() {
		t.Fatal("database bound")
	}
	l = DefaultLimits()
	l.StartsPerMinute = 100
	if l.Valid() {
		t.Fatal("spam bound")
	}
}
