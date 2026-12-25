package favourites

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/testutil"
)

func createTestBook(t *testing.T, db *gorm.DB, title string) *entities.Book {
	t.Helper()
	book := &entities.Book{
		Title:  title,
		Author: "Test Author",
	}
	require.NoError(t, db.Create(book).Error)
	return book
}

func createTestHighlight(t *testing.T, db *gorm.DB, bookID uint, text string, isFavorite bool) *entities.Highlight {
	t.Helper()
	highlight := &entities.Highlight{
		BookID:        bookID,
		Text:          text,
		IsFavorite:    isFavorite,
		HighlightedAt: time.Now(),
	}
	require.NoError(t, db.Create(highlight).Error)
	return highlight
}

func TestRepository_GetFavouriteHighlights(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	book := createTestBook(t, db, "Test Book")
	createTestHighlight(t, db, book.ID, "Not favourite", false)
	createTestHighlight(t, db, book.ID, "Favourite 1", true)
	createTestHighlight(t, db, book.ID, "Favourite 2", true)

	highlights, total, err := repo.GetFavouriteHighlights(10, 0)

	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
	assert.Len(t, highlights, 2)
}

func TestRepository_GetFavouriteHighlights_Pagination(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	book := createTestBook(t, db, "Test Book")
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, text := range []string{"oldest", "older", "newer", "newest"} {
		require.NoError(t, db.Create(&entities.Highlight{
			BookID: book.ID, Text: text, IsFavorite: true, UpdatedAt: start.AddDate(0, 0, i),
		}).Error)
	}

	for offset, want := range map[int][]string{0: {"newest", "newer"}, 2: {"older", "oldest"}} {
		highlights, total, err := repo.GetFavouriteHighlights(2, offset)
		require.NoError(t, err)
		assert.Equal(t, int64(4), total)
		var texts []string
		for _, h := range highlights {
			texts = append(texts, h.Text)
		}
		assert.Equal(t, want, texts, "offset %d", offset)
	}
}

func TestRepository_GetHighlightByID_NotFound(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	_, err := repo.GetHighlightByID(999)

	assert.Error(t, err)
}
