package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"fala/core/internal/airuntime"
)

type stubDB struct {
	err error
}

func (s stubDB) Ping(context.Context) error {
	return s.err
}

type stubAI struct {
	res airuntime.HealthResponse
	err error
}

func (s stubAI) Health(context.Context) (airuntime.HealthResponse, error) {
	return s.res, s.err
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func TestHealthEndpoint(t *testing.T) {
	cases := []struct {
		name           string
		dbErr          error
		aiRes          airuntime.HealthResponse
		aiErr          error
		wantCode       int
		wantStatus     string
		wantPGStatus   string
		wantAIStatus   string
		wantAIErrorTag string
	}{
		{
			name:         "all dependencies healthy",
			aiRes:        airuntime.HealthResponse{Status: "ok", Service: "ai-runtime", Version: "0.1.0-dev"},
			wantCode:     http.StatusOK,
			wantStatus:   "ok",
			wantPGStatus: "ok",
			wantAIStatus: "ok",
		},
		{
			name:         "postgres unreachable",
			dbErr:        errors.New("dial tcp: password=should-not-leak"),
			aiRes:        airuntime.HealthResponse{Status: "ok", Service: "ai-runtime", Version: "0.1.0-dev"},
			wantCode:     http.StatusServiceUnavailable,
			wantStatus:   "degraded",
			wantPGStatus: "error",
			wantAIStatus: "ok",
		},
		{
			name:           "ai runtime unauthorized",
			aiErr:          airuntime.ErrUnauthorized,
			wantCode:       http.StatusServiceUnavailable,
			wantStatus:     "degraded",
			wantPGStatus:   "ok",
			wantAIStatus:   "error",
			wantAIErrorTag: "unauthorized",
		},
		{
			name:           "both unreachable",
			dbErr:          errors.New("connection refused"),
			aiErr:          errors.New("connection refused"),
			wantCode:       http.StatusServiceUnavailable,
			wantStatus:     "degraded",
			wantPGStatus:   "error",
			wantAIStatus:   "error",
			wantAIErrorTag: "unreachable",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := NewHealthHandler("0.1.0-dev", 2*time.Second, stubDB{err: tc.dbErr}, stubAI{res: tc.aiRes, err: tc.aiErr}, discardLogger())
			router := NewRouter(RouterDeps{Health: handler, Log: discardLogger()})

			req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("expected HTTP %d, got %d (body=%s)", tc.wantCode, rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "should-not-leak") {
				t.Fatalf("raw DB error leaked into response body: %s", rec.Body.String())
			}

			var body HealthResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("failed to decode JSON: %v", err)
			}
			if body.Status != tc.wantStatus {
				t.Errorf("expected status %q, got %q", tc.wantStatus, body.Status)
			}
			if body.Service != "fala-core" {
				t.Errorf("expected service fala-core, got %q", body.Service)
			}
			if body.Dependencies.Postgres.Status != tc.wantPGStatus {
				t.Errorf("expected postgres status %q, got %q", tc.wantPGStatus, body.Dependencies.Postgres.Status)
			}
			if body.Dependencies.AIRuntime.Status != tc.wantAIStatus {
				t.Errorf("expected ai_runtime status %q, got %q", tc.wantAIStatus, body.Dependencies.AIRuntime.Status)
			}
			if tc.wantAIErrorTag != "" && body.Dependencies.AIRuntime.Error != tc.wantAIErrorTag {
				t.Errorf("expected ai_runtime error %q, got %q", tc.wantAIErrorTag, body.Dependencies.AIRuntime.Error)
			}
		})
	}
}

func TestOutOfScopeRoutesReturn404(t *testing.T) {
	handler := NewHealthHandler("0.1.0-dev", 2*time.Second, stubDB{}, stubAI{}, discardLogger())
	router := NewRouter(RouterDeps{Health: handler, Log: discardLogger()})

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/tools"},
		{http.MethodPost, "/api/v1/agents"},
		{http.MethodGet, "/internal/v1/health"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("expected 404 for %s %s in Wave 1, got %d", tc.method, tc.path, rec.Code)
		}
	}
}
