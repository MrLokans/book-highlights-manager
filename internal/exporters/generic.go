package exporters

import (
	"fmt"
	"strings"

	"github.com/mrlokans/assistant/internal/entities"
)

// BookReader provides read-only access to books and highlights.
// Use this interface when you only need to query books without exporting.
type BookReader interface {
	GetAllBooks() ([]entities.Book, error)
	GetBookByID(id uint) (*entities.Book, error)
	GetBookByTitleAndAuthor(title, author string) (*entities.Book, error)
	SearchBooks(query string) ([]entities.Book, error)
}

// BookExporter handles exporting books to storage (database + files).
// Use this interface when you need to persist books.
type BookExporter interface {
	Export(books []entities.Book) (ExportResult, error)
}

// ExportResult contains the outcome of an export operation.
type ExportResult struct {
	BooksProcessed      int `json:"books_processed"`
	HighlightsProcessed int `json:"highlights_processed"`
	HighlightsAdded     int `json:"highlights_added"` // not already in the library
	BooksFailed         int `json:"books_failed"`
	HighlightsFailed    int `json:"highlights_failed"`

	FailedTitles []string `json:"-"`
}

func (r *ExportResult) addFailure(title string) {
	r.BooksFailed++
	r.FailedTitles = append(r.FailedTitles, title)
}

// Failures returns an error naming the books that failed, or nil if all went through.
func (r ExportResult) Failures() error {
	if len(r.FailedTitles) == 0 {
		return nil
	}
	return fmt.Errorf("failed books: %s", SummarizeTitles(r.FailedTitles))
}

// SummarizeTitles lists up to three titles, so status messages stay short.
func SummarizeTitles(titles []string) string {
	const limit = 3
	if len(titles) <= limit {
		return strings.Join(titles, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(titles[:limit], ", "), len(titles)-limit)
}
