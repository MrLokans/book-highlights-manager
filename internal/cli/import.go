// Package cli implements command-line import utilities.
package cli

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/mrlokans/assistant/internal/database"
	booksdb "github.com/mrlokans/assistant/internal/database/books"
	"github.com/mrlokans/assistant/internal/database/sources"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/exporters"
	"github.com/mrlokans/assistant/internal/moonreader"
)

// importOptions are the settings shared by the commands that import books into the main database.
type importOptions struct {
	DatabasePath string
	OutputDir    string // also export markdown here if set
	Verbose      bool
	DryRun       bool
}

// importBooks lists the books, saves them to the database and optionally exports them to markdown.
func importBooks(books []entities.Book, opts importOptions) error {
	if len(books) == 0 {
		fmt.Println("No books with highlights found")
		return nil
	}

	totalHighlights := 0
	for _, book := range books {
		totalHighlights += len(book.Highlights)
	}
	fmt.Printf("Found %d books with %d total highlights\n", len(books), totalHighlights)

	if opts.Verbose {
		fmt.Println("\n=== Books Found ===")
		for i, book := range books {
			author := book.Author
			if author == "" {
				author = "(no author)"
			}
			fmt.Printf("%d. \"%s\" by %s (%d highlights)\n", i+1, book.Title, author, len(book.Highlights))
		}
	}

	if opts.DryRun {
		fmt.Println("\nDry run complete. Use without -dry-run to import.")
		return nil
	}

	dbPath, err := filepath.Abs(opts.DatabasePath)
	if err != nil {
		return fmt.Errorf("failed to get absolute path for database: %w", err)
	}
	fmt.Printf("\nSaving to database: %s\n", dbPath)

	db, err := database.NewDatabase(dbPath)
	if err != nil {
		return fmt.Errorf("failed to initialize database: %w", err)
	}
	defer db.Close()

	err = importBooksToDatabase(db, books)
	if opts.OutputDir != "" {
		err = errors.Join(err, exportBooks(books, opts.OutputDir))
	}
	if err != nil {
		return err
	}

	fmt.Println("\nImport complete!")
	return nil
}

func importBooksToDatabase(db *database.Database, books []entities.Book) error {
	booksRepo := booksdb.NewRepository(db.DB, sources.NewRepository(db.DB))

	var savedBooks, savedHighlights int
	for i := range books {
		book := &books[i] // not a copy: the export that follows needs the stored date
		if err := booksRepo.SaveBook(book); err != nil {
			fmt.Printf("  Failed to save \"%s\": %v\n", book.Title, err)
			continue
		}
		savedBooks++
		savedHighlights += len(book.Highlights)
	}

	fmt.Printf("Saved %d of %d books with %d highlights\n", savedBooks, len(books), savedHighlights)
	if failed := len(books) - savedBooks; failed > 0 {
		return fmt.Errorf("%d of %d books failed to save", failed, len(books))
	}
	return nil
}

func exportBooks(books []entities.Book, outputDir string) error {
	absOutputDir, err := filepath.Abs(outputDir)
	if err != nil {
		return fmt.Errorf("failed to get absolute path for output: %w", err)
	}

	fmt.Printf("\nExporting to markdown: %s\n", absOutputDir)
	result, err := exporters.NewMarkdownExporter(absOutputDir).Export(books)
	if err != nil {
		return fmt.Errorf("failed to export to markdown: %w", err)
	}

	fmt.Printf("Exported %d books with %d highlights\n", result.BooksProcessed, result.HighlightsProcessed)
	return result.Failures()
}

// syncMoonReader saves the notes from readNotes (nil means export only) to the
// Moon+ Reader database, then exports everything in it to markdown.
func syncMoonReader(dbPath, outputDir string, verbose bool, readNotes func() ([]*moonreader.Note, error)) error {
	absDBPath, err := filepath.Abs(dbPath)
	if err != nil {
		return fmt.Errorf("failed to get absolute path for database: %w", err)
	}
	accessor, err := moonreader.NewLocalDBAccessor(absDBPath)
	if err != nil {
		return fmt.Errorf("failed to initialize local database: %w", err)
	}
	defer accessor.Close()
	fmt.Printf("Database: %s\n", absDBPath)

	if readNotes == nil {
		fmt.Println("\nSkipping backup import (export-only mode)")
	} else {
		notes, err := readNotes()
		if err != nil {
			return err
		}
		if err := saveNotes(accessor, notes, verbose); err != nil {
			return err
		}
	}

	notesByBook, err := accessor.GetNotesByBook()
	if err != nil {
		return fmt.Errorf("failed to get notes: %w", err)
	}
	if len(notesByBook) == 0 {
		fmt.Println("No books to export")
	} else if err := exportBooks(moonreader.ConvertToEntities(notesByBook), outputDir); err != nil {
		return err
	}

	fmt.Println("\nSync complete!")
	return nil
}

func saveNotes(accessor *moonreader.LocalDBAccessor, notes []*moonreader.Note, verbose bool) error {
	if len(notes) == 0 {
		fmt.Println("Warning: No highlights found in backup")
		return nil
	}

	if err := accessor.UpsertNotes(notes); err != nil {
		return fmt.Errorf("failed to save notes: %w", err)
	}

	bookCount := make(map[string]int)
	for _, note := range notes {
		bookCount[note.BookTitle]++
	}
	fmt.Printf("Saved %d highlights from %d books\n", len(notes), len(bookCount))

	if verbose {
		fmt.Println("\n=== Books with highlights ===")
		for title, count := range bookCount {
			fmt.Printf("  - %s: %d highlights\n", title, count)
		}
	}
	return nil
}
