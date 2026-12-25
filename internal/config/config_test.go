package config

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// Note: NewConfig reads the real environment, so tests that check defaults
// must explicitly clear env vars that might be set in .env-local.

func TestNewConfig_EnvOverrides(t *testing.T) {
	t.Setenv("PORT", "9999")
	t.Setenv("HOST", "127.0.0.1")
	t.Setenv("DATABASE_PATH", "/tmp/test.db")
	t.Setenv("READWISE_TOKEN", "my-token")
	t.Setenv("AUTH_MODE", "local")
	t.Setenv("AUTH_BCRYPT_COST", "10")
	t.Setenv("AUTH_SECURE_COOKIES", "false")
	t.Setenv("DEMO_MODE", "true")
	t.Setenv("TASKS_ENABLED", "false")
	t.Setenv("TASK_WORKERS", "8")
	t.Setenv("DROPBOX_APP_KEY", "my-key")
	t.Setenv("PLAUSIBLE_DOMAIN", "demo.example.com")

	cfg := NewConfig()

	assert.Equal(t, 9999, cfg.Port)
	assert.Equal(t, "127.0.0.1", cfg.Host)
	assert.Equal(t, "/tmp/test.db", cfg.Path)
	assert.Equal(t, "my-token", cfg.Token)
	assert.Equal(t, AuthModeLocal, cfg.Mode)
	assert.Equal(t, 10, cfg.BcryptCost)
	assert.False(t, cfg.SecureCookies)
	assert.True(t, cfg.Demo.Enabled)
	assert.False(t, cfg.Tasks.Enabled)
	assert.Equal(t, 8, cfg.Workers)
	assert.Equal(t, "my-key", cfg.AppKey)
	assert.Equal(t, "demo.example.com", cfg.Domain)
}

func TestNewConfig_ObsidianExportDir_LegacyFallback(t *testing.T) {
	t.Setenv("OBSIDIAN_EXPORT_DIR", "")
	t.Setenv("OBSIDIAN_VAULT_DIR", "/legacy/path")

	cfg := NewConfig()

	assert.Equal(t, "/legacy/path", cfg.ExportDir)
}

func TestNewConfig_ObsidianExportDir_NewTakesPrecedence(t *testing.T) {
	t.Setenv("OBSIDIAN_EXPORT_DIR", "/new/path")
	t.Setenv("OBSIDIAN_VAULT_DIR", "/legacy/path")

	cfg := NewConfig()

	assert.Equal(t, "/new/path", cfg.ExportDir)
}

func TestNewConfig_UnusualValues(t *testing.T) {
	t.Setenv("AUTH_SESSION_LIFETIME", "1h30m")
	t.Setenv("AUTH_TOKEN_EXPIRY", "300")
	t.Setenv("AUTH_LOCKOUT_DURATION", "soon")
	t.Setenv("TASK_WORKERS", "many")
	t.Setenv("AUTH_BCRYPT_COST", "99999999999999999999")
	t.Setenv("DEMO_MODE", "1")
	t.Setenv("TASKS_ENABLED", "yes")

	cfg := NewConfig()

	assert.Equal(t, 90*time.Minute, cfg.SessionLifetime)
	assert.Equal(t, 300*time.Nanosecond, cfg.TokenExpiry, "a bare number is not 0")
	assert.Zero(t, cfg.LockoutDuration)
	assert.Zero(t, cfg.Workers)
	assert.Zero(t, cfg.BcryptCost)
	assert.True(t, cfg.Demo.Enabled)
	assert.False(t, cfg.Tasks.Enabled, "only Go's true/false spellings count")
}

func TestNewConfig_Defaults(t *testing.T) {
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		t.Setenv(key, "")
	}

	assert.Equal(t, &Config{
		HTTP:       HTTP{Port: 8188, Host: "0.0.0.0"},
		Global:     Global{ShutdownTimeoutInSeconds: 2},
		Database:   Database{Path: DefaultDatabasePath},
		UI:         UI{TemplatesPath: "./templates", StaticPath: "./static"},
		MoonReader: MoonReader{DropboxPath: "/Apps/Books/.Moon+/Backup"},
		Tasks:      Tasks{Enabled: true, Workers: 2, ReleaseAfter: 15 * time.Minute, CleanupInterval: time.Hour},
		Auth: Auth{
			Mode: AuthModeNone, SessionLifetime: 24 * time.Hour, TokenExpiry: 720 * time.Hour,
			BcryptCost: 12, SecureCookies: true,
			MaxLoginAttempts: 5, RateLimitWindow: 15 * time.Minute, LockoutDuration: 30 * time.Minute,
		},
		Plausible: Plausible{ScriptURL: "https://plausible.io/js/script.js"},
		OAuth2:    OAuth2{RefreshEnabled: true, CheckInterval: 30 * time.Minute, RefreshMargin: 15 * time.Minute},
	}, NewConfig())
}
