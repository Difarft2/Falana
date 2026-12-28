package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"fala/core/internal/security"
)

const (
	defaultSessionTTL = 24 * time.Hour
	minSessionTTL     = 5 * time.Minute
	maxSessionTTL     = 30 * 24 * time.Hour
)

// Config holds environment-derived runtime settings for FALA Core.
type Config struct {
	FalaEnv              string
	AppEnv               string
	AppVersion           string
	LogLevel             string
	Port                 int
	DatabaseURL          string
	DBMaxConns           int32
	DBMinConns           int32
	AIRuntimeURL         string
	InternalServiceToken string
	AIRuntimeTimeout     time.Duration
	AIRuntimeTestTimeout time.Duration
	AIRuntimeChatTimeout time.Duration
	HealthCheckTimeout   time.Duration

	// Phase 2 & Wave 1.5 security, session, and personality configuration
	OwnerPINHash    string
	MasterKey       []byte
	SessionTTL      time.Duration
	CookieSecure    bool
	DevBypassAuth   bool
	PersonalityFile string
}

// LogValue redacts sensitive fields if Config is ever logged via slog.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("fala_env", c.FalaEnv),
		slog.String("app_env", c.AppEnv),
		slog.String("app_version", c.AppVersion),
		slog.String("log_level", c.LogLevel),
		slog.Int("port", c.Port),
		slog.String("database_url", "[REDACTED]"),
		slog.Int64("db_max_conns", int64(c.DBMaxConns)),
		slog.Int64("db_min_conns", int64(c.DBMinConns)),
		slog.String("ai_runtime_url", c.AIRuntimeURL),
		slog.String("internal_service_token", "[REDACTED]"),
		slog.Duration("ai_runtime_timeout", c.AIRuntimeTimeout),
		slog.Duration("ai_runtime_test_timeout", c.AIRuntimeTestTimeout),
		slog.Duration("ai_runtime_chat_timeout", c.AIRuntimeChatTimeout),
		slog.Duration("health_check_timeout", c.HealthCheckTimeout),
		slog.String("owner_pin_hash", "[REDACTED]"),
		slog.String("master_key", "[REDACTED]"),
		slog.Duration("session_ttl", c.SessionTTL),
		slog.Bool("cookie_secure", c.CookieSecure),
		slog.Bool("dev_bypass_auth", c.DevBypassAuth),
		slog.String("personality_file", c.PersonalityFile),
	)
}

// Load reads configuration from process environment variables.
func Load() (Config, error) {
	return LoadFromLookup(os.LookupEnv)
}

// LoadFromLookup reads and validates configuration from a lookup function.
func LoadFromLookup(lookup func(string) (string, bool)) (Config, error) {
	get := func(key, fallback string) string {
		if v, ok := lookup(key); ok {
			trimmed := strings.TrimSpace(v)
			if trimmed != "" {
				return trimmed
			}
		}
		return fallback
	}

	require := func(key string) (string, error) {
		v, ok := lookup(key)
		trimmed := strings.TrimSpace(v)
		if !ok || trimmed == "" {
			return "", fmt.Errorf("required environment variable %s is missing or empty", key)
		}
		return trimmed, nil
	}

	dbURL, err := require("DATABASE_URL")
	if err != nil {
		return Config{}, err
	}
	if _, err := url.ParseRequestURI(dbURL); err != nil {
		return Config{}, fmt.Errorf("DATABASE_URL must be a valid URI")
	}

	aiURL, err := require("AI_RUNTIME_URL")
	if err != nil {
		return Config{}, err
	}
	parsedAI, err := url.ParseRequestURI(aiURL)
	if err != nil || (parsedAI.Scheme != "http" && parsedAI.Scheme != "https") || parsedAI.Host == "" {
		return Config{}, fmt.Errorf("AI_RUNTIME_URL must be a valid http(s) URL")
	}

	token, err := require("INTERNAL_SERVICE_TOKEN")
	if err != nil {
		return Config{}, err
	}

	pinHash, err := require("FALA_OWNER_PIN_HASH")
	if err != nil {
		return Config{}, err
	}
	if err := security.ValidateArgon2idHash(pinHash); err != nil {
		return Config{}, fmt.Errorf("FALA_OWNER_PIN_HASH is invalid: %w", err)
	}

	rawMasterKey, err := require("FALA_MASTER_KEY")
	if err != nil {
		return Config{}, err
	}
	masterKey, err := security.DecodeMasterKey(rawMasterKey)
	if err != nil {
		return Config{}, fmt.Errorf("FALA_MASTER_KEY is invalid: %w", err)
	}

	port, err := parsePositiveInt(get("CORE_PORT", "8081"), "CORE_PORT", 1, 65535)
	if err != nil {
		return Config{}, err
	}

	dbMax, err := parsePositiveInt(get("DB_MAX_CONNS", "10"), "DB_MAX_CONNS", 1, 100)
	if err != nil {
		return Config{}, err
	}

	dbMin, err := parsePositiveInt(get("DB_MIN_CONNS", "1"), "DB_MIN_CONNS", 0, dbMax)
	if err != nil {
		return Config{}, err
	}

	aiTimeoutSec, err := parsePositiveInt(get("AI_RUNTIME_TIMEOUT_SECONDS", "5"), "AI_RUNTIME_TIMEOUT_SECONDS", 1, 120)
	if err != nil {
		return Config{}, err
	}

	aiTestTimeoutSec, err := parsePositiveInt(get("AI_RUNTIME_TEST_TIMEOUT_SECONDS", "20"), "AI_RUNTIME_TEST_TIMEOUT_SECONDS", 3, 60)
	if err != nil {
		return Config{}, err
	}

	aiChatTimeoutSec, err := parsePositiveInt(get("AI_RUNTIME_CHAT_TIMEOUT_SECONDS", "65"), "AI_RUNTIME_CHAT_TIMEOUT_SECONDS", 5, 180)
	if err != nil {
		return Config{}, err
	}

	healthTimeoutSec, err := parsePositiveInt(get("HEALTH_CHECK_TIMEOUT_SECONDS", "3"), "HEALTH_CHECK_TIMEOUT_SECONDS", 1, 30)
	if err != nil {
		return Config{}, err
	}

	sessionTTL := defaultSessionTTL
	if rawTTL, ok := lookup("FALA_SESSION_TTL"); ok && strings.TrimSpace(rawTTL) != "" {
		parsedTTL, err := time.ParseDuration(strings.TrimSpace(rawTTL))
		if err != nil || parsedTTL < minSessionTTL || parsedTTL > maxSessionTTL {
			return Config{}, fmt.Errorf("FALA_SESSION_TTL must be a valid Go duration between %s and %s", minSessionTTL, maxSessionTTL)
		}
		sessionTTL = parsedTTL
	}

	falaEnv := strings.ToLower(get("FALA_ENV", get("APP_ENV", "development")))
	switch falaEnv {
	case "development", "staging", "production":
	default:
		return Config{}, fmt.Errorf("FALA_ENV must be one of development, staging, or production")
	}

	cookieSecure := falaEnv != "development"
	if rawSecure, ok := lookup("FALA_COOKIE_SECURE"); ok && strings.TrimSpace(rawSecure) != "" {
		parsedBool, err := strconv.ParseBool(strings.TrimSpace(rawSecure))
		if err != nil {
			return Config{}, fmt.Errorf("FALA_COOKIE_SECURE must be a valid boolean (true or false)")
		}
		cookieSecure = parsedBool
	}

	devBypassAuth := false
	if rawBypass, ok := lookup("FALA_DEV_BYPASS_AUTH"); ok && strings.TrimSpace(rawBypass) != "" {
		parsedBool, err := strconv.ParseBool(strings.TrimSpace(rawBypass))
		if err != nil {
			return Config{}, fmt.Errorf("FALA_DEV_BYPASS_AUTH must be a valid boolean (true or false)")
		}
		devBypassAuth = parsedBool
	}
	if devBypassAuth && (falaEnv != "development" || cookieSecure) {
		return Config{}, fmt.Errorf("FALA_DEV_BYPASS_AUTH=true is strictly forbidden when FALA_ENV=%s or FALA_COOKIE_SECURE=%t", falaEnv, cookieSecure)
	}

	personalityFile := get("FALA_PERSONALITY_FILE", "")

	return Config{
		FalaEnv:              falaEnv,
		AppEnv:               falaEnv,
		AppVersion:           get("APP_VERSION", "0.5.0-dev"),
		LogLevel:             strings.ToLower(get("LOG_LEVEL", "info")),
		Port:                 port,
		DatabaseURL:          dbURL,
		DBMaxConns:           int32(dbMax),
		DBMinConns:           int32(dbMin),
		AIRuntimeURL:         strings.TrimRight(aiURL, "/"),
		InternalServiceToken: token,
		AIRuntimeTimeout:     time.Duration(aiTimeoutSec) * time.Second,
		AIRuntimeTestTimeout: time.Duration(aiTestTimeoutSec) * time.Second,
		AIRuntimeChatTimeout: time.Duration(aiChatTimeoutSec) * time.Second,
		HealthCheckTimeout:   time.Duration(healthTimeoutSec) * time.Second,
		OwnerPINHash:         pinHash,
		MasterKey:            masterKey,
		SessionTTL:           sessionTTL,
		CookieSecure:         cookieSecure,
		DevBypassAuth:        devBypassAuth,
		PersonalityFile:      personalityFile,
	}, nil
}

func parsePositiveInt(raw, name string, minVal, maxVal int) (int, error) {
	v, err := strconv.Atoi(raw)
	if err != nil || v < minVal || v > maxVal {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", name, minVal, maxVal)
	}
	return v, nil
}
