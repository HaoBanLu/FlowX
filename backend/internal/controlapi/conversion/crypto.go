package conversion

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"strings"
)

func dataKey() []byte {
	raw := os.Getenv("FLOWX_DATA_KEY")
	if path := os.Getenv("FLOWX_DATA_KEY_FILE"); raw == "" && path != "" {
		if b, err := os.ReadFile(path); err == nil {
			raw = string(b)
		}
	}
	if raw == "" {
		raw = os.Getenv("FLOWX_JWT_SECRET")
	}
	raw = strings.TrimSpace(raw)
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}
func sealSecret(plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(dataKey())
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return append(nonce, gcm.Seal(nil, nonce, plain, []byte("flowx:postback:v1"))...), nil
}
func openSecret(value []byte) ([]byte, error) {
	if len(value) == 32 {
		return value, nil
	} // one-release compatibility for pre-encryption development rows
	block, err := aes.NewCipher(dataKey())
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(value) < gcm.NonceSize() {
		return nil, errors.New("invalid encrypted secret")
	}
	nonce, ciphertext := value[:gcm.NonceSize()], value[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ciphertext, []byte("flowx:postback:v1"))
}
