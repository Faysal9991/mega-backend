package config

import "testing"

func TestCallingGate(t *testing.T) {
	for _, v := range []struct {
		flag, ack  string
		env        Environment
		db, user   string
		live, want bool
	}{
		{"", "", Production, "prod", "app", false, false}, {"false", "", Test, "biho_live_test", "biho_live_test_app", true, false},
		{"true", "biho_live_test", Test, "biho_live_test", "biho_live_test_app", true, true},
		{"true", "biho_live_test", Production, "biho_live_test", "biho_live_test_app", true, false},
		{"true", "biho_live_test", Staging, "biho_live_test", "biho_live_test_app", true, false},
		{"true", "", Test, "biho_live_test", "biho_live_test_app", true, false},
		{"true", "biho_live_test", Test, "prod", "biho_live_test_app", true, false},
		{"true", "biho_live_test", Test, "biho_live_test", "biho_live_test_migrator", true, false},
		{"true", "biho_live_test", Test, "biho_live_test", "biho_live_test_app", false, false},
		{"TRUE", "biho_live_test", Test, "biho_live_test", "biho_live_test_app", true, false},
	} {
		got, e := LoadCalling(func(k string) (string, bool) {
			if k == "PRIVATE_CALLS_ENABLED" {
				return v.flag, true
			}
			return v.ack, true
		}, v.env, DatabaseConfig{Name: v.db, User: v.user}, v.live)
		if got != v.want || v.flag != "" && v.flag != "false" && !v.want && e == nil {
			t.Fatalf("gate: %+v %t %v", v, got, e)
		}
	}
	if _, e := LoadCalling(nil, Test, DatabaseConfig{}, true); e == nil {
		t.Fatal("nil lookup")
	}
}
