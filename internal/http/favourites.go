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
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	if err := fc.store.SetHighlightFavourite(id, true); err != nil {
		respondInternalError(c, err, "add favourite")
		return
	}

	highlight, err := fc.store.GetHighlightByID(id)
	if err != nil {
		respondSuccess(c, "favourite added")
		return
	}

	if isHTMXRequest(c) {
		c.HTML(http.StatusOK, "favourite-button", highlight)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "favourite added", "highlight": highlight})
}

// RemoveFavourite removes a highlight from favourites.
// DELETE /api/highlights/:id/favourite
func (fc *FavouritesController) RemoveFavourite(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	if err := fc.store.SetHighlightFavourite(id, false); err != nil {
		respondInternalError(c, err, "remove favourite")
		return
	}

	highlight, err := fc.store.GetHighlightByID(id)
	if err != nil {
		respondSuccess(c, "favourite removed")
		return
	}

	if isHTMXRequest(c) {
		c.HTML(http.StatusOK, "favourite-button", highlight)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "favourite removed", "highlight": highlight})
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
