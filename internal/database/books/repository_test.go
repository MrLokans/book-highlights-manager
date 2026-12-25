package books_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/mrlokans/assistant/internal/database"
	"github.com/mrlokans/assistant/internal/database/books"
	"github.com/mrlokans/assistant/internal/database/favourites"
	"github.com/mrlokans/assistant/internal/database/sources"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupRepo(t *testing.T) *books.Repository {
	t.Helper()
	dbPath := t.TempDir() + "/test_books.db"
	db, err := database.NewDatabase(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })

	sourcesRepo := sources.NewRepository(db.DB)
	return books.NewRepository(db.DB, sourcesRepo)
}

func TestRepository_SaveBook(t *testing.T) {
	t.Run("upserts existing book and merges highlights", func(t *testing.T) {
		repo := setupRepo(t)

		book := &entities.Book{
			Title:  "Upsert Book",
			Author: "Author",
			Highlights: []entities.Highlight{
				{Text: "highlight 1", HighlightedAt: time.Now()},
			},
		}
		require.NoError(t, repo.SaveBook(book))
		origID := book.ID

		// Save again with new highlight
		book2 := &entities.Book{
			Title:  "Upsert Book",
			Author: "Author",
			Highlights: []entities.Highlight{
				{Text: "highlight 1", HighlightedAt: book.Highlights[0].HighlightedAt},
				{Text: "highlight 2", HighlightedAt: time.Now()},
			},
		}
		require.NoError(t, repo.SaveBook(book2))
		assert.Equal(t, origID, book2.ID)

		retrieved, err := repo.GetBookByID(origID)
		require.NoError(t, err)
		assert.Len(t, retrieved.Highlights, 2)
	})

	t.Run("resolves source by name", func(t *testing.T) {
		repo := setupRepo(t)

		book := &entities.Book{
			Title:  "Source Book",
			Author: "Author",
			Source: entities.Source{Name: "kindle"},
		}
		require.NoError(t, repo.SaveBook(book))
		assert.NotZero(t, book.SourceID)
	})

	t.Run("skips permanently deleted highlights and resolves highlight sources on re-import", func(t *testing.T) {
		repo := setupRepo(t)
		at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		highlights := func() []entities.Highlight {
			return []entities.Highlight{
				{Text: "keep", HighlightedAt: at, Source: entities.Source{Name: "kindle"}},
				{Text: "gone", HighlightedAt: at, Source: entities.Source{Name: "kindle"}},
			}
		}

		book := &entities.Book{Title: "Del HL", Author: "Author", Highlights: highlights()}
		require.NoError(t, repo.SaveBook(book))
		require.NoError(t, repo.DeleteHighlightPermanently(book.Highlights[1].ID))

		require.NoError(t, repo.SaveBook(&entities.Book{Title: "Del HL", Author: "Author", Highlights: highlights()}))

		retrieved, err := repo.GetBookByID(book.ID)
		require.NoError(t, err)
		require.Len(t, retrieved.Highlights, 1)
		assert.Equal(t, "keep", retrieved.Highlights[0].Text)
		assert.NotZero(t, retrieved.Highlights[0].SourceID)
	})

	t.Run("imports and re-imports a book with more highlights than SQLite's parameter limit", func(t *testing.T) {
		repo := setupRepo(t)
		highlights := func() []entities.Highlight {
			hs := make([]entities.Highlight, 3000)
			for i := range hs {
				hs[i] = entities.Highlight{Text: fmt.Sprint(i), HighlightedAt: time.Unix(0, 0)}
			}
			return hs
		}

		require.NoError(t, repo.SaveBook(&entities.Book{Title: "Big", Author: "Author", Highlights: highlights()}))
		require.NoError(t, repo.SaveBook(&entities.Book{Title: "Big", Author: "Author", Highlights: highlights()}))

		saved, err := repo.GetAllBooks()
		require.NoError(t, err)
		require.Len(t, saved, 1)
		assert.Len(t, saved[0].Highlights, 3000)
	})

	t.Run("skips permanently deleted book", func(t *testing.T) {
		repo := setupRepo(t)

		book := &entities.Book{Title: "Delete Me", Author: "Author"}
		require.NoError(t, repo.SaveBook(book))
		require.NoError(t, repo.DeleteBookPermanently(book.ID))

		// Try to save again — should be silently skipped
		book2 := &entities.Book{Title: "Delete Me", Author: "Author"}
		require.NoError(t, repo.SaveBook(book2))
		assert.Zero(t, book2.ID)
	})

	t.Run("re-import keeps enriched metadata and created_at", func(t *testing.T) {
		repo := setupRepo(t)
		highlightedAt := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)

		book := &entities.Book{Title: "Enriched", Author: "Author", Highlights: []entities.Highlight{{Text: "h1", HighlightedAt: highlightedAt}}}
		require.NoError(t, repo.SaveBook(book))
		require.NoError(t, repo.UpdateBookMetadata(book.ID, map[string]any{
			"cover_url": "http://cover", "publisher": "Pub", "isbn": "123", "publication_year": 2001,
		}))
		original, err := repo.GetBookByID(book.ID)
		require.NoError(t, err)

		reimport := &entities.Book{Title: "Enriched", Author: "Author", Highlights: []entities.Highlight{
			{Text: "h1", HighlightedAt: highlightedAt},
			{Text: "h2", HighlightedAt: highlightedAt},
		}}
		require.NoError(t, repo.SaveBook(reimport))

		got, err := repo.GetBookByID(book.ID)
		require.NoError(t, err)
		assert.Equal(t, "http://cover", got.CoverURL)
		assert.Equal(t, "Pub", got.Publisher)
		assert.Equal(t, "123", got.ISBN)
		assert.Equal(t, 2001, got.PublicationYear)
		assert.True(t, original.CreatedAt.Equal(got.CreatedAt), "created_at changed: %v -> %v", original.CreatedAt, got.CreatedAt)
		assert.Len(t, got.Highlights, 2)
	})

	t.Run("re-import overwrites metadata the source does provide", func(t *testing.T) {
		repo := setupRepo(t)

		book := &entities.Book{Title: "Cover", Author: "Author", CoverURL: "http://old"}
		require.NoError(t, repo.SaveBook(book))
		require.NoError(t, repo.SaveBook(&entities.Book{Title: "Cover", Author: "Author", CoverURL: "http://new"}))

		got, err := repo.GetBookByID(book.ID)
		require.NoError(t, err)
		assert.Equal(t, "http://new", got.CoverURL)
	})
}

func TestRepository_SaveBook_ReimportKeepsFavourite(t *testing.T) {
	repo := setupListRepo(t)
	highlight := entities.Highlight{Text: "h", HighlightedAt: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)}
	newBook := func() *entities.Book {
		return &entities.Book{Title: "Fav", Author: "Author", Highlights: []entities.Highlight{highlight}}
	}
	book := newBook()
	require.NoError(t, repo.SaveBook(book))
	require.NoError(t, favourites.NewRepository(getDB(t)).SetHighlightFavourite(book.Highlights[0].ID, true))

	require.NoError(t, repo.SaveBook(newBook()))

	got, err := repo.GetBookByID(book.ID)
	require.NoError(t, err)
	require.Len(t, got.Highlights, 1)
	assert.True(t, got.Highlights[0].IsFavorite)
}

func TestRepository_SaveBook_UndatedDeletionSurvivesDatedReimport(t *testing.T) {
	repo := setupRepo(t)
	newBook := func(at time.Time) *entities.Book {
		return &entities.Book{Title: "Undated", Author: "Author", Highlights: []entities.Highlight{{Text: "gone", LocationValue: 7, HighlightedAt: at}}}
	}
	book := newBook(time.Time{})
	require.NoError(t, repo.SaveBook(book))
	require.NoError(t, repo.DeleteHighlightPermanently(book.Highlights[0].ID))

	require.NoError(t, repo.SaveBook(newBook(time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC))))

	got, err := repo.GetBookByID(book.ID)
	require.NoError(t, err)
	assert.Empty(t, got.Highlights)
}

func TestRepository_ImportBook_CountsOnlyNewHighlights(t *testing.T) {
	repo := setupRepo(t)
	at := time.Now()
	newBook := func(texts ...string) *entities.Book {
		b := &entities.Book{Title: "Count Book", Author: "Author"}
		for _, txt := range texts {
			b.Highlights = append(b.Highlights, entities.Highlight{Text: txt, HighlightedAt: at})
		}
		return b
	}

	added, err := repo.ImportBook(newBook("a", "b"))
	require.NoError(t, err)
	assert.Equal(t, 2, added, "first import adds everything")

	added, err = repo.ImportBook(newBook("a", "b"))
	require.NoError(t, err)
	assert.Equal(t, 0, added, "re-import adds nothing")

	added, err = repo.ImportBook(newBook("a", "b", "c"))
	require.NoError(t, err)
	assert.Equal(t, 1, added, "only the new highlight counts")
}

func TestRepository_ImportBook_ReimportCarriesStoredDate(t *testing.T) {
	repo := setupRepo(t)
	added := time.Date(2024, 3, 5, 12, 0, 0, 0, time.UTC)
	require.NoError(t, repo.SaveBook(&entities.Book{Title: "Old", Author: "Author", CreatedAt: added}))

	again := &entities.Book{Title: "Old", Author: "Author"}
	require.NoError(t, repo.SaveBook(again))
	assert.True(t, again.CreatedAt.Equal(added), "got %s", again.CreatedAt)
}

func TestRepository_GetBookByID_ReturnsAllHighlights(t *testing.T) {
	repo := setupRepo(t)

	book := &entities.Book{
		Title:  "Many Highlights",
		Author: "Author",
	}
	for i := 0; i < 22; i++ {
		book.Highlights = append(book.Highlights, entities.Highlight{
			Text:          fmt.Sprintf("Highlight %d", i+1),
			LocationType:  entities.LocationTypePage,
			LocationValue: i + 1,
			HighlightedAt: time.Now().Add(-time.Duration(i) * time.Hour),
		})
	}
	require.NoError(t, repo.SaveBook(book))

	retrieved, err := repo.GetBookByID(book.ID)
	require.NoError(t, err)
	assert.Len(t, retrieved.Highlights, 22, "GetBookByID must return all highlights, not just 1")
}

func TestRepository_SearchBooks(t *testing.T) {
	repo := setupRepo(t)

	require.NoError(t, repo.SaveBook(&entities.Book{Title: "Go Programming", Author: "Author"}))
	require.NoError(t, repo.SaveBook(&entities.Book{Title: "Python Cookbook", Author: "Author"}))

	results, err := repo.SearchBooks("Go")
	require.NoError(t, err)
	assert.Len(t, results, 1)
	assert.Equal(t, "Go Programming", results[0].Title)
}

func TestRepository_DeleteBook(t *testing.T) {
	for _, tt := range []struct {
		name     string
		remove   func(*books.Repository, uint) error
		wantInDB int64
	}{
		{"soft", (*books.Repository).DeleteBook, 1},
		{"permanent", (*books.Repository).DeleteBookPermanently, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := setupListRepo(t)
			db := getDB(t)
			book := &entities.Book{Title: "Delete", Author: "Author", Highlights: []entities.Highlight{{Text: "h"}}}
			require.NoError(t, repo.SaveBook(book))

			require.NoError(t, tt.remove(repo, book.ID))

			_, err := repo.GetBookByID(book.ID)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = repo.GetHighlightByID(book.Highlights[0].ID)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)

			for _, model := range []any{&entities.Book{}, &entities.Highlight{}} {
				var rows int64
				require.NoError(t, db.Unscoped().Model(model).Count(&rows).Error)
				assert.Equal(t, tt.wantInDB, rows, "%T rows left", model)
			}
		})
	}
}

func TestRepository_GetBooksMissingMetadata(t *testing.T) {
	repo := setupRepo(t)

	for _, b := range []entities.Book{
		{Title: "No cover", Publisher: "Pub", PublicationYear: 2020},
		{Title: "No publisher", CoverURL: "url", PublicationYear: 2020},
		{Title: "No year", CoverURL: "url", Publisher: "Pub"},
		{Title: "Complete", CoverURL: "url", Publisher: "Pub", PublicationYear: 2020},
	} {
		require.NoError(t, repo.SaveBook(&b))
	}

	missing, err := repo.GetBooksMissingMetadata()
	require.NoError(t, err)

	var titles []string
	for _, b := range missing {
		titles = append(titles, b.Title)
	}
	assert.ElementsMatch(t, []string{"No cover", "No publisher", "No year"}, titles)
}

func TestRepository_Highlights(t *testing.T) {
	repo := setupListRepo(t)

	book := &entities.Book{
		Title:      "Highlight Book",
		Author:     "Author",
		Highlights: []entities.Highlight{{Text: "test highlight"}},
	}
	require.NoError(t, repo.SaveBook(book))

	t.Run("GetHighlightByID", func(t *testing.T) {
		h, err := repo.GetHighlightByID(book.Highlights[0].ID)
		require.NoError(t, err)
		assert.Equal(t, "test highlight", h.Text)
	})

	t.Run("DeleteHighlight soft deletes", func(t *testing.T) {
		id := book.Highlights[0].ID
		require.NoError(t, repo.DeleteHighlight(id))

		_, err := repo.GetHighlightByID(id)
		require.ErrorIs(t, err, gorm.ErrRecordNotFound)
		assert.NoError(t, getDB(t).Unscoped().First(&entities.Highlight{}, id).Error, "the row stays")
	})
}
