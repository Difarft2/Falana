package config

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"log/slog"
	"strings"
	"testing"
	"time"

	"fala/core/internal/security"
)

func mapLookup(values map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := values[k]
		return v, ok
	}
}

func validBaseEnv(t *testing.T) map[string]string {
	t.Helper()
	pinHash, err := security.HashPIN("847291")
	if err != nil {
		t.Fatalf("failed to hash test PIN: %v", err)
	}
	return map[string]string{
		"DATABASE_URL":           "postgres://user:pass@postgres:5432/fala?sslmode=disable",
		"AI_RUNTIME_URL":         "http://fala-ai-runtime:8000/",
		"INTERNAL_SERVICE_TOKEN": "test-token-value",
		"FALA_OWNER_PIN_HASH":    pinHash,
		"FALA_MASTER_KEY":        strings.Repeat("ab", 32),
	}
}

func TestLoadDefaults(t *testing.T) {
	env := validBaseEnv(t)
	cfg, err := LoadFromLookup(mapLookup(env))
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if cfg.Port != 8081 {
		t.Errorf("expected default port 8081, got %d", cfg.Port)
	}
	if cfg.AIRuntimeURL != "http://fala-ai-runtime:8000" {
		t.Errorf("expected trailing slash trimmed, got %q", cfg.AIRuntimeURL)
	}
	if cfg.DBMaxConns != 10 || cfg.DBMinConns != 1 {
		t.Errorf("unexpected pool defaults: max=%d min=%d", cfg.DBMaxConns, cfg.DBMinConns)
	}
	if len(cfg.MasterKey) != security.MasterKeySize {
		t.Errorf("expected 32-byte decoded master key, got %d", len(cfg.MasterKey))
	}
	if cfg.SessionTTL != 24*time.Hour {
		t.Errorf("expected default session TTL 24h, got %s", cfg.SessionTTL)
	}
	if cfg.CookieSecure {
		t.Errorf("expected default cookie_secure=false in development")
	}
	if cfg.PersonalityFile != "" {
		t.Errorf("expected empty default personality file, got %q", cfg.PersonalityFile)
	}
}

func TestLoadBase64MasterKeyAndProductionDefaults(t *testing.T) {
	env := validBaseEnv(t)
	rawKey := bytes.Repeat([]byte{0x42}, 32)
	env["FALA_MASTER_KEY"] = base64.StdEncoding.EncodeToString(rawKey)
	env["APP_ENV"] = "production"
	env["FALA_SESSION_TTL"] = "12h"
	env["FALA_PERSONALITY_FILE"] = "/etc/fala/PERSONALITY_SPEC.md"

	cfg, err := LoadFromLookup(mapLookup(env))
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !bytes.Equal(cfg.MasterKey, rawKey) {
		t.Fatalf("decoded base64 master key mismatch")
	}
	if !cfg.CookieSecure {
		t.Errorf("expected default cookie_secure=true in production")
	}
	if cfg.SessionTTL != 12*time.Hour {
		t.Errorf("expected 12h session TTL, got %s", cfg.SessionTTL)
	}
	if cfg.PersonalityFile != "/etc/fala/PERSONALITY_SPEC.md" {
		t.Errorf("unexpected personality file: %q", cfg.PersonalityFile)
	}
}

func TestLoadMissingOrInvalidRequired(t *testing.T) {
	valid := validBaseEnv(t)

	cloneWithout := func(keys ...string) map[string]string {
		out := make(map[string]string, len(valid))
		for k, v := range valid {
			out[k] = v
		}
		for _, k := range keys {
			delete(out, k)
		}
		return out
	}

	cloneWith := func(k, v string) map[string]string {
		out := cloneWithout()
		out[k] = v
		return out
	}

	cases := []struct {
		name string
		env  map[string]string
	}{
		{name: "missing database url", env: cloneWithout("DATABASE_URL")},
		{name: "missing ai runtime url", env: cloneWithout("AI_RUNTIME_URL")},
		{name: "blank internal service token", env: cloneWith("INTERNAL_SERVICE_TOKEN", "   ")},
		{name: "missing owner pin hash", env: cloneWithout("FALA_OWNER_PIN_HASH")},
		{name: "malformed owner pin hash", env: cloneWith("FALA_OWNER_PIN_HASH", "plain-text-pin-123456")},
		{name: "missing master key", env: cloneWithout("FALA_MASTER_KEY")},
		{name: "short master key", env: cloneWith("FALA_MASTER_KEY", "deadbeef")},
		{name: "bad hex master key", env: cloneWith("FALA_MASTER_KEY", strings.Repeat("zz", 32))},
		{name: "invalid session ttl", env: cloneWith("FALA_SESSION_TTL", "10s")},
		{name: "invalid cookie secure bool", env: cloneWith("FALA_COOKIE_SECURE", "definitely")},
		{name: "out of range core port", env: cloneWith("CORE_PORT", "70000")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := LoadFromLookup(mapLookup(tc.env)); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestLogValueRedactsSecrets(t *testing.T) {
	secretDB := "postgres://u:super-secret-db-pass@postgres:5432/db"
	secretToken := "super-secret-internal-token-999"
	secretPINHash := "$argon2id$v=19$m=19456,t=3,p=1$c2VjcmV0c2FsdDEyMzQ1Ng$c2VjcmV0aGFzaDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTI"
	secretMasterKey := bytes.Repeat([]byte{0x5a}, 32)
	secretMasterHex := hex.EncodeToString(secretMasterKey)

	cfg := Config{
		AppEnv:               "test",
		AppVersion:           "0.2.0-dev",
		Port:                 8081,
		DatabaseURL:          secretDB,
		InternalServiceToken: secretToken,
		AIRuntimeURL:         "http://fala-ai-runtime:8000",
		OwnerPINHash:         secretPINHash,
		MasterKey:            secretMasterKey,
		SessionTTL:           24 * time.Hour,
		CookieSecure:         false,
	}

	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	log.Info("loaded config", "config", cfg)

	out := buf.String()
	for _, needle := range []string{secretDB, "super-secret-db-pass", secretToken, secretPINHash, secretMasterHex, "ZZZZ"} {
		if strings.Contains(out, needle) {
			t.Fatalf("sensitive value %q leaked into log output: %s", needle, out)
		}
	}
}

func TestDevBypassAuthGuards(t *testing.T) {
	cloneEnv := func(overrides map[string]string) map[string]string {
		base := validBaseEnv(t)
		for k, v := range overrides {
			base[k] = v
		}
		return base
	}

	// Allowed ONLY in development with cookie_secure=false
	cfg, err := LoadFromLookup(mapLookup(cloneEnv(map[string]string{
		"FALA_ENV":             "development",
		"FALA_COOKIE_SECURE":   "false",
		"FALA_DEV_BYPASS_AUTH": "true",
	})))
	if err != nil {
		t.Fatalf("expected dev bypass allowed in development with cookie_secure=false, got error: %v", err)
	}
	if !cfg.DevBypassAuth || cfg.FalaEnv != "development" || cfg.CookieSecure {
		t.Fatalf("unexpected dev bypass config: %+v", cfg)
	}

	// Strictly rejected in staging, production, or when cookie_secure=true
	forbiddenCases := []struct {
		name      string
		overrides map[string]string
	}{
		{
			name: "dev bypass in production",
			overrides: map[string]string{
				"FALA_ENV":             "production",
				"FALA_COOKIE_SECURE":   "false",
				"FALA_DEV_BYPASS_AUTH": "true",
			},
		},
		{
			name: "dev bypass in staging",
			overrides: map[string]string{
				"FALA_ENV":             "staging",
				"FALA_COOKIE_SECURE":   "false",
				"FALA_DEV_BYPASS_AUTH": "true",
			},
		},
		{
			name: "dev bypass in development with cookie_secure=true",
			overrides: map[string]string{
				"FALA_ENV":             "development",
				"FALA_COOKIE_SECURE":   "true",
				"FALA_DEV_BYPASS_AUTH": "true",
			},
		},
		{
			name: "invalid fala_env value",
			overrides: map[string]string{
				"FALA_ENV": "qa-invalid",
			},
		},
		{
			name: "invalid dev bypass bool",
			overrides: map[string]string{
				"FALA_DEV_BYPASS_AUTH": "maybe",
			},
		},
	}

	for _, tc := range forbiddenCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := LoadFromLookup(mapLookup(cloneEnv(tc.overrides))); err == nil {
				t.Fatalf("expected fatal config error for %s, got nil", tc.name)
			}
		})
	}
}
