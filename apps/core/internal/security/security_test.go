package security

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func TestArgon2idHashAndVerify(t *testing.T) {
	hash, err := HashPIN("123456")
	if err != nil {
		t.Fatalf("HashPIN failed: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("unexpected PHC prefix: %q", hash)
	}
	if err := ValidateArgon2idHash(hash); err != nil {
		t.Fatalf("ValidateArgon2idHash rejected generated hash: %v", err)
	}

	ok, err := VerifyPIN("123456", hash)
	if err != nil || !ok {
		t.Fatalf("expected valid PIN to match, got ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPIN("654321", hash)
	if err != nil || ok {
		t.Fatalf("expected wrong PIN to be rejected, got ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPIN("", hash)
	if err != nil || ok {
		t.Fatalf("expected empty PIN to be rejected, got ok=%v err=%v", ok, err)
	}
}

func TestHashPINEnforcesMinimumLength(t *testing.T) {
	for _, bad := range []string{"", "     ", "12345"} {
		if _, err := HashPIN(bad); !errors.Is(err, ErrPINTooShort) {
			t.Errorf("expected ErrPINTooShort for %q, got %v", bad, err)
		}
	}
}

func TestValidateArgon2idHashRejectsMalformed(t *testing.T) {
	badHashes := []string{
		"",
		"not-a-hash",
		"$bcrypt$v=19$m=19456,t=3,p=1$aaaaaaaaaaaaaaaa$bbbbbbbbbbbbbbbbbbbbbbbb",
		"$argon2id$v=18$m=19456,t=3,p=1$aaaaaaaaaaaaaaaa$bbbbbbbbbbbbbbbbbbbbbbbb",
		"$argon2id$v=19$m=1024,t=3,p=1$aaaaaaaaaaaaaaaa$bbbbbbbbbbbbbbbbbbbbbbbb",
		"$argon2id$v=19$m=19456,t=3,p=1$short$bbbbbbbbbbbbbbbbbbbbbbbb",
	}
	for _, h := range badHashes {
		if err := ValidateArgon2idHash(h); !errors.Is(err, ErrInvalidArgon2Hash) {
			t.Errorf("expected ErrInvalidArgon2Hash for %q, got %v", h, err)
		}
	}
}

func TestDecodeMasterKey(t *testing.T) {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i + 1)
	}

	hexKey := hex.EncodeToString(raw)
	gotHex, err := DecodeMasterKey(hexKey)
	if err != nil || !bytes.Equal(gotHex, raw) {
		t.Fatalf("hex decode failed: err=%v", err)
	}

	b64Key := base64.StdEncoding.EncodeToString(raw)
	gotB64, err := DecodeMasterKey(b64Key)
	if err != nil || !bytes.Equal(gotB64, raw) {
		t.Fatalf("base64 decode failed: err=%v", err)
	}

	for _, bad := range []string{"", "short", hex.EncodeToString(raw[:16]), "not!valid!key!at!all"} {
		if _, err := DecodeMasterKey(bad); !errors.Is(err, ErrInvalidMasterKey) {
			t.Errorf("expected ErrInvalidMasterKey for %q, got %v", bad, err)
		}
	}
}

func TestAES256GCMRoundTripAndTamperRejection(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(0xA0 + i)
	}

	c, err := NewCipher(key)
	if err != nil {
		t.Fatalf("NewCipher failed: %v", err)
	}

	secret := "sk-live-test-example-9876543210"
	ct1, err := c.Encrypt(secret)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	ct2, err := c.Encrypt(secret)
	if err != nil {
		t.Fatalf("second Encrypt failed: %v", err)
	}
	if bytes.Equal(ct1, ct2) {
		t.Fatal("expected random nonce to produce distinct ciphertexts")
	}

	plain, err := c.Decrypt(ct1)
	if err != nil || plain != secret {
		t.Fatalf("Decrypt failed: plain=%q err=%v", plain, err)
	}

	// Tamper ciphertext byte
	tampered := append([]byte(nil), ct1...)
	tampered[len(tampered)-1] ^= 0xFF
	if _, err := c.Decrypt(tampered); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed for tampered ciphertext, got %v", err)
	}

	// Wrong key
	otherKey := make([]byte, 32)
	otherCipher, err := NewCipher(otherKey)
	if err != nil {
		t.Fatalf("NewCipher otherKey failed: %v", err)
	}
	if _, err := otherCipher.Decrypt(ct1); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed with wrong key, got %v", err)
	}

	// Truncated payload
	if _, err := c.Decrypt(ct1[:8]); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed for truncated ciphertext, got %v", err)
	}
}

func TestMaskLast4AndSessionToken(t *testing.T) {
	if got := MaskLast4("sk-provider-abcd1234"); got != "1234" {
		t.Errorf("expected 1234, got %q", got)
	}

	raw1, hash1, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("GenerateSessionToken failed: %v", err)
	}
	raw2, hash2, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("GenerateSessionToken second call failed: %v", err)
	}
	if raw1 == raw2 || hash1 == hash2 {
		t.Fatal("expected unique tokens and hashes")
	}
	if HashSessionToken(raw1) != hash1 {
		t.Fatal("HashSessionToken must be deterministic")
	}
	if !ConstantTimeEqual(hash1, HashSessionToken(raw1)) {
		t.Fatal("ConstantTimeEqual should return true for identical hashes")
	}
	if ConstantTimeEqual(hash1, hash2) {
		t.Fatal("ConstantTimeEqual should return false for distinct hashes")
	}
}
