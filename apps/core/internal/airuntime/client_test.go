package airuntime

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientHealthSuccess(t *testing.T) {
	const expectedToken = "secret-phase1-token"
	var gotHeader string
	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get(InternalTokenHeader)
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"ai-runtime","version":"0.1.0-dev"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, expectedToken, 2*time.Second)
	res, err := client.Health(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if gotPath != "/internal/v1/health" {
		t.Errorf("expected path /internal/v1/health, got %q", gotPath)
	}
	if gotHeader != expectedToken {
		t.Errorf("expected header token to match")
	}
	if res.Status != "ok" || res.Service != "ai-runtime" || res.Version != "0.1.0-dev" {
		t.Errorf("unexpected response: %+v", res)
	}
}

func TestClientHealthUnauthorizedDoesNotLeakToken(t *testing.T) {
	const secret = "never-print-this-token-123"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, secret, 2*time.Second)
	_, err := client.Health(context.Background())
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("secret leaked in error message: %v", err)
	}
}

func TestClientHealthInvalidPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`not-json`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tok", 2*time.Second)
	if _, err := client.Health(context.Background()); !errors.Is(err, ErrInvalidResponse) {
		t.Fatalf("expected ErrInvalidResponse, got %v", err)
	}
}

func TestClientHealthServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tok", 2*time.Second)
	if _, err := client.Health(context.Background()); !errors.Is(err, ErrUnexpectedStatus) {
		t.Fatalf("expected ErrUnexpectedStatus, got %v", err)
	}
}

func TestClientTestProviderAndCompleteChatSuccess(t *testing.T) {
	const token = "internal-tok-phase3"
	const apiKey = "sk-provider-secret-5555"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(InternalTokenHeader) != token {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/internal/v1/providers/test":
			var req ProviderTestRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if req.APIKey != apiKey {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"ok":true,"latency_ms":42,"error":null}`))
		case "/internal/v1/chat/complete":
			var req ChatCompleteRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if req.Provider.APIKey != apiKey || req.ExtractMemoryCandidates {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"reply":"Halo Owner","usage":{"prompt_tokens":10,"completion_tokens":3,"total_tokens":13},"latency_ms":120,"memory_candidates":[]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, token, 2*time.Second)

	probe, err := client.TestProvider(context.Background(), ProviderTestRequest{
		AdapterType: "openai_compatible",
		BaseURL:     "https://api.example.com/v1",
		APIKey:      apiKey,
		Model:       "gpt-4o-mini",
	})
	if err != nil || !probe.OK || probe.LatencyMS != 42 {
		t.Fatalf("unexpected TestProvider result: %+v err=%v", probe, err)
	}

	chatRes, err := client.CompleteChat(context.Background(), ChatCompleteRequest{
		SystemPrompt: "Neutral",
		Messages:     []ChatMessage{{Role: "owner", Content: "Halo"}},
		Provider: ProviderConfig{
			AdapterType: "openai_compatible",
			BaseURL:     "https://api.example.com/v1",
			APIKey:      apiKey,
			Model:       "gpt-4o-mini",
		},
		ExtractMemoryCandidates: false,
	})
	if err != nil {
		t.Fatalf("expected CompleteChat success, got %v", err)
	}
	if chatRes.Reply != "Halo Owner" || chatRes.Usage.TotalTokens != 13 || chatRes.LatencyMS != 120 {
		t.Fatalf("unexpected CompleteChat response: %+v", chatRes)
	}
}

func TestClientCircuitBreakerOpensAndRecovers(t *testing.T) {
	var hits atomic.Int32
	var shouldFail atomic.Bool
	shouldFail.Store(true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if shouldFail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"latency_ms":10,"error":null}`))
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	client := NewClient(srv.URL, "tok", time.Second).
		WithCircuitBreaker(2, 30*time.Second, func() time.Time { return now })

	req := ProviderTestRequest{
		AdapterType: "openai_compatible",
		BaseURL:     "https://api.example.com/v1",
		APIKey:      "sk-breaker-key-1234",
		Model:       "gpt-4o-mini",
	}

	// 2 consecutive 500s open the breaker
	if _, err := client.TestProvider(context.Background(), req); !errors.Is(err, ErrUnexpectedStatus) {
		t.Fatalf("call 1: expected ErrUnexpectedStatus, got %v", err)
	}
	if _, err := client.TestProvider(context.Background(), req); !errors.Is(err, ErrUnexpectedStatus) {
		t.Fatalf("call 2: expected ErrUnexpectedStatus, got %v", err)
	}

	// Call 3 fails fast without hitting server
	if _, err := client.TestProvider(context.Background(), req); !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("call 3: expected ErrCircuitOpen, got %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("expected 2 server hits while breaker open, got %d", hits.Load())
	}

	// Advance clock past cooldown -> half-open probe succeeds and closes breaker
	now = now.Add(31 * time.Second)
	shouldFail.Store(false)

	res, err := client.TestProvider(context.Background(), req)
	if err != nil || !res.OK {
		t.Fatalf("expected recovery after cooldown, got res=%+v err=%v", res, err)
	}
	if hits.Load() != 3 {
		t.Fatalf("expected 3 total hits after recovery, got %d", hits.Load())
	}
}

func TestClientUpstreamErrorScrubsSecrets(t *testing.T) {
	const token = "internal-secret-tok-999"
	const apiKey = "sk-provider-secret-999"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"detail":"upstream failed for ` + apiKey + ` and ` + token + `"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, token, time.Second)
	_, err := client.CompleteChat(context.Background(), ChatCompleteRequest{
		Messages: []ChatMessage{{Role: "owner", Content: "hi"}},
		Provider: ProviderConfig{
			AdapterType: "openai_compatible",
			BaseURL:     "https://api.example.com/v1",
			APIKey:      apiKey,
			Model:       "gpt-4o-mini",
		},
	})
	if !errors.Is(err, ErrUpstream) {
		t.Fatalf("expected ErrUpstream, got %v", err)
	}
	if strings.Contains(err.Error(), apiKey) || strings.Contains(err.Error(), token) {
		t.Fatalf("secret leaked in upstream error: %v", err)
	}
}
