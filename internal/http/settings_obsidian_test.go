package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mrlokans/assistant/internal/database"
	settingsdb "github.com/mrlokans/assistant/internal/database/settings"
	"github.com/mrlokans/assistant/internal/settingsstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupObsidianTest(t *testing.T) (*ObsidianSyncController, func()) {
	t.Helper()
	dbPath := t.TempDir() + "/test_obsidian.db"
	db, err := database.NewDatabase(dbPath)
	require.NoError(t, err)

	repo := settingsdb.NewRepository(db.DB)
	store := settingsstore.New(repo)
	controller := NewObsidianSyncController(store, nil)

	return controller, func() { db.Close() }
}

func TestObsidianSyncController_GetSettings_JSON(t *testing.T) {
	controller, cleanup := setupObsidianTest(t)
	defer cleanup()

	router := newTestRouter(t)
	router.GET("/settings/obsidian", controller.GetSettings)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/settings/obsidian", nil)
	req.Header.Set("Accept", "application/json")
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Contains(t, resp, "config")
	assert.Contains(t, resp, "presets")
}

func TestObsidianSyncController_GetSettings_HTMX(t *testing.T) {
	controller, cleanup := setupObsidianTest(t)
	defer cleanup()

	router := newTestRouter(t)
	router.GET("/settings/obsidian", controller.GetSettings)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/settings/obsidian", nil)
	req.Header.Set("HX-Request", "true")
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "TEMPLATE:obsidian-sync-settings")
}

func TestObsidianSyncController_UpdateSettings_InvalidSchedule(t *testing.T) {
	controller, cleanup := setupObsidianTest(t)
	defer cleanup()

	router := newTestRouter(t)
	router.POST("/settings/obsidian/save", controller.UpdateSettings)

	form := url.Values{
		"schedule": {"not-a-cron"},
	}

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/settings/obsidian/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestObsidianSettings_SaveAndReset(t *testing.T) {
	t.Setenv("OBSIDIAN_EXPORT_DIR", "")
	t.Setenv("OBSIDIAN_VAULT_DIR", "")
	controller, cleanup := setupObsidianTest(t)
	defer cleanup()
	dir := t.TempDir()
	form := url.Values{"enabled": {"true"}, "export_dir": {dir}, "schedule": {"5 4 * * *"}}.Encode()

	require.Equal(t, http.StatusOK, post(t, controller.UpdateSettings, formType, form).Code)
	saved := controller.settingsStore.GetObsidianSyncConfig()
	assert.Equal(t, dir, saved.ExportDir)
	assert.Equal(t, "5 4 * * *", saved.Schedule)

	require.Equal(t, http.StatusOK, post(t, controller.ResetSettings, formType, "").Code)
	assert.Empty(t, controller.settingsStore.GetObsidianSyncConfig().ExportDir)
}
