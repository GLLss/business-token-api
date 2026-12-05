package modelcatalog

import "testing"

func TestAPIKeyEncryptionDoesNotContainPlaintext(t *testing.T) {
	const key = "sk-secret-value-123"
	encrypted, err := EncryptAPIKey(key, "channel-key")
	if err != nil {
		t.Fatal(err)
	}
	if encrypted == key || len(encrypted) < 20 {
		t.Fatalf("encrypted=%q", encrypted)
	}
	if got := DecryptAPIKey(encrypted, "channel-key"); got != key {
		t.Fatalf("decrypt=%q", got)
	}
	if APIKeyLast4(key) != "-123" {
		t.Fatalf("last4=%q", APIKeyLast4(key))
	}
}
