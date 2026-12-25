package moonreader

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractDatabase_CleansUpOnFailure(t *testing.T) {
	for name, content := range map[string][]byte{
		"not a zip":      []byte("not a zip"),
		"path traversal": zipFiles(t, map[string]string{"../../evil": "x"}),
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			backup := filepath.Join(dir, "broken.mrpro")
			require.NoError(t, os.WriteFile(backup, content, 0o600))
			tmp := filepath.Join(dir, "tmp")
			require.NoError(t, os.Mkdir(tmp, 0o755))
			t.Setenv("TMPDIR", tmp) // Unix only, like the CI and dev machines

			_, _, err := NewBackupExtractor("").ExtractDatabase(backup)
			require.Error(t, err)
			if name == "path traversal" {
				require.ErrorContains(t, err, "illegal file path")
			}
			left, err := os.ReadDir(tmp)
			require.NoError(t, err)
			assert.Empty(t, left)
		})
	}
}

func TestBackup_ReadsNotesFromTheNewestFile(t *testing.T) {
	dir := t.TempDir()
	dbFile := filepath.Join(dir, "mrbooks.db")
	db, err := sql.Open("sqlite3", dbFile)
	require.NoError(t, err)
	_, err = db.Exec(`
		CREATE TABLE notes (_id INTEGER PRIMARY KEY, book TEXT, filename TEXT, highlightColor TEXT, time NUMERIC,
			bookmark TEXT, note TEXT, original TEXT, underline NUMERIC, strikethrough NUMERIC);
		INSERT INTO notes VALUES
			(7, 'Dune', '/books/Dune.epub', '-256', 1700000000000, 'Chapter 1', 'My note', 'Fear is the mind-killer', 1, 0),
			(8, 'Dune', '/books/Dune.epub', '-256', 1700000001000, NULL, NULL, NULL, NULL, NULL)`)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	content, err := os.ReadFile(dbFile)
	require.NoError(t, err)

	// The older name is written last, so the modification time can't pick the right file by accident.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "20240115_120000.mrpro"), backupZip(t, string(content)), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "20240110_100000.mrstd"), nil, 0o600))

	extractor := NewBackupExtractor(dir)
	backup, err := extractor.FindLatestBackup()
	require.NoError(t, err)
	require.Equal(t, "20240115_120000.mrpro", filepath.Base(backup.Path))
	dbPath, extracted, err := extractor.ExtractDatabase(backup.Path)
	require.NoError(t, err)
	defer os.RemoveAll(extracted)

	notes, err := NewBackupDBReader(dbPath).GetNotes()
	require.NoError(t, err)
	assert.Equal(t, []*Note{
		{
			ID: 7, BookTitle: "Dune", Filename: "/books/Dune.epub", HighlightColor: "-256", TimeMs: 1700000000000,
			Bookmark: "Chapter 1", Note: "My note", Original: "Fear is the mind-killer", Underline: 1,
		},
		{ID: 8, BookTitle: "Dune", Filename: "/books/Dune.epub", HighlightColor: "-256", TimeMs: 1700000001000},
	}, notes)
}
