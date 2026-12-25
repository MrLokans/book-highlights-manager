package cli

import (
	"flag"
	"fmt"
	"os"
	"runtime"

	"github.com/mrlokans/assistant/internal/applebooks"
	"github.com/mrlokans/assistant/internal/config"
)

// AppleBooksImportCommand handles importing highlights from Apple Books
type AppleBooksImportCommand struct {
	AnnotationDBPath string
	BookDBPath       string
	DatabasePath     string
	OutputDir        string
	Verbose          bool
	DryRun           bool
}

// ParseFlags parses command line flags
func (cmd *AppleBooksImportCommand) ParseFlags(args []string) error {
	fs := flag.NewFlagSet("applebooks-import", flag.ExitOnError)

	fs.StringVar(&cmd.AnnotationDBPath, "annotation-db", "", "Path to Apple Books annotation database (auto-detected if not specified)")
	fs.StringVar(&cmd.BookDBPath, "book-db", "", "Path to Apple Books library database (auto-detected if not specified)")
	fs.StringVar(&cmd.DatabasePath, "db", config.DefaultDatabasePath, "Path to the local database file for storing imported highlights")
	fs.StringVar(&cmd.OutputDir, "output", "", "Output directory for markdown files (if specified, exports to Obsidian-compatible markdown)")
	fs.BoolVar(&cmd.Verbose, "verbose", false, "Enable verbose logging")
	fs.BoolVar(&cmd.DryRun, "dry-run", false, "Show what would be imported without making changes")

	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s applebooks-import [options]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Import highlights from Apple Books to a local database.\n\n")
		fmt.Fprintf(os.Stderr, "By default, highlights are only saved to the database. Use -output to also\n")
		fmt.Fprintf(os.Stderr, "export them as Obsidian-compatible markdown files.\n\n")

		if runtime.GOOS == "darwin" {
			fmt.Fprintf(os.Stderr, "On macOS, the Apple Books database paths are automatically detected:\n")
			fmt.Fprintf(os.Stderr, "  - Annotations: ~/Library/Containers/com.apple.iBooksX/Data/Documents/AEAnnotation/\n")
			fmt.Fprintf(os.Stderr, "  - Books: ~/Library/Containers/com.apple.iBooksX/Data/Documents/BKLibrary/\n\n")
		} else {
			fmt.Fprintf(os.Stderr, "NOTE: Apple Books is only available on macOS. You can still import from\n")
			fmt.Fprintf(os.Stderr, "exported database files using the -annotation-db and -book-db flags.\n\n")
		}

		fmt.Fprintf(os.Stderr, "Options:\n")
		fs.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  # Import to database only (auto-detect Apple Books databases on macOS):\n")
		fmt.Fprintf(os.Stderr, "  %s applebooks-import\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  # Import to database and export to markdown:\n")
		fmt.Fprintf(os.Stderr, "  %s applebooks-import -output ~/Obsidian/Highlights\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  # Specify custom database paths:\n")
		fmt.Fprintf(os.Stderr, "  %s applebooks-import -annotation-db /path/to/AEAnnotation.sqlite -book-db /path/to/BKLibrary.sqlite\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  # Preview what would be imported:\n")
		fmt.Fprintf(os.Stderr, "  %s applebooks-import -dry-run -verbose\n", os.Args[0])
	}

	return fs.Parse(args)
}

// Run executes the import command
func (cmd *AppleBooksImportCommand) Run() error {
	fmt.Println("Apple Books Import")
	fmt.Println("==================")

	if cmd.DryRun {
		fmt.Println("DRY RUN MODE - No changes will be made")
		fmt.Println()
	}

	// Create Apple Books reader
	reader, err := applebooks.NewReader(cmd.AnnotationDBPath, cmd.BookDBPath)
	if err != nil {
		return fmt.Errorf("failed to create Apple Books reader: %w", err)
	}

	fmt.Printf("Annotation DB: %s\n", reader.GetAnnotationDBPath())
	fmt.Printf("Book DB: %s\n", reader.GetBookDBPath())

	// Read highlights
	fmt.Println("\nReading highlights from Apple Books...")
	books, err := reader.GetBooks()
	if err != nil {
		return fmt.Errorf("failed to read highlights: %w", err)
	}

	return importBooks(books, importOptions{
		DatabasePath: cmd.DatabasePath, OutputDir: cmd.OutputDir, Verbose: cmd.Verbose, DryRun: cmd.DryRun,
	})
}
