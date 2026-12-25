package exporters

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrlokans/assistant/internal/database"
	"github.com/mrlokans/assistant/internal/database/books"
	"github.com/mrlokans/assistant/internal/database/sources"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- GenerateMarkdown Tests ---

func TestGenerateMarkdown(t *testing.T) {
	t.Run("generates basic markdown with frontmatter", func(t *testing.T) {
		book := &entities.Book{
			Title:  "Test Book",
			Author: "Test Author",
			Source: entities.Source{Name: "kindle"},
		}

		markdown := GenerateMarkdown(book)

		assert.Contains(t, markdown, "---")
		assert.Contains(t, markdown, "title: \"Test Book\"")
		assert.Contains(t, markdown, "author: \"Test Author\"")
		assert.Contains(t, markdown, "content_source: kindle")
		assert.Contains(t, markdown, "content_type: book_highlights")
		assert.Contains(t, markdown, "tags: [")
		assert.Contains(t, markdown, "## Highlights")
	})

	t.Run("created_at is the day the book was added", func(t *testing.T) {
		book := &entities.Book{Title: "Date Book", CreatedAt: time.Date(2024, 3, 5, 12, 0, 0, 0, time.Local)}
		assert.Contains(t, GenerateMarkdown(book), "created_at: 2024-03-05\n")
	})

	t.Run("created_at is today for a book that was never stored", func(t *testing.T) {
		today := time.Now().Format("2006-01-02")
		assert.Contains(t, GenerateMarkdown(&entities.Book{Title: "New"}), "created_at: "+today)
	})
}

func TestGenerateMarkdown_Contains(t *testing.T) {
	at := time.Date(2024, 6, 15, 14, 30, 0, 0, time.UTC)
	tests := []struct {
		name string
		book entities.Book
		want []string
	}{
		{"unknown source", entities.Book{Title: "T"}, []string{"content_source: unknown"}},
		{"timestamp", entities.Book{Highlights: []entities.Highlight{{Text: "text", HighlightedAt: at}}}, []string{"> [!quote] 2024-06-15 14:30\n> text"}},
		{"no date", entities.Book{Highlights: []entities.Highlight{{Text: "text"}}}, []string{"> [!quote] (no date)"}},
		{"note", entities.Book{Highlights: []entities.Highlight{{Text: "text", Note: "my note"}}}, []string{"> text", "**Note:** my note"}},
		{"note without text", entities.Book{Highlights: []entities.Highlight{{Note: "only note"}}}, []string{"**Note:** only note"}},
		{"escapes quotes", entities.Book{Title: `A "B" <C>`, Author: `D "E"`}, []string{`title: "A \"B\" <C>"`, `author: "D \"E\""`}},
		{"multiline text", entities.Book{Highlights: []entities.Highlight{{Text: "1\n2\n3"}}}, []string{"> 1\n> 2\n> 3"}},
		{"every highlight", entities.Book{Highlights: []entities.Highlight{{Text: "first"}, {Text: "second"}}}, []string{"> first", "> second"}},
		{"keeps markdown in text", entities.Book{Highlights: []entities.Highlight{{Text: "*bold* and `code`"}}}, []string{"*bold* and `code`"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, want := range tt.want {
				assert.Contains(t, GenerateMarkdown(&tt.book), want)
			}
		})
	}
}

// --- MarkdownExporter Tests ---

func TestMarkdownExporter(t *testing.T) {
	t.Run("Export creates export directory and files", func(t *testing.T) {
		// Create temp directory
		tempDir := t.TempDir()

		exporter := NewMarkdownExporter(tempDir)

		books := []entities.Book{
			{
				Title:  "Export Test Book",
				Author: "Export Author",
				Source: entities.Source{Name: "kindle"},
				Highlights: []entities.Highlight{
					{Text: "A highlight"},
				},
			},
		}

		result, err := exporter.Export(books)
		require.NoError(t, err)

		assert.Equal(t, 1, result.BooksProcessed)
		assert.Equal(t, 1, result.HighlightsProcessed)
		assert.Equal(t, 0, result.BooksFailed)

		// Verify file was created
		expectedPath := filepath.Join(tempDir, "kindle", "Export Test Book.md")
		_, err = os.Stat(expectedPath)
		assert.NoError(t, err)

		// Verify file content
		content, err := os.ReadFile(expectedPath) //nolint:gosec // G304: test code, path from test fixture
		require.NoError(t, err)
		assert.Contains(t, string(content), "title: \"Export Test Book\"")
		assert.Contains(t, string(content), "author: \"Export Author\"")
	})

	t.Run("Export creates source directories other users can enter", func(t *testing.T) {
		// A sync daemon running as another user (Syncthing) must be able to
		// traverse every directory, or its watcher fails for the whole vault.
		tempDir := t.TempDir()
		exporter := NewMarkdownExporter(tempDir)

		_, err := exporter.Export([]entities.Book{
			{Title: "Perm Book", Author: "Author", Source: entities.Source{Name: "moonreader"}},
		})
		require.NoError(t, err)

		info, err := os.Stat(filepath.Join(tempDir, "moonreader"))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o005), info.Mode().Perm()&0o005,
			"source dir must be readable and traversable by others, got %v", info.Mode().Perm())
	})

	t.Run("Export uses unknown folder for books without source", func(t *testing.T) {
		tempDir := t.TempDir()
		exporter := NewMarkdownExporter(tempDir)

		books := []entities.Book{
			{
				Title:  "No Source Book",
				Author: "Author",
			},
		}

		_, err := exporter.Export(books)
		require.NoError(t, err)

		expectedPath := filepath.Join(tempDir, "unknown", "No Source Book.md")
		_, err = os.Stat(expectedPath)
		assert.NoError(t, err)
	})

	t.Run("Export handles multiple books", func(t *testing.T) {
		tempDir := t.TempDir()
		exporter := NewMarkdownExporter(tempDir)

		books := []entities.Book{
			{Title: "Book 1", Author: "Author 1", Source: entities.Source{Name: "kindle"}},
			{Title: "Book 2", Author: "Author 2", Source: entities.Source{Name: "apple_books"}},
			{Title: "Book 3", Author: "Author 3", Source: entities.Source{Name: "kindle"}},
		}

		result, err := exporter.Export(books)
		require.NoError(t, err)

		assert.Equal(t, 3, result.BooksProcessed)

		// Verify files created
		assert.FileExists(t, filepath.Join(tempDir, "kindle", "Book 1.md"))
		assert.FileExists(t, filepath.Join(tempDir, "apple_books", "Book 2.md"))
		assert.FileExists(t, filepath.Join(tempDir, "kindle", "Book 3.md"))
	})

	t.Run("Export counts highlights correctly", func(t *testing.T) {
		tempDir := t.TempDir()
		exporter := NewMarkdownExporter(tempDir)

		books := []entities.Book{
			{
				Title:  "Many Highlights",
				Author: "Author",
				Highlights: []entities.Highlight{
					{Text: "Highlight 1"},
					{Text: "Highlight 2"},
					{Text: "Highlight 3"},
				},
			},
		}

		result, err := exporter.Export(books)
		require.NoError(t, err)

		assert.Equal(t, 3, result.HighlightsProcessed)
	})

	t.Run("Export resets result state between calls", func(t *testing.T) {
		tempDir := t.TempDir()
		exporter := NewMarkdownExporter(tempDir)

		books1 := []entities.Book{{Title: "Book 1", Author: "Author"}}
		result1, err := exporter.Export(books1)
		require.NoError(t, err)
		assert.Equal(t, 1, result1.BooksProcessed)

		books2 := []entities.Book{{Title: "Book 2", Author: "Author"}}
		result2, err := exporter.Export(books2)
		require.NoError(t, err)
		assert.Equal(t, 1, result2.BooksProcessed) // Should be 1, not 2
	})
}

// --- DatabaseMarkdownExporter Tests ---

func setupTestDatabase(t *testing.T) (*books.Repository, func()) {
	t.Helper()
	dbPath := t.TempDir() + "/test_exporter.db"
	db, err := database.NewDatabase(dbPath)
	require.NoError(t, err)

	sourcesRepo := sources.NewRepository(db.DB)
	booksRepo := books.NewRepository(db.DB, sourcesRepo)

	cleanup := func() {
		db.Close()
	}
	return booksRepo, cleanup
}

// blockedBook returns a book whose note can't be written: a directory has its name.
func blockedBook(t *testing.T, exportDir string) entities.Book {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(exportDir, "kindle", "Blocked.md"), 0750))
	return entities.Book{Title: "Blocked", Author: "A", Source: entities.Source{Name: "kindle"}, Highlights: []entities.Highlight{{Text: "x"}}}
}

func TestMarkdownExporter_ContinuesPastFailingBook(t *testing.T) {
	dir := t.TempDir()
	good := entities.Book{Title: "Good", Author: "A", Source: entities.Source{Name: "kindle"}, Highlights: []entities.Highlight{{Text: "y"}}}

	result, err := NewMarkdownExporter(dir).Export([]entities.Book{blockedBook(t, dir), good})

	require.NoError(t, err)
	assert.Equal(t, 1, result.BooksProcessed)
	assert.Equal(t, 1, result.HighlightsProcessed)
	assert.Equal(t, 1, result.BooksFailed)
	assert.FileExists(t, filepath.Join(dir, "kindle", "Good.md"))
}

func TestGenerateMarkdown_SortsTags(t *testing.T) {
	book := &entities.Book{Title: "T", Tags: []entities.Tag{{Name: "zen"}, {Name: "art"}, {Name: "code"}, {Name: "maps"}}}
	assert.Contains(t, GenerateMarkdown(book), "tags: [art, books, code, highlights, maps, zen]\n")
}

func TestDatabaseMarkdownExporter_ReportsUnwrittenBook(t *testing.T) {
	repo, cleanup := setupTestDatabase(t)
	defer cleanup()
	dir := t.TempDir()

	result, err := NewDatabaseMarkdownExporter(repo, dir).Export([]entities.Book{blockedBook(t, dir)})

	require.NoError(t, err)
	assert.Equal(t, 1, result.BooksProcessed, "saved to the database")
	assert.Equal(t, 1, result.BooksFailed, "note not written")
}

func TestDatabaseMarkdownExporter(t *testing.T) {
	t.Run("Export saves to database and exports markdown", func(t *testing.T) {
		repo, cleanup := setupTestDatabase(t)
		defer cleanup()

		tempDir := t.TempDir()
		exporter := NewDatabaseMarkdownExporter(repo, tempDir)

		books := []entities.Book{
			{
				Title:  "DB Export Book",
				Author: "DB Author",
				Source: entities.Source{Name: "kindle"},
				Highlights: []entities.Highlight{
					{Text: "Database highlight"},
				},
			},
		}

		result, err := exporter.Export(books)
		require.NoError(t, err)

		assert.Equal(t, 1, result.BooksProcessed)
		assert.Equal(t, 1, result.HighlightsProcessed)

		// Verify book was saved to database
		savedBook, err := repo.GetBookByTitleAndAuthor("DB Export Book", "DB Author")
		require.NoError(t, err)
		assert.Equal(t, "DB Export Book", savedBook.Title)

		// Verify markdown file was created
		expectedPath := filepath.Join(tempDir, "kindle", "DB Export Book.md")
		assert.FileExists(t, expectedPath)
	})

	t.Run("Export continues after database save failure", func(t *testing.T) {
		db, err := database.NewDatabase(t.TempDir() + "/test_exporter.db")
		require.NoError(t, err)
		defer db.Close()
		require.NoError(t, db.DB.Exec(`CREATE TRIGGER reject BEFORE INSERT ON books WHEN NEW.title = 'Rejected'
			BEGIN SELECT RAISE(ABORT, 'rejected'); END`).Error)
		repo := books.NewRepository(db.DB, sources.NewRepository(db.DB))
		dir := t.TempDir()

		result, err := NewDatabaseMarkdownExporter(repo, dir).Export([]entities.Book{
			{Title: "Rejected", Author: "Author", Highlights: []entities.Highlight{{Text: "x"}}},
			{Title: "Saved", Author: "Author", Highlights: []entities.Highlight{{Text: "a"}, {Text: "b"}}},
		})
		require.NoError(t, err)

		assert.Equal(t, ExportResult{
			BooksProcessed: 1, HighlightsProcessed: 2, HighlightsAdded: 2,
			BooksFailed: 1, FailedTitles: []string{"Rejected"},
		}, result)
		assert.FileExists(t, filepath.Join(dir, "unknown", "Saved.md"))
		assert.NoFileExists(t, filepath.Join(dir, "unknown", "Rejected.md"))
	})

	t.Run("Export does not write markdown for permanently deleted books", func(t *testing.T) {
		repo, cleanup := setupTestDatabase(t)
		defer cleanup()

		deleted := &entities.Book{Title: "Gone Book", Author: "Author"}
		require.NoError(t, repo.SaveBook(deleted))
		require.NoError(t, repo.DeleteBookPermanently(deleted.ID))

		tempDir := t.TempDir()
		exporter := NewDatabaseMarkdownExporter(repo, tempDir)
		result, err := exporter.Export([]entities.Book{
			{Title: "Gone Book", Author: "Author", Source: entities.Source{Name: "kindle"}, Highlights: []entities.Highlight{{Text: "back from the dead"}}},
			{Title: "Kept Book", Author: "Author", Source: entities.Source{Name: "kindle"}, Highlights: []entities.Highlight{{Text: "fine"}}},
		})
		require.NoError(t, err)

		assert.Equal(t, 1, result.BooksProcessed)
		assert.NoFileExists(t, filepath.Join(tempDir, "kindle", "Gone Book.md"))
		assert.FileExists(t, filepath.Join(tempDir, "kindle", "Kept Book.md"))
	})

	t.Run("Export fails when vault directory does not exist", func(t *testing.T) {
		repo, cleanup := setupTestDatabase(t)
		defer cleanup()

		exporter := NewDatabaseMarkdownExporter(repo, "/nonexistent/path")

		books := []entities.Book{{Title: "Test", Author: "Author"}}
		_, err := exporter.Export(books)

		assert.Error(t, err)
	})
}

// --- Edge Cases ---

func TestExporterEdgeCases(t *testing.T) {
	t.Run("GenerateMarkdown handles empty book", func(t *testing.T) {
		book := &entities.Book{}

		markdown := GenerateMarkdown(book)

		assert.Contains(t, markdown, "---")
		assert.Contains(t, markdown, "## Highlights")
	})

	t.Run("GenerateMarkdown handles book with no highlights", func(t *testing.T) {
		book := &entities.Book{
			Title:      "No Highlights",
			Author:     "Author",
			Highlights: []entities.Highlight{},
		}

		markdown := GenerateMarkdown(book)

		assert.Contains(t, markdown, "title: \"No Highlights\"")
		assert.Contains(t, markdown, "## Highlights")
		// Should end without any highlight entries
		highlightSection := strings.Split(markdown, "## Highlights")[1]
		assert.Equal(t, "\n\n", highlightSection)
	})

	t.Run("Export handles empty book list", func(t *testing.T) {
		tempDir := t.TempDir()
		exporter := NewMarkdownExporter(tempDir)

		result, err := exporter.Export([]entities.Book{})
		require.NoError(t, err)

		assert.Equal(t, 0, result.BooksProcessed)
		assert.Equal(t, 0, result.HighlightsProcessed)
	})

}

func TestGenerateVocabularyMarkdown(t *testing.T) {
	t.Run("generates vocabulary with definitions", func(t *testing.T) {
		words := []entities.Word{
			{
				Word:            "ephemeral",
				Status:          entities.WordStatusEnriched,
				SourceBookTitle: "Test Book",
				Context:         "The ephemeral nature of dreams",
				Definitions: []entities.WordDefinition{
					{PartOfSpeech: "adjective", Definition: "lasting a very short time", Example: "ephemeral pleasures"},
				},
			},
			{
				Word:   "cogent",
				Status: entities.WordStatusPending,
			},
		}

		md := GenerateVocabularyMarkdown(words)

		assert.Contains(t, md, "content_type: vocabulary")
		assert.Contains(t, md, "word_count: 2")
		assert.Contains(t, md, "enriched_count: 1")
		assert.Contains(t, md, "## ephemeral")
		assert.Contains(t, md, "## cogent")
		assert.Contains(t, md, "**Source:** Test Book")
		assert.Contains(t, md, "> The ephemeral nature of dreams")
		assert.Contains(t, md, "**adjective**")
		assert.Contains(t, md, "lasting a very short time")
		assert.Contains(t, md, "*Example: ephemeral pleasures*")
	})

	t.Run("handles empty words", func(t *testing.T) {
		md := GenerateVocabularyMarkdown([]entities.Word{})
		assert.Contains(t, md, "word_count: 0")
		assert.Contains(t, md, "enriched_count: 0")
	})
}

func TestGenerateVocabularyMarkdown_CreatedAtIsOldestWord(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2024, 3, d, 12, 0, 0, 0, time.Local) }
	md := GenerateVocabularyMarkdown([]entities.Word{{Word: "a", CreatedAt: day(9)}, {Word: "b", CreatedAt: day(5)}, {Word: "c", CreatedAt: day(7)}})
	assert.Contains(t, md, "created_at: 2024-03-05\n")
}

func TestMarkdownExporter_LeavesUnchangedNotesAlone(t *testing.T) {
	dir := t.TempDir()
	exporter := NewMarkdownExporter(dir)
	old := time.Date(2024, 3, 5, 12, 0, 0, 0, time.Local)
	books := []entities.Book{{Title: "Same", CreatedAt: old}}
	words := []entities.Word{{Word: "same", CreatedAt: old}}
	export := func() {
		_, err := exporter.Export(books)
		require.NoError(t, err)
		require.NoError(t, exporter.ExportVocabulary(words))
	}
	export()

	notes := []string{filepath.Join(dir, "unknown", "Same.md"), filepath.Join(dir, "vocabulary.md")}
	for _, note := range notes {
		require.NoError(t, os.Chtimes(note, old, old))
	}
	export()
	for _, note := range notes {
		info, err := os.Stat(note)
		require.NoError(t, err)
		assert.True(t, info.ModTime().Equal(old), "%s was rewritten", note)
	}

	books[0].Author = "Changed"
	export()
	content, err := os.ReadFile(notes[0])
	require.NoError(t, err)
	assert.Contains(t, string(content), "Changed")
}
