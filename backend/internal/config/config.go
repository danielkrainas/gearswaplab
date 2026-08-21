// Package config loads service configuration from the environment.
package config

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config is the full runtime configuration of the API service.
type Config struct {
	// Env names the deployment environment: development, staging, production.
	Env string
	// Version is reported by the health endpoints. Set at build time.
	Version string
	// EnvFile is the file variables were read from, when there was one, so
	// that a service configured from a file says so rather than leaving
	// whoever is reading the log to guess where a value came from.
	EnvFile string

	LogLevel slog.Level

	// Addr is the listen address, e.g. ":8099".
	Addr            string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	RequestTimeout  time.Duration
	ShutdownTimeout time.Duration

	// CORSAllowedOrigins is the list of origins the browser app may call from.
	// It also bounds where an OAuth sign-in may hand the browser back to.
	CORSAllowedOrigins []string

	Database DatabaseConfig
	Auth     AuthConfig
	Discord  DiscordConfig
}

// DatabaseConfig configures the PostgreSQL connection pool.
type DatabaseConfig struct {
	// URL is the connection string, e.g. postgres://user:pass@host:5432/db.
	URL string
	// MaxConns bounds the pool.
	MaxConns int32
	// ConnectTimeout bounds the initial connection attempt at startup.
	ConnectTimeout time.Duration
}

// AuthConfig configures token issuance.
type AuthConfig struct {
	// JWTSecret signs access tokens. At least 32 bytes.
	JWTSecret []byte
	// Issuer is the `iss` claim on access tokens.
	Issuer string
	// AccessTokenTTL is short by design: an access token cannot be revoked,
	// so its lifetime bounds how long a signed-out session keeps working.
	AccessTokenTTL time.Duration
	// RefreshTokenTTL is how long a session can be kept alive by rotation.
	RefreshTokenTTL time.Duration
}

// DiscordConfig configures Discord OAuth. When empty, the Discord endpoints
// report that the provider is unavailable.
type DiscordConfig struct {
	ClientID     string
	ClientSecret string
	// RedirectURL is this service's callback, as registered with Discord.
	RedirectURL string
}

// Configured reports whether Discord sign-in can be offered.
func (c DiscordConfig) Configured() bool {
	return c.ClientID != "" && c.ClientSecret != "" && c.RedirectURL != ""
}

// Version is overridable at build time:
//
//	go build -ldflags "-X github.com/danielkrainas/gearswaplab/backend/internal/config.Version=$(git describe --tags --always)"
var Version = "dev"

// Load reads configuration from the environment, applying defaults for
// anything unset. It returns an error only when a variable is present but
// unparseable, so a misconfigured deployment fails at startup rather than at
// first request.
//
// A `.env` file beside the service is read first, for the sake of development:
// a database URL and a handful of secrets are a lot to remember to export, and
// forgetting one of them is a service that starts and then behaves oddly.
func Load() (Config, error) {
	envFile, err := loadEnvFile()
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		Env:                envString("GSL_ENV", "development"),
		Version:            Version,
		EnvFile:            envFile,
		Addr:               envString("GSL_ADDR", ":8099"),
		CORSAllowedOrigins: envStringSlice("GSL_CORS_ALLOWED_ORIGINS", []string{"http://localhost:3031"}),
	}

	cfg.Database = DatabaseConfig{
		URL:      envString("GSL_DATABASE_URL", ""),
		MaxConns: 10,
	}
	cfg.Discord = DiscordConfig{
		ClientID:     envString("GSL_DISCORD_CLIENT_ID", ""),
		ClientSecret: envString("GSL_DISCORD_CLIENT_SECRET", ""),
		RedirectURL:  envString("GSL_DISCORD_REDIRECT_URL", ""),
	}
	cfg.Auth = AuthConfig{Issuer: envString("GSL_TOKEN_ISSUER", "gearswaplab")}

	if cfg.LogLevel, err = envLogLevel("GSL_LOG_LEVEL", slog.LevelInfo); err != nil {
		return Config{}, err
	}
	if cfg.Auth.JWTSecret, err = loadJWTSecret(cfg.IsDevelopment()); err != nil {
		return Config{}, err
	}
	if cfg.Database.URL == "" {
		return Config{}, errors.New("GSL_DATABASE_URL is required")
	}
	for _, d := range []struct {
		key    string
		def    time.Duration
		target *time.Duration
	}{
		{"GSL_READ_TIMEOUT", 15 * time.Second, &cfg.ReadTimeout},
		{"GSL_WRITE_TIMEOUT", 30 * time.Second, &cfg.WriteTimeout},
		{"GSL_IDLE_TIMEOUT", 60 * time.Second, &cfg.IdleTimeout},
		{"GSL_REQUEST_TIMEOUT", 20 * time.Second, &cfg.RequestTimeout},
		{"GSL_SHUTDOWN_TIMEOUT", 15 * time.Second, &cfg.ShutdownTimeout},
		{"GSL_DB_CONNECT_TIMEOUT", 10 * time.Second, &cfg.Database.ConnectTimeout},
		{"GSL_ACCESS_TOKEN_TTL", 15 * time.Minute, &cfg.Auth.AccessTokenTTL},
		{"GSL_REFRESH_TOKEN_TTL", 30 * 24 * time.Hour, &cfg.Auth.RefreshTokenTTL},
	} {
		if *d.target, err = envDuration(d.key, d.def); err != nil {
			return Config{}, err
		}
	}

	return cfg, nil
}

// defaultEnvFile is where Load looks when nothing points it elsewhere: a file
// in the directory the service was started from, which for `make run` is the
// backend directory the example file sits in.
const defaultEnvFile = ".env"

// envFileKey names the file to read instead of the default one.
const envFileKey = "GSL_ENV_FILE"

// loadEnvFile reads KEY=VALUE pairs from a dotenv file into the process
// environment and reports which file it read.
//
// What is already exported wins: the file says what a machine is configured
// like, and a variable set for one run is someone overriding that on purpose.
// A missing default file is not an error, since the file is a convenience and
// a deployment sets real variables — but a file named explicitly and not found
// is, because naming one is asking for it to be read.
func loadEnvFile() (string, error) {
	path, named := os.LookupEnv(envFileKey)
	if !named || path == "" {
		path = defaultEnvFile
	}

	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) && path == defaultEnvFile {
			return "", nil
		}
		return "", fmt.Errorf("%s: %w", envFileKey, err)
	}

	if err := godotenv.Load(path); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return path, nil
}

// IsDevelopment reports whether the service is running in a local or
// development environment, where more verbose output is acceptable.
func (c Config) IsDevelopment() bool {
	return c.Env == "development" || c.Env == "local"
}

func envString(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envStringSlice(key string, def []string) []string {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func envDuration(key string, def time.Duration) (time.Duration, error) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def, nil
	}
	// Accept both "30s" and a bare number of seconds.
	if d, err := time.ParseDuration(v); err == nil {
		return d, nil
	}
	secs, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not a duration", key, v)
	}
	return time.Duration(secs) * time.Second, nil
}

func envLogLevel(key string, def slog.Level) (slog.Level, error) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def, nil
	}
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(v)); err != nil {
		return 0, fmt.Errorf("%s: %q is not a log level", key, v)
	}
	return lvl, nil
}

// minJWTSecretLength is the shortest secret HS256 signing is allowed to use.
const minJWTSecretLength = 32

// loadJWTSecret reads the access token signing secret. Development gets a
// random per-process secret when none is set, which is convenient but means
// tokens do not survive a restart; every other environment must supply one, or
// a deploy would silently invalidate every session.
func loadJWTSecret(development bool) ([]byte, error) {
	secret := os.Getenv("GSL_JWT_SECRET")
	if secret == "" {
		if !development {
			return nil, errors.New("GSL_JWT_SECRET is required outside development")
		}
		ephemeral := make([]byte, minJWTSecretLength)
		if _, err := rand.Read(ephemeral); err != nil {
			return nil, fmt.Errorf("generate development token secret: %w", err)
		}
		return ephemeral, nil
	}
	if len(secret) < minJWTSecretLength {
		return nil, fmt.Errorf("GSL_JWT_SECRET must be at least %d bytes", minJWTSecretLength)
	}
	return []byte(secret), nil
}
