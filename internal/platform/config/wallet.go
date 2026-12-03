package config

import "encoding/base64"

// LoadWalletReceiverKey returns an optional dedicated AES256 key. Missing key
// disables new method-bound reservations/reviewer decryption, never plaintext fallback.
func LoadWalletReceiverKey(l LookupEnv) ([]byte, error) {
	if l == nil {
		return nil, invalid("WALLET_RECEIVER_ENCRYPTION_KEY", "lookup required")
	}
	v, ok := l("WALLET_RECEIVER_ENCRYPTION_KEY")
	if !ok || v == "" {
		return nil, nil
	}
	key, e := base64.StdEncoding.DecodeString(v)
	if e != nil || len(key) != 32 {
		return nil, invalid("WALLET_RECEIVER_ENCRYPTION_KEY", "must encode exactly32 bytes")
	}
	return key, nil
}
