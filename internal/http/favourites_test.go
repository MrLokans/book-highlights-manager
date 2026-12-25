package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mrlokans/assistant/internal/database"
	"github.com/mrlokans/assistant/internal/database/books"
	"github.com/mrlokans/assistant/internal/database/favourites"
	"github.com/mrlokans/assistant/internal/database/sources"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type favouritesTestDeps struct {
	booksRepo *books.Repository
	favRepo   *favourites.Repository
}

func setupFavouritesTestDB(t *testing.T) (*favouritesTestDeps, func()) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	dbPath := t.TempDir() + "/test_favourites.db"
	db, err := database.NewDatabase(dbPath)
	require.NoError(t, err)

	sourcesRepo := sources.NewRepository(db.DB)
	booksRepo := books.NewRepository(db.DB, sourcesRepo)
	favRepo := favourites.NewRepository(db.DB)

	cleanup := func() {
		db.Close()
	}
	return &favouritesTestDeps{booksRepo: booksRepo, favRepo: favRepo}, cleanup
}

func TestFavouritesPage_ListsOnlyFavourites(t *testing.T) {
	cfg, db := testConfig(t)
	require.NoError(t, db.DB.Create(&entities.Book{Title: "Title", Author: "Author", Highlights: []entities.Highlight{
		{Text: "Loved text", IsFavorite: true}, {Text: "Plain text"},
	}}).Error)

	w := serve(NewRouter(cfg), "GET", "/favourites", "")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "Loved text")
	assert.NotContains(t, w.Body.String(), "Plain text")
}

func TestFavouritesController_MissingHighlight(t *testing.T) {
	deps, cleanup := setupFavouritesTestDB(t)
	defer cleanup()
	controller := NewFavouritesController(deps.favRepo)
	router := gin.New()
	router.POST("/api/highlights/:id/favourite", controller.AddFavourite)
	router.DELETE("/api/highlights/:id/favourite", controller.RemoveFavourite)

	for _, method := range []string{http.MethodPost, http.MethodDelete} {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest(method, "/api/highlights/999/favourite", nil)
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusNotFound, w.Code, method)
	}
}
