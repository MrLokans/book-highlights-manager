package moonreader

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractDatabase_CleansUpOnFailure(t *testing.T) {
	dir := t.TempDir()
	backup := filepath.Join(dir, "broken.mrpro")
	require.NoError(t, os.WriteFile(backup, []byte("not a zip"), 0o600))
	tmp := filepath.Join(dir, "tmp")
	require.NoError(t, os.Mkdir(tmp, 0o755))
	t.Setenv("TMPDIR", tmp) // Unix only, like the CI and dev machines

	_, _, err := NewBackupExtractor("").ExtractDatabase(backup)
	require.Error(t, err)
	left, err := os.ReadDir(tmp)
	require.NoError(t, err)
	assert.Empty(t, left)
}
