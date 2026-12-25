// Package config reads application configuration from environment variables.
package config

import (
	"cmp"
	"os"
	"strconv"
	"time"
)

// AuthMode controls which authentication backend is used.
type AuthMode string

// Available authentication modes.
const (
	AuthModeNone  AuthMode = "none"  // No authentication required (default)
	AuthModeLocal AuthMode = "local" // Local user database with sessions
)

// Configuration sections populated from environment variables.
type (
	// Config is the top-level application configuration.
	Config struct {
		HTTP
		Obsidian
		Global
		Readwise
		Database
		UI
		Dropbox
		MoonReader
		Tasks
		Auth
		Demo
		Plausible
		OAuth2
	}

	// HTTP configures the web server binding.
	HTTP struct {
		Port int
		Host string
		// ClientIPHeader names a header set by a trusted CDN with the real client IP
		// (e.g. CF-Connecting-IP behind Cloudflare). Empty: use the TCP peer address.
		ClientIPHeader string
	}
	// Obsidian configures the Obsidian vault export directory.
	Obsidian struct {
		ExportDir string // Directory for markdown exports
	}

	// Global holds application-wide settings.
	Global struct {
		ShutdownTimeoutInSeconds int
	}
	// Readwise holds the API token for Readwise.
	Readwise struct {
		Token string
	}
	// Database configures the SQLite storage path.
	Database struct {
		Path string
	}
	// UI configures template and static asset paths.
	UI struct {
		TemplatesPath string
		StaticPath    string
	}
	// Dropbox holds the OAuth app key.
	Dropbox struct {
		AppKey string
	}
	// MoonReader configures MoonReader backup import paths.
	MoonReader struct {
		DropboxPath string
	}
	// Tasks configures the background task queue.
	Tasks struct {
		Enabled         bool
		Workers         int
		ReleaseAfter    time.Duration
		CleanupInterval time.Duration
	}
	// Auth configures authentication and session management.
	Auth struct {
		Mode            AuthMode
		SessionSecret   string
		SessionLifetime time.Duration
		TokenExpiry     time.Duration
		BcryptCost      int
		SecureCookies   bool // Set to false for local dev without HTTPS

		// Rate limiting configuration
		MaxLoginAttempts int           // Max failed attempts before lockout (default: 5)
		RateLimitWindow  time.Duration // Time window for counting attempts (default: 15m)
		LockoutDuration  time.Duration // How long to lock out (default: 30m)
	}
	// Demo configures the demo mode with bundled sample data.
	Demo struct {
		Enabled     bool   // Enable demo mode
		UseEmbedded bool   // Use embedded assets instead of file paths
		CoversPath  string // Path to covers directory (default: covers/ next to the database)
	}
	// Plausible configures Plausible Analytics integration.
	Plausible struct {
		Domain     string // Domain registered in Plausible (e.g., "demo.myapp.com")
		ScriptURL  string // Script URL (default: "https://plausible.io/js/script.js")
		Extensions string // Comma-separated extensions (e.g., "outbound-links,file-downloads")
	}
	// OAuth2 configures background OAuth token refresh.
	OAuth2 struct {
		RefreshEnabled bool          // Enable background token refresh
		CheckInterval  time.Duration // How often to check for expiring tokens (default: 30m)
		RefreshMargin  time.Duration // Refresh tokens expiring within this duration (default: 15m)
	}
)

// env returns the variable, or def when it is unset or empty.
func env(key, def string) string {
	return cmp.Or(os.Getenv(key), def)
}

// The typed readers below turn a malformed value into zero/false, not the default.

func envInt(key, def string) int {
	n, err := strconv.ParseInt(env(key, def), 0, 0)
	if err != nil {
		return 0
	}
	return int(n)
}

func envBool(key, def string) bool {
	b, _ := strconv.ParseBool(env(key, def))
	return b
}

func envDuration(key, def string) time.Duration {
	value := env(key, def)
	d, err := time.ParseDuration(value)
	if err != nil {
		// A bare number is nanoseconds, so it can't become 0, which may mean "no limit"
		d, _ = time.ParseDuration(value + "ns")
	}
	return d
}

// NewConfig reads configuration from environment variables with sensible defaults.
func NewConfig() *Config {
	return &Config{
		HTTP: HTTP{
			Port: envInt("PORT", "8188"),
			Host: env("HOST", "0.0.0.0"),

			ClientIPHeader: os.Getenv("CLIENT_IP_HEADER"),
		},
		Obsidian: Obsidian{
			ExportDir: env("OBSIDIAN_EXPORT_DIR", os.Getenv("OBSIDIAN_VAULT_DIR")), // legacy name as fallback
		},
		Global: Global{
			ShutdownTimeoutInSeconds: envInt("SHUTDOWN_TIMEOUT_IN_SECONDS", "2"),
		},
		Readwise: Readwise{
			Token: os.Getenv("READWISE_TOKEN"),
		},
		Database: Database{
			Path: env("DATABASE_PATH", DefaultDatabasePath),
		},
		UI: UI{
			TemplatesPath: env("TEMPLATES_PATH", "./templates"),
			StaticPath:    env("STATIC_PATH", "./static"),
		},
		Dropbox: Dropbox{
			AppKey: os.Getenv("DROPBOX_APP_KEY"),
		},
		MoonReader: MoonReader{
			DropboxPath: env("MOONREADER_DROPBOX_PATH", "/Apps/Books/.Moon+/Backup"),
		},
		Tasks: Tasks{
			Enabled:         envBool("TASKS_ENABLED", "true"),
			Workers:         envInt("TASK_WORKERS", "2"),
			ReleaseAfter:    envDuration("TASK_RELEASE_AFTER", "15m"),
			CleanupInterval: envDuration("TASK_CLEANUP_INTERVAL", "1h"),
		},
		Auth: Auth{
			Mode:             AuthMode(env("AUTH_MODE", "none")),
			SessionSecret:    os.Getenv("AUTH_SESSION_SECRET"),
			SessionLifetime:  envDuration("AUTH_SESSION_LIFETIME", "24h"),
			TokenExpiry:      envDuration("AUTH_TOKEN_EXPIRY", "720h"),
			BcryptCost:       envInt("AUTH_BCRYPT_COST", "12"),
			SecureCookies:    envBool("AUTH_SECURE_COOKIES", "true"),
			MaxLoginAttempts: envInt("AUTH_MAX_LOGIN_ATTEMPTS", "5"),
			RateLimitWindow:  envDuration("AUTH_RATE_LIMIT_WINDOW", "15m"),
			LockoutDuration:  envDuration("AUTH_LOCKOUT_DURATION", "30m"),
		},
		Demo: Demo{
			Enabled:     envBool("DEMO_MODE", "false"),
			UseEmbedded: envBool("DEMO_USE_EMBEDDED", "false"),
			CoversPath:  os.Getenv("DEMO_COVERS_PATH"),
		},
		Plausible: Plausible{
			Domain:     os.Getenv("PLAUSIBLE_DOMAIN"),
			ScriptURL:  env("PLAUSIBLE_SCRIPT_URL", "https://plausible.io/js/script.js"),
			Extensions: os.Getenv("PLAUSIBLE_EXTENSIONS"),
		},
		OAuth2: OAuth2{
			RefreshEnabled: envBool("OAUTH2_REFRESH_ENABLED", "true"),
			CheckInterval:  envDuration("OAUTH2_CHECK_INTERVAL", "30m"),
			RefreshMargin:  envDuration("OAUTH2_REFRESH_MARGIN", "15m"),
		},
	}
}
