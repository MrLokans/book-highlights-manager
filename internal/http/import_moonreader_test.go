package http

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrlokans/assistant/internal/entities"
)

func TestMoonReaderHighlightsToBooks(t *testing.T) {
	highlights := []MoonReaderHighlight{
		{
			ID:             1,
			BookTitle:      "Test Book",
			Filename:       "/path/Test Book - Test Author.epub",
			HighlightColor: "-256",
			TimeMs:         1700000000000,
			Bookmark:       "Page 10",
			Note:           "My note",
			Original:       "Original text",
			Underline:      1,
			Strikethrough:  0,
		},
		{
			ID:             2,
			BookTitle:      "Test Book",
			Filename:       "/path/Test Book - Test Author.epub",
			HighlightColor: "-16711936",
			TimeMs:         1700001000000,
			Original:       "Another highlight",
			Strikethrough:  1,
		},
	}

	books := moonReaderHighlightsToBooks(highlights)

	require.Len(t, books, 1)

	book := books[0]
	assert.Equal(t, "Test Book", book.Title)
	assert.Equal(t, "Test Author", book.Author)
	assert.Len(t, book.Highlights, 2)

	// Check first highlight
	h1 := book.Highlights[0]
	assert.Equal(t, "Original text", h1.Text)
	assert.Equal(t, "My note", h1.Note)
	assert.Equal(t, entities.HighlightStyleUnderline, h1.Style)
	assert.Equal(t, "Page 10", h1.Chapter)
	assert.Equal(t, "1", h1.ExternalID)

	// Check second highlight
	h2 := book.Highlights[1]
	assert.Equal(t, "Another highlight", h2.Text)
	assert.Equal(t, entities.HighlightStyleStrikethrough, h2.Style)
}

func TestMoonReaderHighlightsToBooks_MultipleAuthors(t *testing.T) {
	highlights := []MoonReaderHighlight{
		{
			ID:        1,
			BookTitle: "Book A",
			Filename:  "/path/Book A - Author One.epub",
			Original:  "Highlight 1",
		},
		{
			ID:        2,
			BookTitle: "Book B",
			Filename:  "/path/Book B - Author Two.epub",
			Original:  "Highlight 2",
		},
	}

	books := moonReaderHighlightsToBooks(highlights)

	assert.Len(t, books, 2)

	// Find books by title
	var bookA, bookB *entities.Book
	for i := range books {
		switch books[i].Title {
		case "Book A":
			bookA = &books[i]
		case "Book B":
			bookB = &books[i]
		}
	}

	require.NotNil(t, bookA)
	require.NotNil(t, bookB)

	assert.Equal(t, "Author One", bookA.Author)
	assert.Equal(t, "Author Two", bookB.Author)
}
