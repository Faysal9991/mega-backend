package postgres

import (
	"github.com/Faysal9991/mega-backend/internal/modules/wallet"
	"strings"
	"testing"
)

func TestReceiverRetryFingerprintRequiresDedicatedKey(t *testing.T) {
	c := wallet.Command{Kind: "withdrawal", Amount: 5, MethodID: strings.Repeat("a", 32), MethodVersion: strings.Repeat("b", 32), Receiver: map[string]string{"account": "01012345678"}}
	r := &Repository{}
	if _, e := r.commandFingerprint(c); e == nil {
		t.Fatal("missing key allowed receiver fingerprint")
	}
	r.WithReceiverKey([]byte(strings.Repeat("k", 32)))
	a, e := r.commandFingerprint(c)
	if e != nil {
		t.Fatal(e)
	}
	plain, e := wallet.Fingerprint(wallet.CanonicalCommand(c))
	if e != nil || a == plain {
		t.Fatal("receiver fingerprint remained an unkeyed dictionary hash")
	}
	r.WithReceiverKey([]byte(strings.Repeat("z", 32)))
	b, e := r.commandFingerprint(c)
	if e != nil || a == b {
		t.Fatal("receiver retry not bound to dedicated key")
	}
}
