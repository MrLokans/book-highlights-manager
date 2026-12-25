package metadata

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrlokans/assistant/internal/covers"
	"github.com/mrlokans/assistant/internal/database/books"
	"github.com/mrlokans/assistant/internal/database/sources"
	syncdb "github.com/mrlokans/assistant/internal/database/sync"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/testutil"
)

type mockProvider struct {
	searchByISBNResult  *BookMetadata
	searchByISBNError   error
	searchByTitleResult *BookMetadata
	searchByTitleError  error
}

func (m *mockProvider) SearchByISBN(_ context.Context, _ string) (*BookMetadata, error) {
	return m.searchByISBNResult, m.searchByISBNError
}

func (m *mockProvider) SearchByTitle(_ context.Context, _, _ string) (*BookMetadata, error) {
	return m.searchByTitleResult, m.searchByTitleError
}

type mockBookUpdater struct {
	book                 *entities.Book
	getBookError         error
	updateError          error
	updatedFields        map[string]any
	booksMissingMetadata []entities.Book
}

func (m *mockBookUpdater) GetBookByID(_ uint) (*entities.Book, error) {
	if m.getBookError != nil {
		return nil, m.getBookError
	}
	return m.book, nil
}

func (m *mockBookUpdater) UpdateBookMetadata(_ uint, fields map[string]any) error {
	if m.updateError != nil {
		return m.updateError
	}
	m.updatedFields = fields
	if v, ok := fields["isbn"].(string); ok {
		m.book.ISBN = v
	}
	if v, ok := fields["cover_url"].(string); ok {
		m.book.CoverURL = v
	}
	if v, ok := fields["publisher"].(string); ok {
		m.book.Publisher = v
	}
	if v, ok := fields["publication_year"].(int); ok {
		m.book.PublicationYear = v
	}
	return nil
}

func (m *mockBookUpdater) GetBooksMissingMetadata() ([]entities.Book, error) {
	return m.booksMissingMetadata, nil
}

func TestEnrichBook_WithISBN(t *testing.T) {
	book := &entities.Book{
		ID:     1,
		Title:  "Effective Java",
		Author: "Joshua Bloch",
		ISBN:   "9780134685991",
	}

	provider := &mockProvider{
		searchByISBNResult: &BookMetadata{
			Title:           "Effective Java",
			Author:          "Joshua Bloch",
			ISBN:            "9780134685991",
			Publisher:       "Addison-Wesley",
			PublicationYear: 2018,
			CoverURL:        "https://covers.openlibrary.org/b/isbn/9780134685991-L.jpg",
		},
	}

	updater := &mockBookUpdater{book: book}
	enricher := NewEnricher(provider, updater)

	result, err := enricher.EnrichBook(context.Background(), 1)
	if err != nil {
		t.Fatalf("EnrichBook failed: %v", err)
	}

	if result.SearchMethod != "isbn" {
		t.Errorf("expected search method 'isbn', got %q", result.SearchMethod)
	}

	if result.Book.Publisher != "Addison-Wesley" {
		t.Errorf("expected publisher to be updated to 'Addison-Wesley', got %q", result.Book.Publisher)
	}

	if result.Book.PublicationYear != 2018 {
		t.Errorf("expected publication year 2018, got %d", result.Book.PublicationYear)
	}

	if len(result.FieldsUpdated) == 0 {
		t.Error("expected fields to be updated")
	}
}

func TestEnrichBook_FallbackToTitle(t *testing.T) {
	book := &entities.Book{
		ID:     1,
		Title:  "Clean Code",
		Author: "Robert Martin",
		// No ISBN
	}

	provider := &mockProvider{
		searchByTitleResult: &BookMetadata{
			Title:           "Clean Code",
			Author:          "Robert C. Martin",
			ISBN:            "9780132350884",
			Publisher:       "Prentice Hall",
			PublicationYear: 2008,
			CoverURL:        "https://covers.openlibrary.org/b/isbn/9780132350884-L.jpg",
		},
	}

	updater := &mockBookUpdater{book: book}
	enricher := NewEnricher(provider, updater)

	result, err := enricher.EnrichBook(context.Background(), 1)
	if err != nil {
		t.Fatalf("EnrichBook failed: %v", err)
	}

	if result.SearchMethod != "title" {
		t.Errorf("expected search method 'title', got %q", result.SearchMethod)
	}

	// ISBN should be updated since book didn't have one
	if result.Book.ISBN != "9780132350884" {
		t.Errorf("expected ISBN to be updated, got %q", result.Book.ISBN)
	}
}

func TestEnrichBook_SearchFailed(t *testing.T) {
	book := &entities.Book{
		ID:     1,
		Title:  "Unknown Book",
		Author: "Unknown Author",
	}

	provider := &mockProvider{
		searchByTitleError: errors.New("no results found"),
	}

	updater := &mockBookUpdater{book: book}
	enricher := NewEnricher(provider, updater)

	_, err := enricher.EnrichBook(context.Background(), 1)
	if err == nil {
		t.Error("expected error when search fails")
	}
}

func TestEnrichBookWithISBN(t *testing.T) {
	book := &entities.Book{
		ID:     1,
		Title:  "Some Book",
		Author: "Some Author",
	}

	provider := &mockProvider{
		searchByISBNResult: &BookMetadata{
			Title:           "Some Book",
			Publisher:       "Test Publisher",
			PublicationYear: 2020,
			CoverURL:        "https://example.com/cover.jpg",
		},
	}

	updater := &mockBookUpdater{book: book}
	enricher := NewEnricher(provider, updater)

	result, err := enricher.EnrichBookWithISBN(context.Background(), 1, "1234567890")
	if err != nil {
		t.Fatalf("EnrichBookWithISBN failed: %v", err)
	}

	if result.SearchMethod != "isbn" {
		t.Errorf("expected search method 'isbn', got %q", result.SearchMethod)
	}

	if result.Book.ISBN != "1234567890" {
		t.Errorf("expected ISBN '1234567890', got %q", result.Book.ISBN)
	}
}

func TestEnrichBookWithISBN_FallbackToTitle(t *testing.T) {
	book := &entities.Book{
		ID:     1,
		Title:  "Some Book",
		Author: "Some Author",
	}

	provider := &mockProvider{
		// ISBN search fails
		searchByISBNError: errors.New("ISBN not found"),
		// Title search succeeds
		searchByTitleResult: &BookMetadata{
			Title:           "Some Book",
			Author:          "Some Author",
			ISBN:            "9876543210",
			Publisher:       "Title Search Publisher",
			PublicationYear: 2021,
			CoverURL:        "https://example.com/title-cover.jpg",
		},
	}

	updater := &mockBookUpdater{book: book}
	enricher := NewEnricher(provider, updater)

	result, err := enricher.EnrichBookWithISBN(context.Background(), 1, "1234567890")
	if err != nil {
		t.Fatalf("EnrichBookWithISBN failed: %v", err)
	}

	// Should fall back to title search
	if result.SearchMethod != "title" {
		t.Errorf("expected search method 'title', got %q", result.SearchMethod)
	}

	// ISBN should be from title search result, not the provided one (since ISBN search failed)
	if result.Book.ISBN != "9876543210" {
		t.Errorf("expected ISBN from title search '9876543210', got %q", result.Book.ISBN)
	}

	if result.Book.Publisher != "Title Search Publisher" {
		t.Errorf("expected publisher 'Title Search Publisher', got %q", result.Book.Publisher)
	}
}

func TestEnrichBookWithISBN_DoesNotSaveISBNOnFailure(t *testing.T) {
	book := &entities.Book{
		ID:     1,
		Title:  "Some Book",
		Author: "Some Author",
	}

	provider := &mockProvider{
		// ISBN search fails
		searchByISBNError: errors.New("ISBN not found"),
		// Title search also fails
		searchByTitleError: errors.New("no results found"),
	}

	updater := &mockBookUpdater{book: book}
	enricher := NewEnricher(provider, updater)

	_, err := enricher.EnrichBookWithISBN(context.Background(), 1, "1234567890")
	if err == nil {
		t.Fatal("expected error when both searches fail")
	}

	// ISBN should NOT be saved when search fails
	if book.ISBN != "" {
		t.Errorf("ISBN should not be saved when search fails, got %q", book.ISBN)
	}
}

func TestBuildUpdates_OnlyEmptyFields(t *testing.T) {
	book := &entities.Book{
		ID:              1,
		Title:           "Test Book",
		Author:          "Test Author",
		Publisher:       "Existing Publisher", // Already has publisher
		PublicationYear: 2019,                 // Already has year
	}

	metadata := &BookMetadata{
		Publisher:       "New Publisher",     // Should NOT update - book already has one
		PublicationYear: 2020,                // Should NOT update - book already has one
		CoverURL:        "https://cover.jpg", // Should update - book doesn't have one
	}

	updates, fieldsUpdated := buildUpdates(book, metadata)

	if _, ok := updates["publisher"]; ok {
		t.Error("publisher should not be updated when book already has one")
	}

	if _, ok := updates["publication_year"]; ok {
		t.Error("publication year should not be updated when book already has one")
	}

	if updates["cover_url"] != "https://cover.jpg" {
		t.Error("cover URL should be updated")
	}

	found := false
	for _, f := range fieldsUpdated {
		if f == "cover_url" {
			found = true
		}
	}
	if !found {
		t.Error("cover_url should be in fieldsUpdated")
	}
}

func TestEnrichAllMissing(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := books.NewRepository(db, sources.NewRepository(db))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("image"))
	}))
	defer server.Close()

	stale := &entities.Book{Title: "Stale cover", CoverURL: server.URL + "/old.jpg"}
	bare := &entities.Book{Title: "Bare"}
	complete := &entities.Book{Title: "Complete", CoverURL: "url", Publisher: "Own", PublicationYear: 1999}
	for _, b := range []*entities.Book{stale, bare, complete} {
		require.NoError(t, repo.SaveBook(b))
	}
	cache, err := covers.NewCache(t.TempDir())
	require.NoError(t, err)
	cachedCover, err := cache.GetCover(stale.ID, stale.CoverURL)
	require.NoError(t, err)
	progress := syncdb.NewRepository(db)

	enricher := NewEnricher(&mockProvider{searchByTitleResult: &BookMetadata{
		CoverURL: server.URL + "/new.jpg", Publisher: "Pub", PublicationYear: 2020,
	}}, repo)
	enricher.SetCoverInvalidator(cache)
	enricher.SetProgressReporter(progress)

	result, err := enricher.EnrichAllMissing(context.Background())
	require.NoError(t, err)
	assert.Equal(t, &BulkEnrichmentResult{TotalBooks: 2, Enriched: 2}, result)

	for id, publisher := range map[uint]string{stale.ID: "Pub", bare.ID: "Pub", complete.ID: "Own"} {
		got, err := repo.GetBookByID(id)
		require.NoError(t, err)
		assert.Equal(t, publisher, got.Publisher, got.Title)
	}
	assert.NoFileExists(t, cachedCover, "the replaced cover leaves the cache")

	status, err := progress.GetSyncProgress()
	require.NoError(t, err)
	assert.Equal(t, entities.SyncStatusCompleted, status.Status)
}
