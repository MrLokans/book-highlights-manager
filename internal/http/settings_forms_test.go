package http

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func post(t *testing.T, handler gin.HandlerFunc, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	router := newTestRouter(t)
	router.POST("/save", handler)
	req := httptest.NewRequest(http.MethodPost, "/save", strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

const (
	formType = "application/x-www-form-urlencoded"
	jsonType = "application/json"
)

// Browsers leave unticked checkboxes out of the form, so a missing field means "off" there.
func TestSettingsForms_UntickedCheckboxTurnsOff(t *testing.T) {
	t.Setenv("OBSIDIAN_EXPORT_DIR", "")
	t.Setenv("OBSIDIAN_VAULT_DIR", "")
	t.Setenv("READWISE_TOKEN", "")
	obsidian, closeObsidian := setupObsidianTest(t)
	defer closeObsidian()
	readwise, closeReadwise := setupReadwiseTest(t)
	defer closeReadwise()
	analytics, closeAnalytics := setupAnalyticsTest(t)
	defer closeAnalytics()

	tests := []struct {
		name    string
		save    gin.HandlerFunc
		enabled func() bool
	}{
		{"obsidian", obsidian.UpdateSettings, func() bool { return obsidian.settingsStore.GetObsidianSyncConfig().Enabled }},
		{"readwise", readwise.UpdateSettings, func() bool { return readwise.settingsStore.GetReadwiseSyncConfig().Enabled }},
		{"analytics", analytics.SaveAnalyticsSettings, func() bool { return analytics.store.GetSettingsInfo().Enabled }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, http.StatusOK, post(t, tt.save, formType, "enabled=true").Code)
			require.True(t, tt.enabled())

			require.Equal(t, http.StatusOK, post(t, tt.save, jsonType, `{}`).Code)
			assert.True(t, tt.enabled(), "JSON callers can leave the field out to keep the value")

			require.Equal(t, http.StatusOK, post(t, tt.save, formType, "").Code)
			assert.False(t, tt.enabled())
		})
	}
}

func TestAnalyticsForm_SavesExtensions(t *testing.T) {
	controller, cleanup := setupAnalyticsTest(t)
	defer cleanup()
	extensions := func() []string { return controller.store.GetSettingsInfo().Extensions }

	require.Equal(t, http.StatusOK, post(t, controller.SaveAnalyticsSettings, formType, "extensions=outbound-links&extensions=file-downloads").Code)
	assert.Equal(t, []string{"outbound-links", "file-downloads"}, extensions())

	require.Equal(t, http.StatusOK, post(t, controller.SaveAnalyticsSettings, jsonType, `{"extensions":"compat, hash"}`).Code)
	assert.Equal(t, []string{"compat", "hash"}, extensions())

	require.Equal(t, http.StatusOK, post(t, controller.SaveAnalyticsSettings, formType, "").Code)
	assert.Empty(t, extensions())
}

func TestObsidianForm_ValidatesTypedFolder(t *testing.T) {
	controller, cleanup := setupObsidianTest(t)
	defer cleanup()

	w := post(t, controller.ValidateDirectory, formType, url.Values{"export_dir": {t.TempDir()}}.Encode())
	assert.Contains(t, w.Body.String(), `"valid":true`)

	w = post(t, controller.ValidateDirectory, formType, url.Values{"export_dir": {t.TempDir() + "/missing"}}.Encode())
	assert.Contains(t, w.Body.String(), "directory does not exist")
}
