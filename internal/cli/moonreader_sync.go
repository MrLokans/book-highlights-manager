package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mrlokans/assistant/internal/config"
	"github.com/mrlokans/assistant/internal/moonreader"
)

// MoonReaderSyncCommand handles syncing MoonReader highlights
type MoonReaderSyncCommand struct {
	BackupDir    string
	DatabasePath string
	OutputDir    string
	Verbose      bool
	ExportOnly   bool
}

// ParseFlags parses command line flags
func (cmd *MoonReaderSyncCommand) ParseFlags(args []string) error {
	fs := flag.NewFlagSet("moonreader-sync", flag.ExitOnError)

	defaultOutputDir := filepath.Join(".", "markdown")

	fs.StringVar(&cmd.BackupDir, "backup-dir", "", "Directory containing MoonReader backup files (required unless -export-only)")
	fs.StringVar(&cmd.DatabasePath, "db", config.DefaultMoonReaderDatabasePath, "Path to the local database file")
	fs.StringVar(&cmd.OutputDir, "output", defaultOutputDir, "Output directory for markdown files")
	fs.BoolVar(&cmd.Verbose, "verbose", false, "Enable verbose logging")
	fs.BoolVar(&cmd.ExportOnly, "export-only", false, "Only export existing notes (skip backup import)")

	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s moonreader-sync -backup-dir <path> [options]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Sync MoonReader highlights from backup files to Obsidian-compatible markdown.\n\n")
		fmt.Fprintf(os.Stderr, "This command:\n")
		fmt.Fprintf(os.Stderr, "  1. Finds the latest MoonReader backup (.mrpro/.mrstd)\n")
		fmt.Fprintf(os.Stderr, "  2. Extracts and imports highlights to local database\n")
		fmt.Fprintf(os.Stderr, "  3. Exports all books as markdown files with Obsidian callouts\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		fs.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  %s moonreader-sync -backup-dir /path/to/backups\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s moonreader-sync -backup-dir /path/to/backups -output ~/Obsidian/Highlights\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s moonreader-sync -export-only\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s moonreader-sync -backup-dir /path/to/backups -verbose\n", os.Args[0])
	}

	if err := fs.Parse(args); err != nil {
		return err
	}

	if cmd.BackupDir == "" && !cmd.ExportOnly {
		return fmt.Errorf("required flag -backup-dir not provided")
	}
	return nil
}

// Run executes the sync command
func (cmd *MoonReaderSyncCommand) Run() error {
	fmt.Println("MoonReader Sync")
	fmt.Println("===============")

	readNotes := cmd.readNotes
	if cmd.ExportOnly {
		readNotes = nil
	}
	return syncMoonReader(cmd.DatabasePath, cmd.OutputDir, cmd.Verbose, readNotes)
}

func (cmd *MoonReaderSyncCommand) readNotes() ([]*moonreader.Note, error) {
	fmt.Println("\nImporting from MoonReader backup...")

	// Create backup extractor
	extractor := moonreader.NewBackupExtractor(cmd.BackupDir)

	// Find and extract latest backup
	fmt.Printf("Looking for backups in: %s\n", cmd.BackupDir)

	backup, err := extractor.FindLatestBackup()
	if err != nil {
		return nil, fmt.Errorf("failed to find backup: %w", err)
	}

	fmt.Printf("Found backup: %s (modified: %s)\n",
		filepath.Base(backup.Path),
		backup.ModTime.Format("2006-01-02 15:04:05"))

	// Extract database
	dbPath, tempDir, err := extractor.ExtractDatabase(backup.Path)
	if err != nil {
		return nil, fmt.Errorf("failed to extract backup: %w", err)
	}
	defer os.RemoveAll(tempDir) // Clean up temp directory

	fmt.Printf("Extracted database to: %s\n", dbPath)

	// Read notes from backup
	reader := moonreader.NewBackupDBReader(dbPath)
	notes, err := reader.GetNotes()
	if err != nil {
		return nil, fmt.Errorf("failed to read notes from backup: %w", err)
	}

	fmt.Printf("Found %d highlights in backup\n", len(notes))
	return notes, nil
}
