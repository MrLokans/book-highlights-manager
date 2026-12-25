package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mrlokans/assistant/internal/audit"
	"github.com/mrlokans/assistant/internal/database"
	auditdb "github.com/mrlokans/assistant/internal/database/audit"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/metadata"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMissingRecordsReturn404(t *testing.T) {
	deps, cleanup := setupTagsTestDB(t)
	defer cleanup()
	require.NoError(t, deps.booksRepo.SaveBook(&entities.Book{Title: "Test Book", Author: "Author"}))

	tags := NewTagsController(deps.tagsRepo, nil)
	deletes := NewDeleteController(deps.booksRepo, nil)
	enrich := NewMetadataController(metadata.NewEnricher(nil, deps.booksRepo), nil, nil)
	router := gin.New()
	router.POST("/api/books/:id/tags", tags.AddTagToBook)
	router.DELETE("/api/books/:id/tags/:tagId", tags.RemoveTagFromBook)
	router.POST("/api/highlights/:id/tags", tags.AddTagToHighlight)
	router.DELETE("/api/highlights/:id/tags/:tagId", tags.RemoveTagFromHighlight)
	router.DELETE("/api/books/:id/permanent", deletes.DeleteBookPermanently)
	router.DELETE("/api/highlights/:id/permanent", deletes.DeleteHighlightPermanently)
	router.POST("/api/books/:id/enrich", enrich.EnrichBook)
	router.PATCH("/api/books/:id/isbn", enrich.UpdateISBN)

	tests := []struct{ method, path, body string }{
		{"POST", "/api/books/123/tags", `{"tag_id":456}`},
		{"POST", "/api/books/1/tags", `{"tag_id":456}`},
		{"DELETE", "/api/books/1/tags/456", ""},
		{"POST", "/api/highlights/123/tags", `{"tag_id":456}`},
		{"DELETE", "/api/highlights/123/tags/456", ""},
		{"DELETE", "/api/books/123/permanent", ""},
		{"DELETE", "/api/highlights/123/permanent", ""},
		{"POST", "/api/books/123/enrich", ""},
		{"PATCH", "/api/books/123/isbn", `{"isbn":"9780134685991"}`},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			assert.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
		})
	}

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/books/abc/enrich", nil))
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAuditLogPage_DatabaseError(t *testing.T) {
	db, err := database.NewDatabase(t.TempDir() + "/audit.db")
	require.NoError(t, err)
	controller := NewAuditController(audit.NewService(auditdb.NewRepository(db.DB)))
	require.NoError(t, db.Close())

	router := newTestRouter(t)
	router.GET("/audit", controller.AuditLogPage)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/audit", nil))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, w.Body.String(), "internal server error")
}
