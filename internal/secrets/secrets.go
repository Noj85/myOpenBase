package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
)

// Box encrypts small secrets with AES-256-GCM.
// The key file is created on first use and must stay private.
type Box struct {
	key []byte
}

func Open(path string) (*Box, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, key, 0o600); err != nil {
			return nil, err
		}
		return &Box{key: key}, nil
	}
	if len(b) != 32 {
		return nil, fmt.Errorf("master key must be 32 bytes")
	}
	return &Box{key: append([]byte(nil), b...)}, nil
}

func (b *Box) Encrypt(plain string) ([]byte, error) {
	block, err := aes.NewCipher(b.key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, []byte(plain), nil), nil
}

func (b *Box) Decrypt(blob []byte) (string, error) {
	block, err := aes.NewCipher(b.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(blob) < gcm.NonceSize() {
		return "", errors.New("ciphertext is too short")
	}
	nonce := blob[:gcm.NonceSize()]
	out, err := gcm.Open(nil, nonce, blob[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(out), nil
}
