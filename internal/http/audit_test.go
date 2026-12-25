package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mrlokans/assistant/internal/audit"
	"github.com/mrlokans/assistant/internal/database"
	auditdb "github.com/mrlokans/assistant/internal/database/audit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupAuditTest(t *testing.T) (*AuditController, func()) {
	t.Helper()
	dbPath := t.TempDir() + "/test_audit.db"
	db, err := database.NewDatabase(dbPath)
	require.NoError(t, err)

	repo := auditdb.NewRepository(db.DB)
	service := audit.NewService(repo)
	controller := NewAuditController(service)

	return controller, func() { db.Close() }
}

func TestAuditController_AuditLogPage(t *testing.T) {
	controller, cleanup := setupAuditTest(t)
	defer cleanup()

	router := newTestRouter(t)
	router.GET("/audit", controller.AuditLogPage)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/audit", nil)
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "TEMPLATE:audit")
}

func TestAuditController_AuditLogPage_WithTypeFilter(t *testing.T) {
	controller, cleanup := setupAuditTest(t)
	defer cleanup()

	router := newTestRouter(t)
	router.GET("/audit", controller.AuditLogPage)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/audit?type=import", nil)
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestGetEventTypes(t *testing.T) {
	assert.Equal(t, []EventTypeOption{
		{Value: "", Label: "All Events"},
		{Value: "import", Label: "Import"},
		{Value: "delete", Label: "Delete"},
		{Value: "sync", Label: "Sync"},
		{Value: "auth", Label: "Authentication"},
	}, getEventTypes())
}
