package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"fala/core/internal/airuntime"
	"fala/core/internal/config"
	"fala/core/internal/httpapi"
	"fala/core/internal/logger"
	"fala/core/internal/personality"
	"fala/core/internal/prompt"
	"fala/core/internal/security"
	"fala/core/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("fatal startup error", "error", err.Error())
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	log := logger.New(cfg.LogLevel)
	log.Info("starting fala-core", "config", cfg)

	cipher, err := security.NewCipher(cfg.MasterKey)
	if err != nil {
		return fmt.Errorf("initialize provider key cipher: %w", err)
	}

	personalityLoader, err := personality.LoadFromFile(cfg.PersonalityFile)
	if err != nil {
		return fmt.Errorf("load personality specification: %w", err)
	}
	pStatus := personalityLoader.Status()
	log.Info("personality specification loader initialized",
		"loaded", pStatus.Loaded,
		"version_or_hash", pStatus.VersionOrHash,
	)

	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("parse database pool config")
	}
	poolCfg.MaxConns = cfg.DBMaxConns
	poolCfg.MinConns = cfg.DBMinConns
	poolCfg.MaxConnLifetime = 30 * time.Minute
	poolCfg.MaxConnIdleTime = 5 * time.Minute

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return fmt.Errorf("create database pool")
	}
	defer pool.Close()

	st := store.NewPostgresStore(pool)
	seedCtx, seedCancel := context.WithTimeout(ctx, 5*time.Second)
	if seedErr := st.EnsureWave2ADefaults(seedCtx, time.Now().UTC()); seedErr != nil {
		log.Warn("wave 2a default seed skipped (will retry lazily once migrations are applied)", "error", seedErr.Error())
	}
	seedCancel()
	auditWriter := httpapi.NewAuditWriter(st, log)

	aiClient := airuntime.NewClient(cfg.AIRuntimeURL, cfg.InternalServiceToken, cfg.AIRuntimeTimeout).
		WithTimeouts(cfg.AIRuntimeTestTimeout, cfg.AIRuntimeChatTimeout)
	memoryProvider := prompt.NewFTSMemoryContextProvider(st)
	promptAssembler := prompt.NewAssembler(personalityLoader, memoryProvider).
		WithPersonalityStore(st).
		WithCompanionStore(st)

	healthHandler := httpapi.NewHealthHandler(cfg.AppVersion, cfg.HealthCheckTimeout, pool, aiClient, log)
	authHandler := httpapi.NewAuthHandler(st, auditWriter, cfg.OwnerPINHash, cfg.SessionTTL, cfg.CookieSecure, log).
		WithDevBypassAuth(cfg.DevBypassAuth)
	if cfg.DevBypassAuth {
		log.Warn("AUTH_DEV_BYPASS_ENABLED: FALA_DEV_BYPASS_AUTH=true is active in development mode; NEVER enable in staging or production",
			"fala_env", cfg.FalaEnv,
			"cookie_secure", cfg.CookieSecure,
		)
	}
	providerHandler := httpapi.NewProviderHandler(st, cipher, aiClient, auditWriter, log)
	conversationHandler := httpapi.NewConversationHandler(st, cipher, aiClient, promptAssembler, auditWriter, log)
	memoryHandler := httpapi.NewMemoryHandler(st, auditWriter, log)
	personalityHandler := httpapi.NewPersonalityHandler(st, personalityLoader, auditWriter, log)
	companionHandler := httpapi.NewCompanionHandler(st, personalityLoader, auditWriter, log)
	controlPlaneHandler := httpapi.NewControlPlaneHandler(st, personalityLoader, auditWriter, log)
	aiModulesHandler := httpapi.NewAIModulesHandler(st, personalityLoader, promptAssembler, aiClient, aiClient, cfg.HealthCheckTimeout, log)
	overviewHandler := httpapi.NewOverviewHandler(st, personalityLoader, pool, aiClient, auditWriter, cfg.HealthCheckTimeout, log)
	settingsHandler := httpapi.NewSettingsHandler(st, personalityLoader, auditWriter, log)
	auditHandler := httpapi.NewAuditHandler(st, log)

	router := httpapi.NewRouter(httpapi.RouterDeps{
		Health:        healthHandler,
		Auth:          authHandler,
		Providers:     providerHandler,
		Conversations: conversationHandler,
		Memories:      memoryHandler,
		Personality:   personalityHandler,
		Companion:     companionHandler,
		ControlPlane:  controlPlaneHandler,
		AIModules:     aiModulesHandler,
		Overview:      overviewHandler,
		Settings:      settingsHandler,
		Audit:         auditHandler,
		Log:           log,
	})

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("http server listening", "addr", srv.Addr)
		if serveErr := srv.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
		close(errCh)
	}()

	select {
	case serveErr := <-errCh:
		return serveErr
	case <-ctx.Done():
		log.Info("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
