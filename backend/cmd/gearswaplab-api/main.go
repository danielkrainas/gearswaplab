// Command gearswaplab-api serves the Gearswap Lab HTTP API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/danielkrainas/gearswaplab/backend/internal/auth"
	"github.com/danielkrainas/gearswaplab/backend/internal/config"
	"github.com/danielkrainas/gearswaplab/backend/internal/database"
	"github.com/danielkrainas/gearswaplab/backend/internal/frameworks"
	"github.com/danielkrainas/gearswaplab/backend/internal/gearsets"
	"github.com/danielkrainas/gearswaplab/backend/internal/handlers"
	"github.com/danielkrainas/gearswaplab/backend/internal/projects"
	"github.com/danielkrainas/gearswaplab/backend/internal/server"
	"github.com/danielkrainas/gearswaplab/backend/internal/store"
	"github.com/danielkrainas/gearswaplab/backend/internal/store/postgres"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := newLogger(cfg)
	slog.SetDefault(logger)

	if cfg.EnvFile != "" {
		// Where the configuration came from, said once at startup: a value
		// that is not what someone expected is usually a file they forgot was
		// there.
		logger.Info("read configuration file", "path", cfg.EnvFile)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer pool.Close()

	dataStore := postgres.New(pool)

	authService, err := newAuthService(cfg, logger, dataStore)
	if err != nil {
		return err
	}

	projectService, err := projects.NewService(dataStore, frameworks.Default())
	if err != nil {
		return err
	}

	gearsetService, err := gearsets.NewService(dataStore, projectService)
	if err != nil {
		return err
	}

	handler, err := server.New(server.Options{
		Config: cfg,
		Logger: logger,
		Handler: handlers.New(handlers.Options{
			Config:   cfg,
			Logger:   logger,
			Auth:     authService,
			Projects: projectService,
			Gearsets: gearsetService,
			Checks:   []handlers.Check{databaseCheck(pool)},
		}),
		Verifier: authService,
	})
	if err != nil {
		return err
	}

	httpServer := &http.Server{
		Addr:         cfg.Addr,
		Handler:      handler,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
		ErrorLog:     slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	go purgeExpiredSessions(ctx, authService, logger)

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.Addr, "env", cfg.Env, "version", cfg.Version,
			"discord_sign_in", cfg.Discord.Configured())
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
			return
		}
		serveErr <- nil
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		logger.Info("shutting down", "timeout", cfg.ShutdownTimeout.String())
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		// Give up on draining and drop remaining connections.
		_ = httpServer.Close()
		return err
	}
	return <-serveErr
}

// newAuthService assembles token issuance, the user store, and — when it is
// configured — the Discord provider.
func newAuthService(cfg config.Config, logger *slog.Logger, dataStore store.Store) (*auth.Service, error) {
	issuer, err := auth.NewTokenIssuer(auth.TokenIssuerConfig{
		Secret:     cfg.Auth.JWTSecret,
		Issuer:     cfg.Auth.Issuer,
		AccessTTL:  cfg.Auth.AccessTokenTTL,
		RefreshTTL: cfg.Auth.RefreshTokenTTL,
	})
	if err != nil {
		return nil, err
	}

	var discord *auth.DiscordProvider
	if cfg.Discord.Configured() {
		discord, err = auth.NewDiscordProvider(auth.DiscordConfig{
			ClientID:     cfg.Discord.ClientID,
			ClientSecret: cfg.Discord.ClientSecret,
			RedirectURL:  cfg.Discord.RedirectURL,
			// The state parameter is signed with the same secret as access
			// tokens; both are this service proving something came from it.
			StateSecret:            cfg.Auth.JWTSecret,
			AllowedRedirectOrigins: cfg.CORSAllowedOrigins,
		})
		if err != nil {
			return nil, err
		}
	} else {
		logger.Warn("discord sign-in is disabled: client id, secret, or redirect url is unset")
	}

	return auth.NewService(auth.ServiceConfig{
		Store:   dataStore,
		Issuer:  issuer,
		Logger:  logger,
		Discord: discord,
	})
}

// sessionPurgeInterval is how often expired refresh tokens are swept. They are
// already unusable by then; this only bounds the size of the table.
const sessionPurgeInterval = time.Hour

// purgeExpiredSessions sweeps expired refresh tokens until the context ends.
func purgeExpiredSessions(ctx context.Context, service *auth.Service, logger *slog.Logger) {
	ticker := time.NewTicker(sessionPurgeInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			purged, err := service.PurgeExpiredSessions(ctx)
			if err != nil {
				logger.WarnContext(ctx, "purging expired sessions failed", "error", err)
				continue
			}
			if purged > 0 {
				logger.InfoContext(ctx, "purged expired sessions", "count", purged)
			}
		}
	}
}

// databaseCheck reports database health to the readiness probe.
func databaseCheck(pool *pgxpool.Pool) handlers.Check {
	return handlers.Check{
		Name:  "database",
		Probe: pool.Ping,
	}
}

func newLogger(cfg config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	if cfg.IsDevelopment() {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}
