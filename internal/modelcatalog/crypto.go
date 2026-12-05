package modelcatalog

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

const encryptionPrefix = "gcm:v1:"

// EncryptAPIKey uses AES-256-GCM. The configured secret is hashed so callers may supply a passphrase.
func EncryptAPIKey(plaintext, secret string) (string, error) {
	if secret == "" {
		return "", errors.New("channel encryption key is required")
	}
	block, err := aes.NewCipher(channelEncryptionKey(secret))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nil, nonce, []byte(plaintext), nil)
	encoded := base64.RawURLEncoding.EncodeToString(nonce) + "." + base64.RawURLEncoding.EncodeToString(sealed)
	return encryptionPrefix + encoded, nil
}

// DecryptAPIKey accepts legacy plaintext values so data encrypted before this migration remains readable.
func DecryptAPIKey(value, secret string) string {
	if value == "" {
		return ""
	}
	if !strings.HasPrefix(value, encryptionPrefix) {
		return value
	}
	parts := strings.SplitN(strings.TrimPrefix(value, encryptionPrefix), ".", 2)
	if len(parts) != 2 {
		return ""
	}
	nonce, err1 := base64.RawURLEncoding.DecodeString(parts[0])
	sealed, err2 := base64.RawURLEncoding.DecodeString(parts[1])
	if err1 != nil || err2 != nil || len(nonce) == 0 {
		return ""
	}
	block, err := aes.NewCipher(channelEncryptionKey(secret))
	if err != nil {
		return ""
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return ""
	}
	plaintext, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		return ""
	}
	return string(plaintext)
}

func APIKeyLast4(plaintext string) string {
	if len(plaintext) <= 4 {
		return plaintext
	}
	return plaintext[len(plaintext)-4:]
}

func channelEncryptionKey(secret string) []byte {
	// SHA-256 turns a configurable passphrase into a fixed-size AES key.
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

var _ = fmt.Sprintf
