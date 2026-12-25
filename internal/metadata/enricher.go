// Package metadata enriches book records with data from external APIs.
package metadata

import (
	"context"
	"fmt"
	"slices"

	"github.com/mrlokans/assistant/internal/covers"
	syncdb "github.com/mrlokans/assistant/internal/database/sync"

	"github.com/mrlokans/assistant/internal/entities"
)

// Provider defines the interface for fetching book metadata.
type Provider interface {
	SearchByISBN(ctx context.Context, isbn string) (*BookMetadata, error)
	SearchByTitle(ctx context.Context, title, author string) (*BookMetadata, error)
}

// BookUpdater defines the interface for updating books in the database.
type BookUpdater interface {
	GetBookByID(id uint) (*entities.Book, error)
	UpdateBookMetadata(id uint, fields map[string]any) error
	GetBooksMissingMetadata() ([]entities.Book, error)
}

// EnrichmentResult contains the result of an enrichment operation.
type EnrichmentResult struct {
	Book          *entities.Book `json:"book"`
	FieldsUpdated []string       `json:"fields_updated"`
	Source        string         `json:"source"`
	SearchMethod  string         `json:"search_method"` // "isbn" or "title"
}

// Enricher handles book metadata enrichment from external sources.
type Enricher struct {
	provider         Provider
	db               BookUpdater
	coverInvalidator *covers.Cache
	progressReporter *syncdb.Repository
}

// NewEnricher creates a new Enricher with the given metadata provider and database.
func NewEnricher(provider Provider, db BookUpdater) *Enricher {
	return &Enricher{
		provider: provider,
		db:       db,
	}
}

// SetCoverInvalidator sets the cover cache invalidator (optional).
func (e *Enricher) SetCoverInvalidator(invalidator *covers.Cache) {
	e.coverInvalidator = invalidator
}

// SetProgressReporter sets the progress reporter for bulk operations (optional).
func (e *Enricher) SetProgressReporter(reporter *syncdb.Repository) {
	e.progressReporter = reporter
}

// EnrichBook fetches metadata for a book and updates it in the database.
// It tries the book's ISBN first (if it has one), then falls back to title+author search.
func (e *Enricher) EnrichBook(ctx context.Context, bookID uint) (*EnrichmentResult, error) {
	book, err := e.db.GetBookByID(bookID)
	if err != nil {
		return nil, fmt.Errorf("get book: %w", err)
	}
	return e.enrich(ctx, book, book.ISBN)
}

// EnrichBookWithISBN is EnrichBook with a given ISBN, which is saved to the book if the lookup finds it.
func (e *Enricher) EnrichBookWithISBN(ctx context.Context, bookID uint, isbn string) (*EnrichmentResult, error) {
	book, err := e.db.GetBookByID(bookID)
	if err != nil {
		return nil, fmt.Errorf("get book: %w", err)
	}
	return e.enrich(ctx, book, isbn)
}

func (e *Enricher) enrich(ctx context.Context, book *entities.Book, isbn string) (*EnrichmentResult, error) {
	var metadata *BookMetadata
	var err error
	searchMethod := "isbn"

	if isbn != "" {
		// An error here only means falling back to the title search.
		metadata, _ = e.provider.SearchByISBN(ctx, isbn)
	}
	if metadata == nil {
		metadata, err = e.provider.SearchByTitle(ctx, book.Title, book.Author)
		if err != nil {
			return nil, fmt.Errorf("metadata search failed: %w", err)
		}
		searchMethod = "title"
	}

	updates, fieldsUpdated := buildUpdates(book, metadata)

	// The ISBN that found the book replaces the stored one
	if searchMethod == "isbn" && book.ISBN != isbn {
		updates["isbn"] = isbn
		if !slices.Contains(fieldsUpdated, "isbn") {
			fieldsUpdated = append(fieldsUpdated, "isbn")
		}
	}

	if len(fieldsUpdated) > 0 {
		if _, ok := updates["cover_url"]; ok && e.coverInvalidator != nil {
			_ = e.coverInvalidator.InvalidateCover(book.ID)
		}

		if err := e.db.UpdateBookMetadata(book.ID, updates); err != nil {
			return nil, fmt.Errorf("update book metadata: %w", err)
		}

		book, err = e.db.GetBookByID(book.ID)
		if err != nil {
			return nil, fmt.Errorf("refresh book: %w", err)
		}
	}

	return &EnrichmentResult{
		Book:          book,
		FieldsUpdated: fieldsUpdated,
		Source:        "openlibrary",
		SearchMethod:  searchMethod,
	}, nil
}

// BulkEnrichmentResult contains the summary of a bulk enrichment operation.
type BulkEnrichmentResult struct {
	TotalBooks int      `json:"total_books"`
	Enriched   int      `json:"enriched"`
	Failed     int      `json:"failed"`
	Skipped    int      `json:"skipped"`
	Errors     []string `json:"errors,omitempty"`
}

// EnrichAllMissing enriches all books that are missing metadata (cover, publisher, or year).
func (e *Enricher) EnrichAllMissing(ctx context.Context) (*BulkEnrichmentResult, error) {
	// Check if a sync is already running (and isn't stale)
	if e.progressReporter != nil {
		running, err := e.progressReporter.IsSyncRunning()
		if err != nil {
			return nil, fmt.Errorf("check sync status: %w", err)
		}
		if running {
			return nil, fmt.Errorf("metadata sync is already in progress")
		}
	}

	books, err := e.db.GetBooksMissingMetadata()
	if err != nil {
		return nil, fmt.Errorf("get books missing metadata: %w", err)
	}

	result := &BulkEnrichmentResult{
		TotalBooks: len(books),
	}

	// Start progress tracking
	if e.progressReporter != nil {
		if err := e.progressReporter.StartSync(len(books)); err != nil {
			return nil, fmt.Errorf("start sync progress: %w", err)
		}
	}

	for i, book := range books {
		select {
		case <-ctx.Done():
			result.Errors = append(result.Errors, "operation cancelled")
			e.reportComplete(false, "operation cancelled")
			return result, ctx.Err()
		default:
		}

		e.reportProgress(i, result, book.Title)

		enrichResult, err := e.EnrichBook(ctx, book.ID)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", book.Title, err))
			continue
		}

		if len(enrichResult.FieldsUpdated) > 0 {
			result.Enriched++
		} else {
			result.Skipped++
		}
	}

	errorMsg := ""
	if len(result.Errors) > 0 {
		errorMsg = fmt.Sprintf("%d errors occurred", len(result.Errors))
	}
	e.reportComplete(result.Failed == 0, errorMsg)

	return result, nil
}

func (e *Enricher) reportProgress(i int, result *BulkEnrichmentResult, title string) {
	if e.progressReporter != nil {
		_ = e.progressReporter.UpdateProgress(i, result.Enriched, result.Failed, result.Skipped, title)
	}
}

func (e *Enricher) reportComplete(success bool, msg string) {
	if e.progressReporter != nil {
		_ = e.progressReporter.CompleteSync(success, msg)
	}
}

// buildUpdates returns the columns to update, and their names in a stable order:
// fields the book lacks, plus the cover when it differs.
func buildUpdates(book *entities.Book, metadata *BookMetadata) (map[string]any, []string) {
	updates := map[string]any{}
	var fieldsUpdated []string
	set := func(field string, value any) {
		updates[field] = value
		fieldsUpdated = append(fieldsUpdated, field)
	}

	if book.ISBN == "" && metadata.ISBN != "" {
		set("isbn", metadata.ISBN)
	}
	if metadata.CoverURL != "" && book.CoverURL != metadata.CoverURL {
		set("cover_url", metadata.CoverURL)
	}
	if book.Publisher == "" && metadata.Publisher != "" {
		set("publisher", metadata.Publisher)
	}
	if book.PublicationYear == 0 && metadata.PublicationYear > 0 {
		set("publication_year", metadata.PublicationYear)
	}

	return updates, fieldsUpdated
}
