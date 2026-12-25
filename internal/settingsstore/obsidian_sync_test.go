package settingsstore

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestObsidianSyncConfig(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	store := New(db)

	// Set all values
	require.NoError(t, store.SetObsidianSyncEnabled(true))
	require.NoError(t, store.SetObsidianSyncExportDir("/my/export"))
	require.NoError(t, store.SetObsidianSyncSchedule("0 */6 * * *"))

	config := store.GetObsidianSyncConfig()
	assert.True(t, config.Enabled)
	assert.Equal(t, "/my/export", config.ExportDir)
	assert.Equal(t, "0 */6 * * *", config.Schedule)

	// Test info version
	info := store.GetObsidianSyncConfigInfo()
	assert.True(t, info.Enabled)
	assert.Equal(t, "database", info.EnabledSource)
	assert.Equal(t, "/my/export", info.ExportDir)
	assert.Equal(t, "database", info.ExportDirSource)
	assert.Equal(t, "0 */6 * * *", info.Schedule)
	assert.Equal(t, "database", info.ScheduleSource)
}

func TestObsidianSyncStatus(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	store := New(db)

	// Initially no status
	status := store.GetObsidianSyncStatus()
	assert.Nil(t, status.LastSyncAt)
	assert.Empty(t, status.Status)
	assert.Empty(t, status.Message)

	// Set success status
	err := store.SetObsidianSyncStatus("success", "Exported 10 books, 50 highlights")
	require.NoError(t, err)

	status = store.GetObsidianSyncStatus()
	assert.NotNil(t, status.LastSyncAt)
	assert.Equal(t, "success", status.Status)
	assert.Equal(t, "Exported 10 books, 50 highlights", status.Message)

	// Verify timestamp is recent
	assert.True(t, time.Since(*status.LastSyncAt) < time.Minute)

	// Set failed status
	err = store.SetObsidianSyncStatus("failed", "Vault directory not found")
	require.NoError(t, err)

	status = store.GetObsidianSyncStatus()
	assert.Equal(t, "failed", status.Status)
	assert.Equal(t, "Vault directory not found", status.Message)
}

func TestClearObsidianSyncSettings(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	store := New(db)

	// Clear any existing env vars for this test
	originalExportDir := os.Getenv("OBSIDIAN_EXPORT_DIR")
	originalVaultDir := os.Getenv("OBSIDIAN_VAULT_DIR")
	originalSchedule := os.Getenv("OBSIDIAN_SYNC_SCHEDULE")
	originalEnabled := os.Getenv("OBSIDIAN_SYNC_ENABLED")
	os.Unsetenv("OBSIDIAN_EXPORT_DIR")
	os.Unsetenv("OBSIDIAN_VAULT_DIR")
	os.Unsetenv("OBSIDIAN_SYNC_SCHEDULE")
	os.Unsetenv("OBSIDIAN_SYNC_ENABLED")
	defer func() {
		if originalExportDir != "" {
			os.Setenv("OBSIDIAN_EXPORT_DIR", originalExportDir)
		}
		if originalVaultDir != "" {
			os.Setenv("OBSIDIAN_VAULT_DIR", originalVaultDir)
		}
		if originalSchedule != "" {
			os.Setenv("OBSIDIAN_SYNC_SCHEDULE", originalSchedule)
		}
		if originalEnabled != "" {
			os.Setenv("OBSIDIAN_SYNC_ENABLED", originalEnabled)
		}
	}()

	// Set all values
	require.NoError(t, store.SetObsidianSyncEnabled(true))
	require.NoError(t, store.SetObsidianSyncExportDir("/my/export"))
	require.NoError(t, store.SetObsidianSyncSchedule("0 */6 * * *"))

	// Clear all
	err := store.ClearObsidianSyncSettings()
	require.NoError(t, err)

	// Should fall back to defaults
	assert.False(t, store.GetBool(obsidianSyncEnabled))
	assert.Equal(t, "default", store.GetSource(obsidianSyncEnabled))
	assert.Empty(t, store.Get(obsidianSyncExportDir))
	assert.Equal(t, "default", store.GetSource(obsidianSyncExportDir))
	assert.Equal(t, "0 * * * *", store.Get(obsidianSyncSchedule))
	assert.Equal(t, "default", store.GetSource(obsidianSyncSchedule))
}

func TestValidateCronSchedule(t *testing.T) {
	tests := []struct {
		schedule string
		valid    bool
	}{
		{"0 * * * *", true},    // Every hour
		{"*/15 * * * *", true}, // Every 15 minutes
		{"0 0 * * *", true},    // Daily at midnight
		{"0 0 * * 0", true},    // Weekly on Sunday
		{"0 */6 * * *", true},  // Every 6 hours
		{"invalid", false},     // Invalid
		{"* * * *", false},     // Missing field
		{"60 * * * *", false},  // Invalid minute
		{"0 25 * * *", false},  // Invalid hour
	}

	for _, tt := range tests {
		t.Run(tt.schedule, func(t *testing.T) {
			err := ValidateCronSchedule(tt.schedule)
			if tt.valid {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}
}

func TestGetCronDescription(t *testing.T) {
	tests := []struct {
		schedule    string
		description string
	}{
		{"0 * * * *", "Every hour at :00"},
		{"*/15 * * * *", "Every 15 minutes"},
		{"*/30 * * * *", "Every 30 minutes"},
		{"0 */6 * * *", "Every 6 hours"},
		{"0 0 * * *", "Daily at midnight"},
		{"0 0 * * 0", "Weekly on Sunday at midnight"},
		{"5 4 * * *", "Custom schedule: 5 4 * * *"},
	}

	for _, tt := range tests {
		t.Run(tt.schedule, func(t *testing.T) {
			desc := GetCronDescription(tt.schedule)
			assert.Equal(t, tt.description, desc)
		})
	}
}

func TestGetNextRunTime(t *testing.T) {
	// Test valid schedule
	next, err := GetNextRunTime("0 * * * *")
	require.NoError(t, err)
	assert.NotNil(t, next)
	assert.True(t, next.After(time.Now()))

	// Test invalid schedule
	_, err = GetNextRunTime("invalid")
	assert.Error(t, err)
}
