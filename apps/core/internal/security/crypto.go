package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	// MasterKeySize is the required byte length for AES-256-GCM.
	MasterKeySize = 32
)

var (
	// ErrInvalidMasterKey indicates a missing, malformed, or non-32-byte FALA_MASTER_KEY.
	ErrInvalidMasterKey = errors.New("master key must decode to exactly 32 bytes (64-char hex or base64)")
	// ErrDecryptFailed indicates ciphertext authentication or structural failure.
	ErrDecryptFailed = errors.New("failed to decrypt ciphertext")
)

// DecodeMasterKey decodes a 32-byte master key from 64-character hex or base64.
func DecodeMasterKey(raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, ErrInvalidMasterKey
	}

	if len(trimmed) == MasterKeySize*2 {
		if decoded, err := hex.DecodeString(trimmed); err == nil && len(decoded) == MasterKeySize {
			return decoded, nil
		}
	}

	decoders := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	for _, enc := range decoders {
		if decoded, err := enc.DecodeString(trimmed); err == nil && len(decoded) == MasterKeySize {
			return decoded, nil
		}
	}

	return nil, ErrInvalidMasterKey
}

// Cipher provides authenticated AES-256-GCM encryption for provider API keys at rest.
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher builds an AES-256-GCM Cipher from a 32-byte key.
func NewCipher(masterKey []byte) (*Cipher, error) {
	if len(masterKey) != MasterKeySize {
		return nil, ErrInvalidMasterKey
	}
	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return nil, fmt.Errorf("create aes cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm aead: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// Encrypt seals plaintext with a fresh random 12-byte nonce prepended to the ciphertext.
func (c *Cipher) Encrypt(plaintext string) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate gcm nonce: %w", err)
	}
	return c.aead.Seal(nonce, nonce, []byte(plaintext), nil), nil
}

// Decrypt verifies and decrypts a nonce-prefixed AES-256-GCM ciphertext.
func (c *Cipher) Decrypt(blob []byte) (string, error) {
	nonceSize := c.aead.NonceSize()
	if len(blob) < nonceSize+c.aead.Overhead() {
		return "", ErrDecryptFailed
	}
	nonce := blob[:nonceSize]
	ciphertext := blob[nonceSize:]

	plain, err := c.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", ErrDecryptFailed
	}
	return string(plain), nil
}

// MaskLast4 returns at most the last 4 characters of an API key for safe display.
func MaskLast4(apiKey string) string {
	trimmed := strings.TrimSpace(apiKey)
	if len(trimmed) <= 4 {
		return trimmed
	}
	return trimmed[len(trimmed)-4:]
}
