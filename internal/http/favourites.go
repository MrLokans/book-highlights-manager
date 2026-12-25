package http

import (
	"net/http"

	favouritesdb "github.com/mrlokans/assistant/internal/database/favourites"

	"github.com/gin-gonic/gin"
)

// FavouritesController handles favourite toggling endpoints.
type FavouritesController struct {
	store *favouritesdb.Repository
}

// NewFavouritesController creates a favourites controller.
func NewFavouritesController(store *favouritesdb.Repository) *FavouritesController {
	return &FavouritesController{store: store}
}

// AddFavourite marks a highlight as favourite.
// POST /api/highlights/:id/favourite
func (fc *FavouritesController) AddFavourite(c *gin.Context) {
	fc.setFavourite(c, true, "favourite added")
}

// RemoveFavourite removes a highlight from favourites.
// DELETE /api/highlights/:id/favourite
func (fc *FavouritesController) RemoveFavourite(c *gin.Context) {
	fc.setFavourite(c, false, "favourite removed")
}

func (fc *FavouritesController) setFavourite(c *gin.Context, favourite bool, message string) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	if err := fc.store.SetHighlightFavourite(id, favourite); err != nil {
		respondInternalError(c, err, "set favourite")
		return
	}

	highlight, err := fc.store.GetHighlightByID(id)
	if err != nil {
		respondSuccess(c, message)
		return
	}

	if isHTMXRequest(c) {
		c.HTML(http.StatusOK, "favourite-button", highlight)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": message, "highlight": highlight})
}

// FavouritesPage renders the favourites page.
// GET /favourites
func (fc *FavouritesController) FavouritesPage(c *gin.Context) {
	highlights, total, err := fc.store.GetFavouriteHighlights(100, 0)
	if err != nil {
		respondInternalError(c, err, "load favourites page")
		return
	}

	RenderPage(c, http.StatusOK, "favourites", gin.H{
		"ActivePage": "favourites",
		"Highlights": highlights,
		"Total":      total,
		"Limit":      100,
		"Offset":     0,
	})
}
