package scheduler

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/settingsstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockSettingsDB implements settingsstore.SettingsDB for tests.
type mockSettingsDB struct {
	mu       sync.RWMutex
	settings map[string]string
}

func newMockSettingsDB() *mockSettingsDB {
	return &mockSettingsDB{settings: make(map[string]string)}
}

func (m *mockSettingsDB) GetSetting(key string) (*entities.Setting, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.settings[key]
	if !ok {
		return &entities.Setting{Key: key, Value: ""}, nil
	}
	return &entities.Setting{Key: key, Value: v}, nil
}

func (m *mockSettingsDB) SetSetting(key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.settings[key] = value
	return nil
}

func (m *mockSettingsDB) DeleteSetting(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.settings, key)
	return nil
}

// getSetting reads a setting value safely for test assertions.
func (m *mockSettingsDB) getSetting(key string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.settings[key]
}

// mockBookDataSource implements ObsidianSyncDataSource.
type mockBookDataSource struct {
	books []entities.Book
	err   error
}

func (m *mockBookDataSource) GetAllBooks() ([]entities.Book, error) {
	return m.books, m.err
}

// mockVocabularyReader implements VocabularyReader.
type mockVocabularyReader struct {
	words []entities.Word
	total int64
	err   error
}

func (m *mockVocabularyReader) GetAllWords(_, _ int) ([]entities.Word, int64, error) {
	return m.words, m.total, m.err
}

// obsidianSettings returns settings with sync enabled and no environment fallback for the export directory.
func obsidianSettings(t *testing.T, exportDir string) *mockSettingsDB {
	t.Helper()
	t.Setenv("OBSIDIAN_EXPORT_DIR", "")
	t.Setenv("OBSIDIAN_VAULT_DIR", "")
	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "true"
	db.settings["obsidian_sync_export_dir"] = exportDir
	return db
}

func TestObsidianSyncScheduler_InitialState(t *testing.T) {
	sched := NewObsidianSyncScheduler(nil, nil, nil, nil)
	assert.False(t, sched.IsRunning())
	assert.Nil(t, sched.GetNextRunTime())
}

// --- Start ---

func TestObsidianSyncScheduler_Start_NoExportDir(t *testing.T) {
	sched := NewObsidianSyncScheduler(nil, nil, settingsstore.New(obsidianSettings(t, "")), nil)
	require.NoError(t, sched.Start())
	assert.False(t, sched.IsRunning())
}

func TestObsidianSyncScheduler_Start_InvalidSchedule(t *testing.T) {
	db := obsidianSettings(t, t.TempDir())
	db.settings["obsidian_sync_schedule"] = "not-a-cron"

	sched := NewObsidianSyncScheduler(nil, nil, settingsstore.New(db), nil)
	assert.ErrorContains(t, sched.Start(), "invalid cron schedule")
	assert.False(t, sched.IsRunning())
}

func TestObsidianSyncScheduler_Start_AlreadyRunning(t *testing.T) {
	sched := NewObsidianSyncScheduler(&mockBookDataSource{}, nil, settingsstore.New(obsidianSettings(t, t.TempDir())), nil)
	require.NoError(t, sched.Start())
	defer sched.Stop()

	require.NoError(t, sched.Start())
	assert.Len(t, sched.cron.Entries(), 1)
}

// --- Sync ---

func TestObsidianSyncScheduler_RunSync_Disabled(t *testing.T) {
	db := obsidianSettings(t, t.TempDir())
	db.settings["obsidian_sync_enabled"] = "false"

	NewObsidianSyncScheduler(&mockBookDataSource{}, nil, settingsstore.New(db), nil).runSync()
	assert.Empty(t, db.getSetting("obsidian_sync_last_status"))
}

func TestObsidianSyncScheduler_RunSync_NothingExported(t *testing.T) {
	tests := []struct {
		name            string
		exportDir       string
		books           mockBookDataSource
		status, message string
	}{
		{"no books", t.TempDir(), mockBookDataSource{}, "success", "No books to export"},
		{"database error", t.TempDir(), mockBookDataSource{err: errors.New("db connection failed")}, "failed", "db connection failed"},
		{"no export directory", "", mockBookDataSource{}, "failed", "Export directory not configured"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := obsidianSettings(t, tt.exportDir)
			NewObsidianSyncScheduler(&tt.books, nil, settingsstore.New(db), nil).runSync()

			assert.Equal(t, tt.status, db.getSetting("obsidian_sync_last_status"))
			assert.Contains(t, db.getSetting("obsidian_sync_last_message"), tt.message)
		})
	}
}

func TestObsidianSyncScheduler_RunNow(t *testing.T) {
	db := obsidianSettings(t, t.TempDir())
	NewObsidianSyncScheduler(
		&mockBookDataSource{books: []entities.Book{{Title: "Book", Author: "Auth", Highlights: []entities.Highlight{{Text: "hl"}}}}},
		&mockVocabularyReader{words: []entities.Word{{Word: "ephemeral", Status: entities.WordStatusEnriched}}, total: 1},
		settingsstore.New(db), nil,
	).RunNow()

	require.Eventually(t, func() bool { return db.getSetting("obsidian_sync_last_message") != "" }, 5*time.Second, 5*time.Millisecond)
	assert.Equal(t, "success", db.getSetting("obsidian_sync_last_status"))
	assert.Contains(t, db.getSetting("obsidian_sync_last_message"), "Exported 1 books, 1 highlights, 1 vocabulary words")
}

func TestObsidianSyncScheduler_ReportsFailedBook(t *testing.T) {
	exportDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(exportDir, "kindle", "Blocked.md"), 0750))
	db := obsidianSettings(t, exportDir)

	kindle := entities.Source{Name: "kindle"}
	NewObsidianSyncScheduler(
		&mockBookDataSource{books: []entities.Book{{Title: "Blocked", Source: kindle}, {Title: "Good", Source: kindle}}},
		&mockVocabularyReader{words: []entities.Word{{Word: "ephemeral"}}, total: 1},
		settingsstore.New(db), nil,
	).runSync()

	assert.Equal(t, "failed", db.getSetting("obsidian_sync_last_status"))
	assert.Equal(t, "Exported 1 of 2 books; failed: Blocked", db.getSetting("obsidian_sync_last_message"))
	assert.FileExists(t, filepath.Join(exportDir, "vocabulary.md"))
}
