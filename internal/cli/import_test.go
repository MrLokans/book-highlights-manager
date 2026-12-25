package cli

import (
	"path/filepath"
	"testing"

	"github.com/mrlokans/assistant/internal/database"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestImportBooksToDatabase_ReportsFailedSaves(t *testing.T) {
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	books := []entities.Book{{Title: "A", Author: "B", Source: entities.Source{Name: "kindle"}}}
	require.NoError(t, importBooksToDatabase(db, books, false))

	require.NoError(t, db.Close())
	assert.EqualError(t, importBooksToDatabase(db, books, false), "1 of 1 books failed to save")
}
