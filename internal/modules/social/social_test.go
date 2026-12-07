package social

import "testing"

func TestTransitions(t *testing.T) {
	for _, v := range []struct {
		state, action string
		sender        bool
		want          string
	}{
		{"", "send", true, "pending"}, {"rejected", "send", true, "pending"}, {"cancelled", "send", true, "pending"}, {"removed", "send", true, "pending"}, {"pending", "send", true, "pending"}, {"accepted", "send", true, "accepted"},
		{"pending", "accept", false, "accepted"}, {"accepted", "accept", false, "accepted"}, {"pending", "reject", false, "rejected"}, {"rejected", "reject", false, "rejected"}, {"pending", "cancel", true, "cancelled"}, {"cancelled", "cancel", true, "cancelled"}, {"accepted", "remove", true, "removed"}, {"removed", "remove", false, "removed"},
	} {
		got, e := Next(v.state, v.action, v.sender)
		if e != nil || got != v.want {
			t.Fatalf("%+v: %s %v", v, got, e)
		}
	}
	for _, v := range []struct {
		state, action string
		sender        bool
	}{{"pending", "accept", true}, {"pending", "reject", true}, {"pending", "cancel", false}, {"removed", "accept", false}, {"rejected", "accept", false}, {"cancelled", "accept", false}, {"", "accept", false}, {"pending", "remove", false}, {"accepted", "cancel", true}} {
		if _, e := Next(v.state, v.action, v.sender); e == nil {
			t.Fatalf("unauthorized transition %+v", v)
		}
	}
}
func TestPrivateDefaultsAndEnums(t *testing.T) {
	if (Privacy{}).Valid() {
		t.Fatal("missing privacy accepted")
	}
	for _, a := range []string{"nobody", "everyone"} {
		for _, b := range []string{"nobody", "friends"} {
			if !(Privacy{a, b}).Valid() {
				t.Fatal("valid privacy rejected")
			}
		}
	}
	if (Privacy{"everyone", "everyone"}).Valid() {
		t.Fatal("public presence accepted")
	}
}
