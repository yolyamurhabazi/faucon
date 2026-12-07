package commerce

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

type privatePayloadCipher struct {
	aead cipher.AEAD
}

func newPrivatePayloadCipher(secret string) *privatePayloadCipher {
	secret = strings.TrimSpace(secret)
	if len(secret) < 32 {
		return nil
	}
	key := sha256.Sum256([]byte("commerce-order-private-data:v1:" + secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil
	}
	return &privatePayloadCipher{aead: aead}
}

func (value *privatePayloadCipher) encryptJSON(associatedID string, payload any) ([]byte, string, error) {
	if value == nil || value.aead == nil {
		return nil, "", ErrShippingProtection
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}
	nonce := make([]byte, value.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, "", err
	}
	ciphertext := value.aead.Seal(nil, nonce, encoded, []byte(associatedID))
	sealed := append(nonce, ciphertext...)
	digest := sha256.Sum256(encoded)
	return sealed, hex.EncodeToString(digest[:]), nil
}

func (value *privatePayloadCipher) decryptJSON(associatedID string, encrypted []byte, destination any) error {
	if value == nil || value.aead == nil {
		return ErrShippingProtection
	}
	if len(encrypted) <= value.aead.NonceSize() {
		return errors.New("encrypted order payload is invalid")
	}
	plaintext, err := value.aead.Open(nil, encrypted[:value.aead.NonceSize()], encrypted[value.aead.NonceSize():], []byte(associatedID))
	if err != nil {
		return errors.New("encrypted order payload cannot be authenticated")
	}
	if err := json.Unmarshal(plaintext, destination); err != nil {
		return errors.New("encrypted order payload is malformed")
	}
	return nil
}
