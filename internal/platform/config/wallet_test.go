package config

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestWalletReceiverKey(t *testing.T) {
	for _, value := range []string{"", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32)), "invalid-sensitive-value"} {
		key, e := LoadWalletReceiverKey(func(string) (string, bool) { return value, true })
		if value == "invalid-sensitive-value" {
			if e == nil || strings.Contains(e.Error(), value) {
				t.Fatal("invalid key leaked/accepted")
			}
		} else if e != nil || value != "" && len(key) != 32 {
			t.Fatal("key validation")
		}
	}
}
