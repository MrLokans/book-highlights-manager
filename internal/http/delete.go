package http

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/mrlokans/assistant/internal/audit"
	"github.com/mrlokans/assistant/internal/auth"
	"github.com/mrlokans/assistant/internal/entities"
)

// DeleteStore defines database operations for entity deletion.
type DeleteStore interface {
	GetBookByID(id uint) (*entities.Book, error)
	GetHighlightByID(id uint) (*entities.Highlight, error)
	DeleteBook(id uint) error
	DeleteBookPermanently(id uint) error
	DeleteHighlight(id uint) error
	DeleteHighlightPermanently(id uint) error
}

// DeleteController handles entity deletion endpoints.
type DeleteController struct {
	store        DeleteStore
	auditService *audit.Service
}

// NewDeleteController creates a delete controller.
func NewDeleteController(store DeleteStore, auditService *audit.Service) *DeleteController {
	return &DeleteController{store: store, auditService: auditService}
}

// DeleteBook performs a soft delete on a book (can be restored)
// DELETE /api/books/:id
func (dc *DeleteController) DeleteBook(c *gin.Context) {
	dc.deleteBook(c, dc.store.DeleteBook, false)
}

// DeleteBookPermanently performs a hard delete on a book (cannot be restored, blocks re-import)
// DELETE /api/books/:id/permanent
func (dc *DeleteController) DeleteBookPermanently(c *gin.Context) {
	dc.deleteBook(c, dc.store.DeleteBookPermanently, true)
}

// DeleteHighlight performs a soft delete on a highlight
// DELETE /api/highlights/:id
func (dc *DeleteController) DeleteHighlight(c *gin.Context) {
	dc.deleteHighlight(c, dc.store.DeleteHighlight, false)
}

// DeleteHighlightPermanently performs a hard delete on a highlight
// DELETE /api/highlights/:id/permanent
func (dc *DeleteController) DeleteHighlightPermanently(c *gin.Context) {
	dc.deleteHighlight(c, dc.store.DeleteHighlightPermanently, true)
}

func (dc *DeleteController) deleteBook(c *gin.Context, del func(uint) error, permanent bool) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	// Read the title for the audit log before the book is gone
	name := ""
	if book, _ := dc.store.GetBookByID(id); book != nil {
		name = book.Title
	}

	if err := del(id); err != nil {
		respondInternalError(c, err, "delete book")
		return
	}
	dc.logDelete(c, "book", id, name, permanent)

	message := "Book deleted"
	if permanent {
		message = "Book permanently deleted"
	}
	respondHTMXOrJSON(c, "delete-success", gin.H{"Type": "book", "Message": message})
}

func (dc *DeleteController) deleteHighlight(c *gin.Context, del func(uint) error, permanent bool) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	// Read the text and book ID before the highlight is gone
	text, bookID := "", uint(0)
	if highlight, _ := dc.store.GetHighlightByID(id); highlight != nil {
		text, bookID = highlight.Text, highlight.BookID
	}
	if len(text) > 50 {
		text = strings.ToValidUTF8(text[:50], "") + "..." // drops a letter cut in half
	}

	if err := del(id); err != nil {
		respondInternalError(c, err, "delete highlight")
		return
	}
	dc.logDelete(c, "highlight", id, text, permanent)

	message := "Highlight deleted"
	if permanent {
		message = "Highlight permanently deleted"
	}
	respondHTMXOrJSON(c, "delete-success", gin.H{"Type": "highlight", "Message": message, "BookID": bookID})
}

func (dc *DeleteController) logDelete(c *gin.Context, entityType string, id uint, name string, permanent bool) {
	if dc.auditService != nil {
		dc.auditService.LogDelete(auth.GetUserID(c), entityType, id, name, permanent)
	}
}
