package config

import "testing"

func TestRealtimeConfig(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
		ok   bool
	}{{"disabled", nil, true}, {"browser", map[string]string{"WS_ENABLED": "true", "WS_ORIGINS": "https://client.test"}, true}, {"explicit native", map[string]string{"WS_ENABLED": "true", "WS_NATIVE_ENABLED": "true"}, true}, {"policy required", map[string]string{"WS_ENABLED": "true"}, false}, {"wildcard", map[string]string{"WS_ORIGINS": "https://*.test"}, false}, {"path", map[string]string{"WS_ORIGINS": "https://client.test/"}, false}, {"cleartext", map[string]string{"WS_ORIGINS": "http://client.test"}, false}, {"bounds", map[string]string{"WS_MAX_PENDING_PER_IP": "1000000"}, false}} {
		t.Run(tc.name, func(t *testing.T) {
			_, e := LoadRealtime(func(k string) (string, bool) { v, ok := tc.env[k]; return v, ok })
			if (e == nil) != tc.ok {
				t.Fatal("configuration result", e)
			}
		})
	}
}
