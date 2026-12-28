package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// RouterDeps groups handlers required by the Chi router.
type RouterDeps struct {
	Health        *HealthHandler
	Auth          *AuthHandler
	Providers     *ProviderHandler
	Conversations *ConversationHandler
	Memories      *MemoryHandler
	Personality   *PersonalityHandler
	Companion     *CompanionHandler
	ControlPlane  *ControlPlaneHandler
	AIModules     *AIModulesHandler
	Overview      *OverviewHandler
	Settings      *SettingsHandler
	Audit         *AuditHandler
	Log           *slog.Logger
}

// NewRouter builds the Chi router with strict auth boundaries.
// Public routes: GET /api/v1/health, GET /api/v1/auth/status, POST /api/v1/auth/unlock.
// All other /api/v1/* routes require an active, unrevoked Owner session cookie (unless FALA_DEV_BYPASS_AUTH=true in development).
func NewRouter(deps RouterDeps) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(requestLogger(deps.Log))

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", deps.Health.ServeHTTP)

		if deps.Auth != nil {
			r.Get("/auth/status", deps.Auth.Status)
			r.With(SameOriginGuard).Post("/auth/unlock", deps.Auth.Unlock)

			r.Group(func(r chi.Router) {
				r.Use(deps.Auth.RequireAuth)
				r.Use(SameOriginGuard)

				r.Post("/auth/lock", deps.Auth.Lock)
				r.Post("/auth/revoke-all", deps.Auth.RevokeAll)

				if deps.Providers != nil {
					r.Get("/providers", deps.Providers.List)
					r.Post("/providers", deps.Providers.Create)
					r.Patch("/providers/{id}", deps.Providers.Update)
					r.Delete("/providers/{id}", deps.Providers.Delete)
					r.Post("/providers/{id}/test", deps.Providers.Test)
				}

				if deps.Conversations != nil {
					r.Get("/conversations", deps.Conversations.List)
					r.Post("/conversations", deps.Conversations.Create)
					r.Patch("/conversations/{id}", deps.Conversations.Update)
					r.Delete("/conversations/{id}", deps.Conversations.Delete)
					r.Get("/conversations/{id}/messages", deps.Conversations.ListMessages)
					r.Post("/conversations/{id}/messages", deps.Conversations.SendMessage)
				}

				if deps.Memories != nil {
					r.Get("/memories", deps.Memories.List)
					r.Post("/memories", deps.Memories.Create)
					r.Patch("/memories/{id}", deps.Memories.Update)
					r.Delete("/memories/{id}", deps.Memories.Delete)
					r.Post("/memories/{id}/approve", deps.Memories.Approve)
					r.Post("/memories/{id}/reject", deps.Memories.Reject)
				}

				if deps.Personality != nil {
					r.Get("/personality/versions", deps.Personality.List)
					r.Post("/personality/versions", deps.Personality.Create)
					r.Post("/personality/versions/{id}/activate", deps.Personality.Activate)
					r.Get("/personality/versions/{id}/export", deps.Personality.Export)
					r.Post("/personality/seed-cbs-baseline", deps.Personality.SeedCBSBaseline)
					r.Get("/personality/relationship", deps.Personality.GetRelationship)
					r.Patch("/personality/relationship", deps.Personality.PatchRelationship)
					r.Get("/personality/evolutions", deps.Personality.ListEvolutions)
					r.Post("/personality/evolutions", deps.Personality.CreateEvolution)
					r.Post("/personality/evolutions/{id}/approve", deps.Personality.ApproveEvolution)
					r.Post("/personality/evolutions/{id}/reject", deps.Personality.RejectEvolution)
				}

				if deps.Companion != nil {
					r.Get("/companion/activities", deps.Companion.ListActivities)
					r.Post("/companion/activities", deps.Companion.CreateActivity)
					r.Patch("/companion/activities/{id}", deps.Companion.UpdateActivity)
					r.Delete("/companion/activities/{id}", deps.Companion.DeleteActivity)
					r.Get("/companion/context-events", deps.Companion.ListContextEvents)
					r.Post("/companion/context-events", deps.Companion.CreateContextEvent)
					r.Get("/companion/initiative/policy", deps.Companion.GetInitiativePolicy)
					r.Patch("/companion/initiative/policy", deps.Companion.PatchInitiativePolicy)
					r.Get("/companion/initiative/events", deps.Companion.ListInitiativeEvents)
					r.Post("/companion/initiative/evaluate", deps.Companion.EvaluateInitiative)
				}

				if deps.ControlPlane != nil {
					r.Get("/agents", deps.ControlPlane.ListAgents)
					r.Post("/agents", deps.ControlPlane.CreateAgent)
					r.Patch("/agents/{id}", deps.ControlPlane.UpdateAgent)
					r.Delete("/agents/{id}", deps.ControlPlane.DeleteAgent)
					r.Post("/agents/{id}/state", deps.ControlPlane.TransitionAgentState)

					r.Get("/tasks", deps.ControlPlane.ListTasks)
					r.Post("/tasks", deps.ControlPlane.CreateTask)
					r.Patch("/tasks/{id}", deps.ControlPlane.UpdateTask)
					r.Post("/tasks/{id}/retry", deps.ControlPlane.RetryTask)
					r.Post("/tasks/{id}/cancel", deps.ControlPlane.CancelTask)

					r.Get("/tools", deps.ControlPlane.ListTools)
					r.Post("/tools", deps.ControlPlane.CreateTool)
					r.Patch("/tools/{id}", deps.ControlPlane.UpdateTool)
					r.Post("/tools/{id}/revoke", deps.ControlPlane.RevokeTool)

					r.Get("/platforms", deps.ControlPlane.ListPlatforms)
					r.Patch("/platforms/{id}", deps.ControlPlane.UpdatePlatform)

					r.Get("/approvals", deps.ControlPlane.ListApprovals)
					r.Post("/approvals", deps.ControlPlane.CreateApproval)
					r.Post("/approvals/{id}/approve", deps.ControlPlane.ApproveRequest)
					r.Post("/approvals/{id}/deny", deps.ControlPlane.DenyRequest)
				}

				if deps.AIModules != nil {
					r.Get("/ai/modules", deps.AIModules.ListModules)
					r.Post("/ai/prompt-preview", deps.AIModules.PromptPreview)
				}

				if deps.Overview != nil {
					r.Get("/overview", deps.Overview.Get)
					r.Post("/system/emergency-stop", deps.Overview.EmergencyStop)
				}

				if deps.Settings != nil {
					r.Get("/settings", deps.Settings.Get)
					r.Patch("/settings", deps.Settings.Patch)
				}

				if deps.Audit != nil {
					r.Get("/audit-logs", deps.Audit.List)
				}
			})
		}
	})

	return r
}

func requestLogger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)

			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}

			// Never log request headers, cookies, query tokens, or bodies.
			log.InfoContext(r.Context(), "http request",
				"request_id", middleware.GetReqID(r.Context()),
				"method", r.Method,
				"path", r.URL.Path,
				"status", status,
				"duration_ms", time.Since(start).Milliseconds(),
			)
		})
	}
}
