package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/exporters"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadwiseAPIImport_KeepsNoteAndDate(t *testing.T) {
	deps, cleanup := setupTagsTestDB(t)
	defer cleanup()
	// Stored by a version that dropped the date
	require.NoError(t, deps.booksRepo.SaveBook(&entities.Book{
		Title: "Book", Author: "Author", Highlights: []entities.Highlight{{Text: "old", LocationValue: 5}},
	}))

	router := gin.New()
	router.POST("/api/v2/highlights", NewReadwiseAPIImportController(
		exporters.NewDatabaseMarkdownExporter(deps.booksRepo, t.TempDir()), testReadwiseToken, nil).Import)
	const body = `{"highlights":[
		{"title":"Book","author":"Author","text":"old","location":5,"note":"n1","highlighted_at":"2024-03-01T10:20:30+02:00"},
		{"title":"Book","author":"Author","text":"new","location":6,"highlighted_at":"2024-03-02T10:20:30Z"}]}`

	for range 2 { // sending the same highlights again must not duplicate them
		req := httptest.NewRequest(http.MethodPost, "/api/v2/highlights", strings.NewReader(body))
		req.Header.Set("Authorization", "Token "+testReadwiseToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		book, err := deps.booksRepo.GetBookByTitleAndAuthor("Book", "Author")
		require.NoError(t, err)
		require.Len(t, book.Highlights, 2)
		assert.Equal(t, "n1", book.Highlights[0].Note)
		assert.Equal(t, "2024-03-01T08:20:30Z", book.Highlights[0].HighlightedAt.UTC().Format("2006-01-02T15:04:05Z07:00"))
	}
}
