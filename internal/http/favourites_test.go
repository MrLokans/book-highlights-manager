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

func TestFavouritesController_AddFavourite(t *testing.T) {
	t.Run("marks highlight as favourite", func(t *testing.T) {
		deps, cleanup := setupFavouritesTestDB(t)
		defer cleanup()

		book := &entities.Book{
			Title:      "Test Book",
			Author:     "Author",
			Highlights: []entities.Highlight{{Text: "Test highlight"}},
		}
		require.NoError(t, deps.booksRepo.SaveBook(book))

		controller := NewFavouritesController(deps.favRepo)
		router := gin.New()
		router.POST("/api/highlights/:id/favourite", controller.AddFavourite)

		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/api/highlights/1/favourite", nil)
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		// Verify highlight is now a favourite
		highlight, err := deps.booksRepo.GetHighlightByID(1)
		require.NoError(t, err)
		assert.True(t, highlight.IsFavorite)
	})

	t.Run("returns error for invalid ID", func(t *testing.T) {
		deps, cleanup := setupFavouritesTestDB(t)
		defer cleanup()

		controller := NewFavouritesController(deps.favRepo)
		router := gin.New()
		router.POST("/api/highlights/:id/favourite", controller.AddFavourite)

		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/api/highlights/invalid/favourite", nil)
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

func TestFavouritesController_RemoveFavourite(t *testing.T) {
	t.Run("removes highlight from favourites", func(t *testing.T) {
		deps, cleanup := setupFavouritesTestDB(t)
		defer cleanup()

		book := &entities.Book{
			Title:      "Test Book",
			Author:     "Author",
			Highlights: []entities.Highlight{{Text: "Test highlight", IsFavorite: true}},
		}
		require.NoError(t, deps.booksRepo.SaveBook(book))

		controller := NewFavouritesController(deps.favRepo)
		router := gin.New()
		router.DELETE("/api/highlights/:id/favourite", controller.RemoveFavourite)

		w := httptest.NewRecorder()
		req, _ := http.NewRequest("DELETE", "/api/highlights/1/favourite", nil)
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		// Verify highlight is no longer a favourite
		highlight, err := deps.booksRepo.GetHighlightByID(1)
		require.NoError(t, err)
		assert.False(t, highlight.IsFavorite)
	})
}

func TestFavouritesController_FavouritesPage(t *testing.T) {
	deps, cleanup := setupFavouritesTestDB(t)
	defer cleanup()

	controller := NewFavouritesController(deps.favRepo)

	router := newTestRouter(t)
	router.GET("/favourites", controller.FavouritesPage)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/favourites", nil)
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "TEMPLATE:favourites")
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
