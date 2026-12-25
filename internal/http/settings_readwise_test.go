package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/mrlokans/assistant/internal/database"
	settingsdb "github.com/mrlokans/assistant/internal/database/settings"
	"github.com/mrlokans/assistant/internal/settingsstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupReadwiseTest(t *testing.T) (*ReadwiseSyncController, func()) {
	t.Helper()
	dbPath := t.TempDir() + "/test_readwise.db"
	db, err := database.NewDatabase(dbPath)
	require.NoError(t, err)

	repo := settingsdb.NewRepository(db.DB)
	store := settingsstore.New(repo)
	controller := NewReadwiseSyncController(store, nil, nil)

	return controller, func() { db.Close() }
}

func TestReadwiseSyncController_GetSettings_JSON(t *testing.T) {
	controller, cleanup := setupReadwiseTest(t)
	defer cleanup()

	router := newTestRouter(t)
	router.GET("/settings/readwise", controller.GetSettings)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/settings/readwise", nil)
	req.Header.Set("Accept", "application/json")
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Contains(t, resp, "config")
}

func TestReadwiseSyncController_GetSettings_HTMX(t *testing.T) {
	controller, cleanup := setupReadwiseTest(t)
	defer cleanup()

	router := newTestRouter(t)
	router.GET("/settings/readwise", controller.GetSettings)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/settings/readwise", nil)
	req.Header.Set("HX-Request", "true")
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "TEMPLATE:readwise-sync-settings")
}

func TestReadwiseSettings_SaveAndReset(t *testing.T) {
	t.Setenv("READWISE_TOKEN", "")
	controller, cleanup := setupReadwiseTest(t)
	defer cleanup()

	require.Equal(t, http.StatusOK, post(t, controller.UpdateSettings, formType, url.Values{"token": {"test-token"}, "schedule": {"5 4 * * *"}}.Encode()).Code)
	saved := controller.settingsStore.GetReadwiseSyncConfig()
	assert.Equal(t, "test-token", saved.Token)
	assert.Equal(t, "5 4 * * *", saved.Schedule)

	assert.Equal(t, http.StatusBadRequest, post(t, controller.UpdateSettings, formType, "schedule=not-a-cron").Code)

	require.Equal(t, http.StatusOK, post(t, controller.ResetSettings, formType, "").Code)
	assert.Empty(t, controller.settingsStore.GetReadwiseSyncConfig().Token)
}
