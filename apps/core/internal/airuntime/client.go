package airuntime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// InternalTokenHeader carries the shared service-to-service secret.
	InternalTokenHeader = "X-Internal-Service-Token"

	maxHealthBodyBytes = 16 * 1024
	maxTestBodyBytes   = 32 * 1024
	maxChatBodyBytes   = 1024 * 1024

	defaultTestTimeout     = 20 * time.Second
	defaultChatTimeout     = 65 * time.Second
	defaultBreakerFailures = 5
	defaultBreakerCooldown = 30 * time.Second
)

var (
	// ErrUnauthorized indicates the AI runtime rejected the internal token (401/403).
	ErrUnauthorized = errors.New("ai-runtime rejected internal service token")
	// ErrUnexpectedStatus indicates a non-200 HTTP response other than 401/403.
	ErrUnexpectedStatus = errors.New("ai-runtime returned unexpected status")
	// ErrInvalidResponse indicates malformed or unhealthy JSON payload.
	ErrInvalidResponse = errors.New("ai-runtime returned invalid payload")
	// ErrTimeout indicates an AI runtime request or upstream completion timed out.
	ErrTimeout = errors.New("ai-runtime request timed out")
	// ErrUpstream indicates the AI runtime reported an upstream provider failure.
	ErrUpstream = errors.New("ai-runtime upstream provider failure")
	// ErrCircuitOpen indicates the circuit breaker is open due to repeated AI runtime failures.
	ErrCircuitOpen = errors.New("ai-runtime circuit breaker is open")
)

// HealthResponse matches GET /internal/v1/health from WAVE1_TECHNICAL_BLUEPRINT.md.
type HealthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
	Version string `json:"version"`
}

// ProviderConfig carries transient provider credentials for a single internal request.
type ProviderConfig struct {
	AdapterType string `json:"adapter_type"`
	BaseURL     string `json:"base_url"`
	APIKey      string `json:"api_key"`
	Model       string `json:"model"`
}

// ProviderTestRequest matches POST /internal/v1/providers/test.
type ProviderTestRequest struct {
	AdapterType string `json:"adapter_type"`
	BaseURL     string `json:"base_url"`
	APIKey      string `json:"api_key"`
	Model       string `json:"model"`
}

// ProviderTestResponse matches POST /internal/v1/providers/test response.
type ProviderTestResponse struct {
	OK        bool    `json:"ok"`
	LatencyMS int     `json:"latency_ms"`
	Error     *string `json:"error"`
}

// ChatMessage represents a single turn in the Core -> AI Runtime contract.
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatCompleteRequest matches POST /internal/v1/chat/complete.
type ChatCompleteRequest struct {
	SystemPrompt             string         `json:"system_prompt"`
	Messages                 []ChatMessage  `json:"messages"`
	Provider                 ProviderConfig `json:"provider"`
	ExtractMemoryCandidates  bool           `json:"extract_memory_candidates"`
	DetectEvolutionProposals bool           `json:"detect_evolution_proposals,omitempty"`
	Temperature              *float64       `json:"temperature,omitempty"`
	MaxTokens                *int           `json:"max_tokens,omitempty"`
	AllowedExpressions       []string       `json:"allowed_expressions,omitempty"`
}

// UsageInfo holds normalized token counts returned by the AI Runtime.
type UsageInfo struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// MemoryCandidate matches a validated candidate returned by the AI Runtime.
type MemoryCandidate struct {
	Category   string  `json:"category"`
	Content    string  `json:"content"`
	Confidence float64 `json:"confidence"`
}

// EvolutionProposal matches a bounded non-core Layer 6 proposal returned by the AI Runtime.
type EvolutionProposal struct {
	TargetLayer    string `json:"target_layer"`
	ProposedChange string `json:"proposed_change"`
	Rationale      string `json:"rationale"`
}

// ChatCompleteResponse matches POST /internal/v1/chat/complete response.
type ChatCompleteResponse struct {
	Reply              string              `json:"reply"`
	Usage              UsageInfo           `json:"usage"`
	LatencyMS          int                 `json:"latency_ms"`
	MemoryCandidates   []MemoryCandidate   `json:"memory_candidates"`
	EvolutionProposals []EvolutionProposal `json:"evolution_proposals,omitempty"`
	Expression         *string             `json:"expression"`
}

type breakerState int

const (
	breakerClosed breakerState = iota
	breakerOpen
	breakerHalfOpen
)

// circuitBreaker prevents cascading failures when fala-ai-runtime is down (D-024).
type circuitBreaker struct {
	mu               sync.Mutex
	state            breakerState
	failures         int
	maxFailures      int
	cooldown         time.Duration
	openUntil        time.Time
	halfOpenInFlight bool
	now              func() time.Time
}

func newCircuitBreaker(maxFailures int, cooldown time.Duration, clock func() time.Time) *circuitBreaker {
	if maxFailures < 1 {
		maxFailures = defaultBreakerFailures
	}
	if cooldown <= 0 {
		cooldown = defaultBreakerCooldown
	}
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	return &circuitBreaker{
		state:       breakerClosed,
		maxFailures: maxFailures,
		cooldown:    cooldown,
		now:         clock,
	}
}

func (b *circuitBreaker) allow() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	switch b.state {
	case breakerClosed:
		return nil
	case breakerOpen:
		if !b.now().Before(b.openUntil) {
			b.state = breakerHalfOpen
			b.halfOpenInFlight = true
			return nil
		}
		return ErrCircuitOpen
	case breakerHalfOpen:
		if b.halfOpenInFlight {
			return ErrCircuitOpen
		}
		b.halfOpenInFlight = true
		return nil
	default:
		return nil
	}
}

func (b *circuitBreaker) recordSuccess() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.state = breakerClosed
	b.failures = 0
	b.halfOpenInFlight = false
}

func (b *circuitBreaker) recordFailure() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures++
	if b.state == breakerHalfOpen || b.failures >= b.maxFailures {
		b.state = breakerOpen
		b.openUntil = b.now().Add(b.cooldown)
		b.halfOpenInFlight = false
	}
}

// Client calls the internal Python AI Runtime over Internal REST.
type Client struct {
	baseURL       string
	token         string
	healthTimeout time.Duration
	testTimeout   time.Duration
	chatTimeout   time.Duration
	httpClient    *http.Client
	breaker       *circuitBreaker
}

// NewClient constructs a bounded-timeout internal HTTP client with a default circuit breaker.
func NewClient(baseURL, token string, healthTimeout time.Duration) *Client {
	if healthTimeout <= 0 {
		healthTimeout = 5 * time.Second
	}
	return &Client{
		baseURL:       strings.TrimRight(baseURL, "/"),
		token:         token,
		healthTimeout: healthTimeout,
		testTimeout:   defaultTestTimeout,
		chatTimeout:   defaultChatTimeout,
		httpClient:    &http.Client{},
		breaker:       newCircuitBreaker(defaultBreakerFailures, defaultBreakerCooldown, nil),
	}
}

// WithTimeouts configures dedicated timeouts for provider test and chat completion calls.
func (c *Client) WithTimeouts(testTimeout, chatTimeout time.Duration) *Client {
	if testTimeout > 0 {
		c.testTimeout = testTimeout
	}
	if chatTimeout > 0 {
		c.chatTimeout = chatTimeout
	}
	return c
}

// WithCircuitBreaker overrides circuit breaker parameters (useful for deterministic tests).
func (c *Client) WithCircuitBreaker(maxFailures int, cooldown time.Duration, clock func() time.Time) *Client {
	c.breaker = newCircuitBreaker(maxFailures, cooldown, clock)
	return c
}

// BreakerState returns the current circuit breaker state ("closed", "open", or "half_open").
func (c *Client) BreakerState() string {
	if c == nil || c.breaker == nil {
		return "closed"
	}
	c.breaker.mu.Lock()
	defer c.breaker.mu.Unlock()
	switch c.breaker.state {
	case breakerOpen:
		if !c.breaker.now().Before(c.breaker.openUntil) {
			return "half_open"
		}
		return "open"
	case breakerHalfOpen:
		return "half_open"
	default:
		return "closed"
	}
}

// Health queries GET /internal/v1/health with X-Internal-Service-Token.
func (c *Client) Health(ctx context.Context) (HealthResponse, error) {
	reqCtx, cancel := context.WithTimeout(ctx, c.healthTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, c.baseURL+"/internal/v1/health", nil)
	if err != nil {
		return HealthResponse{}, fmt.Errorf("build health request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set(InternalTokenHeader, c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if isTimeoutErr(reqCtx, err) {
			return HealthResponse{}, ErrTimeout
		}
		return HealthResponse{}, fmt.Errorf("call ai-runtime health: unreachable")
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return HealthResponse{}, fmt.Errorf("%w (http %d)", ErrUnauthorized, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return HealthResponse{}, fmt.Errorf("%w (http %d)", ErrUnexpectedStatus, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxHealthBodyBytes))
	if err != nil {
		return HealthResponse{}, fmt.Errorf("read ai-runtime response")
	}

	var payload HealthResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return HealthResponse{}, fmt.Errorf("%w: invalid json", ErrInvalidResponse)
	}
	if payload.Status != "ok" || payload.Service == "" {
		return payload, ErrInvalidResponse
	}
	return payload, nil
}

// TestProvider calls POST /internal/v1/providers/test with circuit breaker protection.
func (c *Client) TestProvider(ctx context.Context, payload ProviderTestRequest) (ProviderTestResponse, error) {
	if err := c.breaker.allow(); err != nil {
		return ProviderTestResponse{}, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, c.testTimeout)
	defer cancel()

	body, statusCode, err := c.postJSON(reqCtx, "/internal/v1/providers/test", payload, maxTestBodyBytes)
	if err != nil {
		c.breaker.recordFailure()
		return ProviderTestResponse{}, sanitizeClientError(err, c.token, payload.APIKey)
	}

	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		return ProviderTestResponse{}, fmt.Errorf("%w (http %d)", ErrUnauthorized, statusCode)
	}
	if statusCode >= 500 {
		c.breaker.recordFailure()
		if statusCode == http.StatusGatewayTimeout {
			return ProviderTestResponse{}, ErrTimeout
		}
		return ProviderTestResponse{}, fmt.Errorf("%w (http %d)", ErrUnexpectedStatus, statusCode)
	}
	if statusCode != http.StatusOK {
		return ProviderTestResponse{}, fmt.Errorf("%w (http %d)", ErrUnexpectedStatus, statusCode)
	}

	var result ProviderTestResponse
	if err := json.Unmarshal(body, &result); err != nil {
		c.breaker.recordFailure()
		return ProviderTestResponse{}, fmt.Errorf("%w: invalid provider test payload", ErrInvalidResponse)
	}
	c.breaker.recordSuccess()

	if result.Error != nil {
		scrubbed := scrubString(*result.Error, c.token, payload.APIKey)
		result.Error = &scrubbed
	}
	return result, nil
}

// CompleteChat calls POST /internal/v1/chat/complete with circuit breaker protection.
func (c *Client) CompleteChat(ctx context.Context, payload ChatCompleteRequest) (ChatCompleteResponse, error) {
	if err := c.breaker.allow(); err != nil {
		return ChatCompleteResponse{}, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, c.chatTimeout)
	defer cancel()

	body, statusCode, err := c.postJSON(reqCtx, "/internal/v1/chat/complete", payload, maxChatBodyBytes)
	if err != nil {
		c.breaker.recordFailure()
		return ChatCompleteResponse{}, sanitizeClientError(err, c.token, payload.Provider.APIKey)
	}

	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		return ChatCompleteResponse{}, fmt.Errorf("%w (http %d)", ErrUnauthorized, statusCode)
	}
	if statusCode == http.StatusGatewayTimeout {
		// Upstream LLM timed out while AI Runtime itself responded cleanly.
		c.breaker.recordSuccess()
		return ChatCompleteResponse{}, ErrTimeout
	}
	if statusCode == http.StatusBadGateway {
		// Upstream AI provider returned an error; AI Runtime is healthy.
		c.breaker.recordSuccess()
		detail := extractSanitizedDetail(body, c.token, payload.Provider.APIKey)
		if detail != "" {
			return ChatCompleteResponse{}, fmt.Errorf("%w: %s", ErrUpstream, detail)
		}
		return ChatCompleteResponse{}, ErrUpstream
	}
	if statusCode >= 500 {
		c.breaker.recordFailure()
		return ChatCompleteResponse{}, fmt.Errorf("%w (http %d)", ErrUnexpectedStatus, statusCode)
	}
	if statusCode != http.StatusOK {
		return ChatCompleteResponse{}, fmt.Errorf("%w (http %d)", ErrUnexpectedStatus, statusCode)
	}

	var result ChatCompleteResponse
	if err := json.Unmarshal(body, &result); err != nil {
		c.breaker.recordFailure()
		return ChatCompleteResponse{}, fmt.Errorf("%w: invalid chat completion payload", ErrInvalidResponse)
	}
	c.breaker.recordSuccess()
	return result, nil
}

func (c *Client) postJSON(ctx context.Context, path string, payload any, maxBytes int64) ([]byte, int, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, fmt.Errorf("encode internal request")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(encoded))
	if err != nil {
		return nil, 0, fmt.Errorf("build internal request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set(InternalTokenHeader, c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if isTimeoutErr(ctx, err) {
			return nil, 0, ErrTimeout
		}
		return nil, 0, fmt.Errorf("ai-runtime unreachable")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		if isTimeoutErr(ctx, err) {
			return nil, resp.StatusCode, ErrTimeout
		}
		return nil, resp.StatusCode, fmt.Errorf("read ai-runtime response")
	}
	return body, resp.StatusCode, nil
}

func isTimeoutErr(ctx context.Context, err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func extractSanitizedDetail(body []byte, secrets ...string) string {
	var parsed struct {
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || strings.TrimSpace(parsed.Detail) == "" {
		return ""
	}
	return scrubString(parsed.Detail, secrets...)
}

func sanitizeClientError(err error, secrets ...string) error {
	if errors.Is(err, ErrTimeout) {
		return ErrTimeout
	}
	return errors.New(scrubString(err.Error(), secrets...))
}

func scrubString(s string, secrets ...string) string {
	out := strings.TrimSpace(s)
	for _, secret := range secrets {
		if secret != "" {
			out = strings.ReplaceAll(out, secret, "[REDACTED]")
		}
	}
	if len(out) > 240 {
		out = out[:237] + "..."
	}
	return out
}
