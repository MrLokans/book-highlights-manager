package http

import (
	"testing"

	"github.com/mrlokans/assistant/internal/entities"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuditLogPage_FiltersByType(t *testing.T) {
	cfg, db := testConfig(t)
	router := NewRouter(cfg)
	require.NoError(t, db.DB.Create(&[]entities.AuditEvent{
		{EventType: entities.AuditEventImport, Description: "Imported something"},
		{EventType: entities.AuditEventDelete, Description: "Deleted something"},
	}).Error)

	all := serve(router, "GET", "/audit", "").Body.String()
	assert.Contains(t, all, "Imported something")
	assert.Contains(t, all, "Deleted something")

	imports := serve(router, "GET", "/audit?type=import", "").Body.String()
	assert.Contains(t, imports, "Imported something")
	assert.NotContains(t, imports, "Deleted something")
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
