package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mrlokans/assistant/internal/audit"
	"github.com/mrlokans/assistant/internal/database"
	auditdb "github.com/mrlokans/assistant/internal/database/audit"
	"github.com/mrlokans/assistant/internal/database/books"
	"github.com/mrlokans/assistant/internal/database/favourites"
	"github.com/mrlokans/assistant/internal/database/sources"
	"github.com/mrlokans/assistant/internal/database/tags"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Pins what the near-identical tag, favourite and delete handlers answer, through the real templates.
func TestTagFavouriteDeleteHandlers_Output(t *testing.T) {
	gin.SetMode(gin.TestMode)

	longText := "a" + strings.Repeat("ж", 60) // byte 50 falls inside a letter
	shortText := "a" + strings.Repeat("ж", 24) + "..."
	tests := []struct {
		name, method, path, body string
		htmx                     bool
		want                     []string // substrings of the response
		wantAudit                *entities.AuditEvent
	}{
		{"add book tag", "POST", "/api/books/1/tags", `{"tag_name":"new"}`, false, []string{`"message":"tag added"`, `"name":"new"`}, nil},
		{"add book tag from autocomplete", "POST", "/api/books/1/tags", `{"q":"typed"}`, true, []string{"typed", `hx-delete="/api/books/1/tags/`, `hx-target="#book-tags-container"`}, nil},
		{"remove book tag", "DELETE", "/api/books/1/tags/1", "", false, []string{`{"message":"tag removed","tags":[]}`}, nil},
		{"remove book tag htmx", "DELETE", "/api/books/1/tags/1", "", true, []string{`class="tags-list"`}, nil},
		{"add highlight tag", "POST", "/api/highlights/1/tags", `{"tag_name":"new"}`, false, []string{`"message":"tag added"`, `"name":"new"`}, nil},
		{"add highlight tag from autocomplete", "POST", "/api/highlights/1/tags", `{"q":"typed"}`, true, []string{"typed", `hx-delete="/api/highlights/1/tags/`, `hx-target="#highlight-tags-1"`}, nil},
		{"remove highlight tag", "DELETE", "/api/highlights/1/tags/1", "", false, []string{`{"message":"tag removed","tags":[]}`}, nil},
		{"remove highlight tag htmx", "DELETE", "/api/highlights/1/tags/1", "", true, []string{`class="highlight-tags"`}, nil},
		{"add tag without name", "POST", "/api/highlights/1/tags", `{}`, false, []string{"tag_id or tag_name required"}, nil},

		{"favourite", "POST", "/api/highlights/1/favourite", "", false, []string{`"is_favorite":true`, `"message":"favourite added"`}, nil},
		{"favourite htmx", "POST", "/api/highlights/1/favourite", "", true, []string{"Remove from favourites"}, nil},
		{"unfavourite", "DELETE", "/api/highlights/1/favourite", "", false, []string{`"is_favorite":false`, `"message":"favourite removed"`}, nil},
		{"unfavourite htmx", "DELETE", "/api/highlights/1/favourite", "", true, []string{"Add to favourites"}, nil},

		{"delete book", "DELETE", "/api/books/1", "", false, []string{`{"Message":"Book deleted","Type":"book"}`},
			&entities.AuditEvent{Action: "book_delete", Description: "Deleted book: Title"}},
		{"delete book htmx", "DELETE", "/api/books/1", "", true, []string{"\n\n"},
			&entities.AuditEvent{Action: "book_delete", Description: "Deleted book: Title"}},
		{"delete book permanently", "DELETE", "/api/books/1/permanent", "", false, []string{`{"Message":"Book permanently deleted","Type":"book"}`},
			&entities.AuditEvent{Action: "book_delete_permanent", Description: "Deleted book: Title"}},
		{"delete highlight", "DELETE", "/api/highlights/1", "", false, []string{`{"BookID":1,"Message":"Highlight deleted","Type":"highlight"}`},
			&entities.AuditEvent{Action: "highlight_delete", Description: "Deleted highlight: " + shortText}},
		{"delete highlight permanently", "DELETE", "/api/highlights/1/permanent", "", false, []string{`{"BookID":1,"Message":"Highlight permanently deleted","Type":"highlight"}`},
			&entities.AuditEvent{Action: "highlight_delete_permanent", Description: "Deleted highlight: " + shortText}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, err := database.NewDatabase(t.TempDir() + "/test.db")
			require.NoError(t, err)
			defer db.Close()
			booksRepo := books.NewRepository(db.DB, sources.NewRepository(db.DB))
			tagsRepo := tags.NewRepository(db.DB)
			require.NoError(t, booksRepo.SaveBook(&entities.Book{
				Title: "Title", Author: "Author", Highlights: []entities.Highlight{{Text: longText}},
			}))
			tag, err := tagsRepo.CreateTag("old")
			require.NoError(t, err)
			if tt.method == "DELETE" {
				require.NoError(t, tagsRepo.AddTagToBook(1, tag.ID))
				require.NoError(t, tagsRepo.AddTagToHighlight(1, tag.ID))
			}

			router := gin.New()
			loadTemplates(router, RouterConfig{TemplatesPath: "../../templates"})
			tc := NewTagsController(tagsRepo, nil)
			router.POST("/api/books/:id/tags", tc.AddTagToBook)
			router.DELETE("/api/books/:id/tags/:tagId", tc.RemoveTagFromBook)
			router.POST("/api/highlights/:id/tags", tc.AddTagToHighlight)
			router.DELETE("/api/highlights/:id/tags/:tagId", tc.RemoveTagFromHighlight)
			fc := NewFavouritesController(favourites.NewRepository(db.DB))
			router.POST("/api/highlights/:id/favourite", fc.AddFavourite)
			router.DELETE("/api/highlights/:id/favourite", fc.RemoveFavourite)
			dc := NewDeleteController(booksRepo, audit.NewService(auditdb.NewRepository(db.DB)))
			router.DELETE("/api/books/:id", dc.DeleteBook)
			router.DELETE("/api/books/:id/permanent", dc.DeleteBookPermanently)
			router.DELETE("/api/highlights/:id", dc.DeleteHighlight)
			router.DELETE("/api/highlights/:id/permanent", dc.DeleteHighlightPermanently)

			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			if tt.htmx {
				req.Header.Set("HX-Request", "true")
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if tt.body == "{}" {
				assert.Equal(t, http.StatusBadRequest, w.Code)
			} else {
				assert.Equal(t, http.StatusOK, w.Code)
			}
			for _, want := range tt.want {
				assert.Contains(t, w.Body.String(), want)
			}
			if tt.wantAudit != nil {
				// A soft delete keeps the row, a permanent one removes it.
				table := "highlights"
				if strings.HasPrefix(tt.path, "/api/books") {
					table = "books"
				}
				var kept, live int64
				db.DB.Table(table).Where("id = 1").Count(&kept)
				db.DB.Table(table).Where("id = 1 AND deleted_at IS NULL").Count(&live)
				assert.Zero(t, live)
				assert.Equal(t, strings.HasSuffix(tt.path, "/permanent"), kept == 0)

				var event entities.AuditEvent
				require.Eventually(t, func() bool {
					return db.DB.Limit(1).Find(&event).RowsAffected == 1
				}, 2*time.Second, 5*time.Millisecond)
				assert.Equal(t, tt.wantAudit.Action, event.Action)
				assert.Equal(t, tt.wantAudit.Description, event.Description)
				assert.EqualValues(t, 1, *event.EntityID)
			}
		})
	}
}
