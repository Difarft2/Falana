package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"fala/core/internal/airuntime"
)

// DatabaseChecker abstracts PostgreSQL connectivity checks.
type DatabaseChecker interface {
	Ping(ctx context.Context) error
}

// AIRuntimeChecker abstracts the internal AI Runtime health probe.
type AIRuntimeChecker interface {
	Health(ctx context.Context) (airuntime.HealthResponse, error)
}

// DependencyStatus summarizes a single downstream dependency check.
type DependencyStatus struct {
	Status    string `json:"status"`
	LatencyMS int64  `json:"latency_ms"`
	Service   string `json:"service,omitempty"`
	Version   string `json:"version,omitempty"`
	Error     string `json:"error,omitempty"`
}

// HealthResponse is the payload returned by GET /api/v1/health.
type HealthResponse struct {
	Status       string `json:"status"`
	Service      string `json:"service"`
	Version      string `json:"version"`
	Timestamp    string `json:"timestamp"`
	Dependencies struct {
		Postgres  DependencyStatus `json:"postgres"`
		AIRuntime DependencyStatus `json:"ai_runtime"`
	} `json:"dependencies"`
}

// HealthHandler handles GET /api/v1/health.
type HealthHandler struct {
	version string
	timeout time.Duration
	db      DatabaseChecker
	ai      AIRuntimeChecker
	log     *slog.Logger
}

// NewHealthHandler constructs a HealthHandler.
func NewHealthHandler(
	version string,
	timeout time.Duration,
	db DatabaseChecker,
	ai AIRuntimeChecker,
	log *slog.Logger,
) *HealthHandler {
	return &HealthHandler{
		version: version,
		timeout: timeout,
		db:      db,
		ai:      ai,
		log:     log,
	}
}

// ServeHTTP probes PostgreSQL and Python AI Runtime concurrently and returns
// HTTP 200 when both are healthy, or HTTP 503 when either is degraded.
func (h *HealthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()

	var (
		wg       sync.WaitGroup
		pgStatus DependencyStatus
		aiStatus DependencyStatus
	)

	wg.Add(2)

	go func() {
		defer wg.Done()
		start := time.Now()
		err := h.db.Ping(ctx)
		pgStatus.LatencyMS = time.Since(start).Milliseconds()
		if err != nil {
			pgStatus.Status = "error"
			pgStatus.Error = "unreachable"
			h.log.WarnContext(ctx, "postgres health check failed", "error_kind", "ping_failed")
			return
		}
		pgStatus.Status = "ok"
	}()

	go func() {
		defer wg.Done()
		start := time.Now()
		res, err := h.ai.Health(ctx)
		aiStatus.LatencyMS = time.Since(start).Milliseconds()
		if err != nil {
			aiStatus.Status = "error"
			aiStatus.Error = classifyAIError(err)
			h.log.WarnContext(ctx, "ai-runtime health check failed", "error_kind", aiStatus.Error)
			return
		}
		aiStatus.Status = "ok"
		aiStatus.Service = res.Service
		aiStatus.Version = res.Version
	}()

	wg.Wait()

	payload := HealthResponse{
		Status:    "ok",
		Service:   "fala-core",
		Version:   h.version,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
	payload.Dependencies.Postgres = pgStatus
	payload.Dependencies.AIRuntime = aiStatus

	code := http.StatusOK
	if pgStatus.Status != "ok" || aiStatus.Status != "ok" {
		payload.Status = "degraded"
		code = http.StatusServiceUnavailable
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}

func classifyAIError(err error) string {
	switch {
	case errors.Is(err, airuntime.ErrUnauthorized):
		return "unauthorized"
	case errors.Is(err, airuntime.ErrUnexpectedStatus):
		return "unexpected_status"
	case errors.Is(err, airuntime.ErrInvalidResponse):
		return "invalid_response"
	default:
		return "unreachable"
	}
}
