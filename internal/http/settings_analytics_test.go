package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/mrlokans/assistant/internal/analytics"
	"github.com/mrlokans/assistant/internal/config"
	"github.com/mrlokans/assistant/internal/database"
	settingsdb "github.com/mrlokans/assistant/internal/database/settings"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupAnalyticsTest(t *testing.T) (*AnalyticsSettingsController, func()) {
	t.Helper()
	dbPath := t.TempDir() + "/test_analytics.db"
	db, err := database.NewDatabase(dbPath)
	require.NoError(t, err)

	repo := settingsdb.NewRepository(db.DB)
	store := analytics.NewPlausibleStore(repo, config.Plausible{})
	controller := NewAnalyticsSettingsController(store)

	return controller, func() { db.Close() }
}

func TestAnalyticsSettingsController_GetSettings_JSON(t *testing.T) {
	controller, cleanup := setupAnalyticsTest(t)
	defer cleanup()

	router := newTestRouter(t)
	router.GET("/settings/analytics", controller.GetAnalyticsSettings)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/settings/analytics", nil)
	req.Header.Set("Accept", "application/json")
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp AnalyticsSettingsResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.True(t, resp.Success)
}

func TestAnalyticsSettingsController_GetSettings_HTMX(t *testing.T) {
	controller, cleanup := setupAnalyticsTest(t)
	defer cleanup()

	router := newTestRouter(t)
	router.GET("/settings/analytics", controller.GetAnalyticsSettings)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/settings/analytics", nil)
	req.Header.Set("HX-Request", "true")
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "TEMPLATE:analytics-settings")
}

func TestAnalyticsSettings_SaveAndClear(t *testing.T) {
	controller, cleanup := setupAnalyticsTest(t)
	defer cleanup()
	form := url.Values{"domain": {"example.com"}, "script_url": {"https://stats.example.com/js/script.js"}}.Encode()

	require.Equal(t, http.StatusOK, post(t, controller.SaveAnalyticsSettings, formType, form).Code)
	saved := controller.store.GetSettingsInfo()
	assert.Equal(t, "example.com", saved.Domain)
	assert.Equal(t, "https://stats.example.com/js/script.js", saved.ScriptURL)

	assert.Equal(t, http.StatusBadRequest, post(t, controller.SaveAnalyticsSettings, formType, "extensions=no-such-extension").Code)

	require.Equal(t, http.StatusOK, post(t, controller.ClearAnalyticsSettings, formType, "").Code)
	assert.Empty(t, controller.store.GetSettingsInfo().Domain)
}
