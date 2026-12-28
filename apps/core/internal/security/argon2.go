package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	// MinPINLength enforces at least 6 characters for the Owner PIN (D-041).
	MinPINLength = 6
	// MaxPINLength prevents excessive input sizes during hashing/verification.
	MaxPINLength = 128

	// Default Argon2id parameters tuned to exceed OWASP minimum (19 MiB, t=2, p=1)
	// while remaining safely within fala-core's 128 MB container memory cap (D-026).
	defaultArgonMemoryKiB uint32 = 19 * 1024 // 19456 KiB (19 MiB)
	defaultArgonTime      uint32 = 3
	defaultArgonThreads   uint8  = 1
	defaultArgonSaltLen          = 16
	defaultArgonKeyLen    uint32 = 32

	minArgonMemoryKiB uint32 = 8 * 1024
	maxArgonMemoryKiB uint32 = 64 * 1024
	minArgonTime      uint32 = 1
	maxArgonTime      uint32 = 10
	minArgonThreads   uint8  = 1
	maxArgonThreads   uint8  = 4
	minArgonSaltLen          = 8
	minArgonKeyLen    uint32 = 16
	maxArgonKeyLen    uint32 = 64
)

var (
	// ErrPINTooShort indicates the PIN failed minimum length policy.
	ErrPINTooShort = errors.New("PIN must be at least 6 characters")
	// ErrPINTooLong indicates the PIN exceeded maximum allowed length.
	ErrPINTooLong = errors.New("PIN exceeds maximum length")
	// ErrInvalidArgon2Hash indicates a malformed or unsupported Argon2id PHC string.
	ErrInvalidArgon2Hash = errors.New("invalid Argon2id PHC hash")
)

type argon2Params struct {
	memory  uint32
	time    uint32
	threads uint8
	salt    []byte
	hash    []byte
}

// HashPIN generates a salted Argon2id PHC string for FALA_OWNER_PIN_HASH.
func HashPIN(pin string) (string, error) {
	if err := ValidatePINInput(pin); err != nil {
		return "", err
	}

	salt := make([]byte, defaultArgonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate argon2 salt: %w", err)
	}

	derived := argon2.IDKey(
		[]byte(pin),
		salt,
		defaultArgonTime,
		defaultArgonMemoryKiB,
		defaultArgonThreads,
		defaultArgonKeyLen,
	)

	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(derived)

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		defaultArgonMemoryKiB,
		defaultArgonTime,
		defaultArgonThreads,
		b64Salt,
		b64Hash,
	), nil
}

// ValidatePINInput checks basic PIN length constraints before hashing.
func ValidatePINInput(pin string) error {
	if strings.TrimSpace(pin) == "" {
		return ErrPINTooShort
	}
	n := utf8.RuneCountInString(pin)
	if n < MinPINLength {
		return ErrPINTooShort
	}
	if n > MaxPINLength {
		return ErrPINTooLong
	}
	return nil
}

// ValidateArgon2idHash verifies that an Argon2id PHC string is well-formed and safe.
func ValidateArgon2idHash(encoded string) error {
	_, err := parseArgon2idPHC(encoded)
	return err
}

// VerifyPIN verifies a candidate PIN against an Argon2id PHC hash in constant time.
func VerifyPIN(pin, encoded string) (bool, error) {
	params, err := parseArgon2idPHC(encoded)
	if err != nil {
		return false, err
	}
	if pin == "" || utf8.RuneCountInString(pin) > MaxPINLength {
		return false, nil
	}

	keyLen := uint32(len(params.hash))
	derived := argon2.IDKey(
		[]byte(pin),
		params.salt,
		params.time,
		params.memory,
		params.threads,
		keyLen,
	)

	match := subtle.ConstantTimeCompare(derived, params.hash) == 1
	return match, nil
}

func parseArgon2idPHC(encoded string) (argon2Params, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return argon2Params{}, ErrInvalidArgon2Hash
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return argon2Params{}, ErrInvalidArgon2Hash
	}

	var (
		memory  uint64
		timeVal uint64
		threads uint64
		hasM    bool
		hasT    bool
		hasP    bool
	)
	for _, kv := range strings.Split(parts[3], ",") {
		pair := strings.SplitN(kv, "=", 2)
		if len(pair) != 2 {
			return argon2Params{}, ErrInvalidArgon2Hash
		}
		num, err := strconv.ParseUint(pair[1], 10, 32)
		if err != nil {
			return argon2Params{}, ErrInvalidArgon2Hash
		}
		switch pair[0] {
		case "m":
			memory = num
			hasM = true
		case "t":
			timeVal = num
			hasT = true
		case "p":
			threads = num
			hasP = true
		default:
			return argon2Params{}, ErrInvalidArgon2Hash
		}
	}

	if !hasM || !hasT || !hasP {
		return argon2Params{}, ErrInvalidArgon2Hash
	}
	if uint32(memory) < minArgonMemoryKiB || uint32(memory) > maxArgonMemoryKiB {
		return argon2Params{}, ErrInvalidArgon2Hash
	}
	if uint32(timeVal) < minArgonTime || uint32(timeVal) > maxArgonTime {
		return argon2Params{}, ErrInvalidArgon2Hash
	}
	if threads < uint64(minArgonThreads) || threads > uint64(maxArgonThreads) {
		return argon2Params{}, ErrInvalidArgon2Hash
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < minArgonSaltLen {
		return argon2Params{}, ErrInvalidArgon2Hash
	}

	hash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || uint32(len(hash)) < minArgonKeyLen || uint32(len(hash)) > maxArgonKeyLen {
		return argon2Params{}, ErrInvalidArgon2Hash
	}

	return argon2Params{
		memory:  uint32(memory),
		time:    uint32(timeVal),
		threads: uint8(threads),
		salt:    salt,
		hash:    hash,
	}, nil
}
