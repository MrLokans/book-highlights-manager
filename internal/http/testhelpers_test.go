package http

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mrlokans/assistant/internal/audit"
	"github.com/mrlokans/assistant/internal/database"
	auditdb "github.com/mrlokans/assistant/internal/database/audit"
	"github.com/mrlokans/assistant/internal/database/books"
	"github.com/mrlokans/assistant/internal/database/favourites"
	"github.com/mrlokans/assistant/internal/database/sources"
	"github.com/mrlokans/assistant/internal/database/tags"
	"github.com/mrlokans/assistant/internal/database/vocabulary"
	"github.com/mrlokans/assistant/internal/exporters"
	"github.com/stretchr/testify/require"
)

// allTemplateNames lists every template name referenced by c.HTML() or RenderPage()
// across all HTTP handlers. Stub templates are registered for each name so handlers
// can render without panicking.
//
// When adding a new template reference in a handler, add the name here too.
var allTemplateNames = []string{
	// RenderPage templates (full pages)
	"404",
	"audit",
	"book",
	"books",
	"favourites",
	"profile",
	"settings",
	"vocabulary",

	// Partial/fragment templates (HTMX responses)
	"books-content",
	"analytics-result",
	"analytics-settings",
	"import-result",
	"book-tags",
	"dropbox-status",
	"enrichment-result",
	"metadata-sync-started",
	"metadata-sync-status",
	"validation-result",
	"task-run-result",
	"favourite-button",
	"highlight-tags",
	"obsidian-sync-result",
	"obsidian-sync-settings",
	"password-result",
	"readwise-sync-result",
	"readwise-sync-settings",
	"settings-callback",
	"settings-error",
	"tags-cleanup-result",
	"tags-filter",
	"token-result",
	"vocabulary-list",
	"word-card",
	"word-detail",
}

// newTestRouter creates a Gin engine with stub templates registered for all handler template names.
// Handlers calling c.HTML() will render "TEMPLATE:<name>" instead of panicking.
func newTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	router := gin.New()
	tmpl := template.New("")
	for _, name := range allTemplateNames {
		template.Must(tmpl.New(name).Parse("TEMPLATE:" + name))
	}
	router.SetHTMLTemplate(tmpl)
	return router
}

// testConfig wires a router config to a fresh database, the real exporter and the real templates.
func testConfig(t *testing.T) (RouterConfig, *database.Database) {
	t.Helper()
	db, err := database.NewDatabase(t.TempDir() + "/test.db")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	booksRepo := books.NewRepository(db.DB, sources.NewRepository(db.DB))
	return RouterConfig{
		BookReader:      booksRepo,
		BookLister:      booksRepo,
		BookExporter:    exporters.NewDatabaseMarkdownExporter(booksRepo, t.TempDir()),
		DeleteStore:     booksRepo,
		TagStore:        tags.NewRepository(db.DB),
		FavouritesStore: favourites.NewRepository(db.DB),
		VocabularyStore: vocabulary.NewRepository(db.DB),
		AuditService:    audit.NewService(auditdb.NewRepository(db.DB)),
		TemplatesPath:   "../../templates",
		StaticPath:      "../../static",
	}, db
}

// serve sends one request; headers are name, value pairs.
func serve(router http.Handler, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}
