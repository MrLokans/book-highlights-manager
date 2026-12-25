package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrlokans/assistant/internal/crypto"
	"github.com/mrlokans/assistant/internal/database"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/moonreader"
	"github.com/mrlokans/assistant/internal/tokenstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestImportBooksToDatabase_ReportsFailedSaves(t *testing.T) {
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	books := []entities.Book{{Title: "A", Author: "B", Source: entities.Source{Name: "kindle"}}}
	require.NoError(t, importBooksToDatabase(db, books))

	require.NoError(t, db.Close())
	assert.EqualError(t, importBooksToDatabase(db, books), "1 of 1 books failed to save")
}

func TestImportBooks_SavesAndExports(t *testing.T) {
	dir := t.TempDir()
	opts := importOptions{DatabasePath: filepath.Join(dir, "test.db"), OutputDir: filepath.Join(dir, "md"), DryRun: true}
	books := []entities.Book{{
		Title: "A", Source: entities.Source{Name: "kindle"}, Highlights: []entities.Highlight{{Text: "one"}},
	}}

	require.NoError(t, importBooks(books, opts))
	assert.NoFileExists(t, opts.DatabasePath, "a dry run must not create the database")
	require.NoError(t, os.Mkdir(opts.OutputDir, 0o755))

	opts.DryRun = false
	require.NoError(t, importBooks(books, opts))
	db, err := database.NewDatabase(opts.DatabasePath)
	require.NoError(t, err)
	defer db.Close()
	var highlights int64
	require.NoError(t, db.DB.Model(&entities.Highlight{}).Count(&highlights).Error)
	assert.EqualValues(t, 1, highlights)
	files, err := filepath.Glob(filepath.Join(opts.OutputDir, "*", "*.md"))
	require.NoError(t, err)
	assert.Len(t, files, 1)

	// A later import of the same book keeps its original date
	added := time.Date(2024, 3, 5, 12, 0, 0, 0, time.Local)
	require.NoError(t, db.DB.Model(&entities.Book{}).Where("title = ?", "A").Update("created_at", added).Error)
	require.NoError(t, importBooks([]entities.Book{{
		Title: "A", Source: entities.Source{Name: "kindle"}, Highlights: []entities.Highlight{{Text: "one"}},
	}}, opts))
	note, err := os.ReadFile(files[0])
	require.NoError(t, err)
	assert.Contains(t, string(note), "created_at: 2024-03-05\n")
}

func TestSyncMoonReader(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "moon.db")
	exported := func(sub string) []string {
		files, err := filepath.Glob(filepath.Join(dir, sub, "*", "*.md"))
		require.NoError(t, err)
		return files
	}

	require.NoError(t, os.Mkdir(filepath.Join(dir, "sync"), 0o755))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "export-only"), 0o755))

	require.NoError(t, syncMoonReader(dbPath, filepath.Join(dir, "sync"), true, func() ([]*moonreader.Note, error) {
		return []*moonreader.Note{{ID: 1, BookTitle: "A", Original: "one"}}, nil
	}))
	assert.Len(t, exported("sync"), 1)

	require.NoError(t, syncMoonReader(dbPath, filepath.Join(dir, "export-only"), false, nil))
	assert.Len(t, exported("export-only"), 1, "export-only exports what an earlier sync saved")

	readErr := errors.New("no backup")
	assert.ErrorIs(t, syncMoonReader(dbPath, dir, false, func() ([]*moonreader.Note, error) { return nil, readErr }), readErr)
}

func TestMoonReaderDropbox_ListWithoutToken(t *testing.T) {
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	t.Setenv(tokenstore.EnvEncryptionKey, key)

	for _, cmd := range []MoonReaderDropboxCommand{{ListOnly: true}, {ListAll: true}, {ListOnly: true, ExportOnly: true}} {
		cmd.TokenDatabasePath = filepath.Join(t.TempDir(), "tokens.db")
		assert.ErrorContains(t, cmd.Run(), "dropbox access token required")
	}
}

func TestMoonReaderSync_RequiresBackupDir(t *testing.T) {
	assert.ErrorContains(t, new(MoonReaderSyncCommand).ParseFlags(nil), "-backup-dir")
	assert.NoError(t, new(MoonReaderSyncCommand).ParseFlags([]string{"-export-only"}))
	assert.NoError(t, new(MoonReaderSyncCommand).ParseFlags([]string{"-backup-dir", "/backups"}))
}
