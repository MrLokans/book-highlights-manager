package scheduler

import (
	"fmt"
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

// --- State management ---

func TestObsidianSyncScheduler_InitialState(t *testing.T) {
	sched := NewObsidianSyncScheduler(nil, nil, nil, nil)
	assert.False(t, sched.IsRunning())
	assert.Nil(t, sched.GetNextRunTime())
}

func TestObsidianSyncScheduler_StopWhenNotRunning(t *testing.T) {
	sched := NewObsidianSyncScheduler(nil, nil, nil, nil)
	sched.Stop() // should not panic
	assert.False(t, sched.IsRunning())
}

// --- Start ---

func TestObsidianSyncScheduler_Start_Disabled(t *testing.T) {
	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "false"
	store := settingsstore.New(db)

	sched := NewObsidianSyncScheduler(nil, nil, store, nil)
	err := sched.Start()
	assert.NoError(t, err)
	assert.False(t, sched.IsRunning())
}

func TestObsidianSyncScheduler_Start_NoExportDir(t *testing.T) {
	t.Setenv("OBSIDIAN_EXPORT_DIR", "")
	t.Setenv("OBSIDIAN_VAULT_DIR", "")

	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "true"
	// No export dir set
	store := settingsstore.New(db)

	sched := NewObsidianSyncScheduler(nil, nil, store, nil)
	err := sched.Start()
	assert.NoError(t, err)
	assert.False(t, sched.IsRunning())
}

func TestObsidianSyncScheduler_Start_InvalidSchedule(t *testing.T) {
	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "true"
	db.settings["obsidian_sync_export_dir"] = "/tmp/test-vault"
	db.settings["obsidian_sync_schedule"] = "not-a-cron"
	store := settingsstore.New(db)

	sched := NewObsidianSyncScheduler(nil, nil, store, nil)
	err := sched.Start()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid cron schedule")
	assert.False(t, sched.IsRunning())
}

func TestObsidianSyncScheduler_Start_Success(t *testing.T) {
	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "true"
	db.settings["obsidian_sync_export_dir"] = t.TempDir()
	db.settings["obsidian_sync_schedule"] = "0 * * * *"
	store := settingsstore.New(db)

	sched := NewObsidianSyncScheduler(&mockBookDataSource{}, nil, store, nil)
	err := sched.Start()
	require.NoError(t, err)
	assert.True(t, sched.IsRunning())
	assert.NotNil(t, sched.GetNextRunTime())
	sched.Stop()
	assert.False(t, sched.IsRunning())
}

func TestObsidianSyncScheduler_Start_AlreadyRunning(t *testing.T) {
	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "true"
	db.settings["obsidian_sync_export_dir"] = t.TempDir()
	db.settings["obsidian_sync_schedule"] = "0 * * * *"
	store := settingsstore.New(db)

	sched := NewObsidianSyncScheduler(&mockBookDataSource{}, nil, store, nil)
	require.NoError(t, sched.Start())
	defer sched.Stop()

	// Second start is a no-op
	err := sched.Start()
	assert.NoError(t, err)
	assert.True(t, sched.IsRunning())
}

// --- Reschedule ---

func TestObsidianSyncScheduler_Reschedule(t *testing.T) {
	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "true"
	db.settings["obsidian_sync_export_dir"] = t.TempDir()
	db.settings["obsidian_sync_schedule"] = "0 * * * *"
	store := settingsstore.New(db)

	sched := NewObsidianSyncScheduler(&mockBookDataSource{}, nil, store, nil)
	require.NoError(t, sched.Start())
	assert.True(t, sched.IsRunning())

	// Change schedule and reschedule
	db.settings["obsidian_sync_schedule"] = "*/5 * * * *"
	err := sched.Reschedule()
	require.NoError(t, err)
	assert.True(t, sched.IsRunning())
	sched.Stop()
}

func TestObsidianSyncScheduler_Reschedule_WhenNotRunning(t *testing.T) {
	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "true"
	db.settings["obsidian_sync_export_dir"] = t.TempDir()
	db.settings["obsidian_sync_schedule"] = "0 * * * *"
	store := settingsstore.New(db)

	sched := NewObsidianSyncScheduler(&mockBookDataSource{}, nil, store, nil)
	err := sched.Reschedule()
	require.NoError(t, err)
	assert.True(t, sched.IsRunning())
	sched.Stop()
}

// --- RunNow ---

func TestObsidianSyncScheduler_RunNow_Disabled(_ *testing.T) {
	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "false"
	store := settingsstore.New(db)

	sched := NewObsidianSyncScheduler(&mockBookDataSource{}, nil, store, nil)
	sched.RunNow()
}

func TestObsidianSyncScheduler_RunNow_NoBooks(t *testing.T) {
	t.Setenv("OBSIDIAN_EXPORT_DIR", "")
	t.Setenv("OBSIDIAN_VAULT_DIR", "")

	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "true"
	db.settings["obsidian_sync_export_dir"] = t.TempDir()
	store := settingsstore.New(db)

	sched := NewObsidianSyncScheduler(&mockBookDataSource{books: nil}, nil, store, nil)
	sched.RunNow()

	// Give runSync goroutine time to complete
	time.Sleep(100 * time.Millisecond)

	// Check status was set
	assert.Contains(t, db.getSetting("obsidian_sync_last_message"), "No books to export")
}

func TestObsidianSyncScheduler_RunNow_WithBooks(t *testing.T) {
	t.Setenv("OBSIDIAN_EXPORT_DIR", "")
	t.Setenv("OBSIDIAN_VAULT_DIR", "")

	exportDir := t.TempDir()
	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "true"
	db.settings["obsidian_sync_export_dir"] = exportDir
	store := settingsstore.New(db)

	books := []entities.Book{
		{Title: "Test Book", Author: "Author", Highlights: []entities.Highlight{{Text: "highlight"}}},
	}

	sched := NewObsidianSyncScheduler(&mockBookDataSource{books: books}, nil, store, nil)
	sched.RunNow()

	time.Sleep(200 * time.Millisecond)

	assert.Equal(t, "success", db.getSetting("obsidian_sync_last_status"))
	assert.Contains(t, db.getSetting("obsidian_sync_last_message"), "Exported 1 books")
}

func TestObsidianSyncScheduler_RunNow_DBError(t *testing.T) {
	t.Setenv("OBSIDIAN_EXPORT_DIR", "")
	t.Setenv("OBSIDIAN_VAULT_DIR", "")

	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "true"
	db.settings["obsidian_sync_export_dir"] = t.TempDir()
	store := settingsstore.New(db)

	sched := NewObsidianSyncScheduler(
		&mockBookDataSource{err: fmt.Errorf("db connection failed")},
		nil, store, nil,
	)
	sched.RunNow()

	time.Sleep(100 * time.Millisecond)

	assert.Equal(t, "failed", db.getSetting("obsidian_sync_last_status"))
	assert.Contains(t, db.getSetting("obsidian_sync_last_message"), "db connection failed")
}

func TestObsidianSyncScheduler_RunNow_NoExportDir(t *testing.T) {
	t.Setenv("OBSIDIAN_EXPORT_DIR", "")
	t.Setenv("OBSIDIAN_VAULT_DIR", "")

	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "true"
	// No export dir set
	store := settingsstore.New(db)

	sched := NewObsidianSyncScheduler(&mockBookDataSource{}, nil, store, nil)
	sched.RunNow()

	time.Sleep(100 * time.Millisecond)

	assert.Equal(t, "failed", db.getSetting("obsidian_sync_last_status"))
	assert.Contains(t, db.getSetting("obsidian_sync_last_message"), "Export directory not configured")
}

func TestObsidianSyncScheduler_RunNow_WithVocabulary(t *testing.T) {
	t.Setenv("OBSIDIAN_EXPORT_DIR", "")
	t.Setenv("OBSIDIAN_VAULT_DIR", "")

	exportDir := t.TempDir()
	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "true"
	db.settings["obsidian_sync_export_dir"] = exportDir
	store := settingsstore.New(db)

	books := []entities.Book{
		{Title: "Book", Author: "Auth", Highlights: []entities.Highlight{{Text: "hl"}}},
	}
	words := []entities.Word{
		{Word: "ephemeral", Status: entities.WordStatusEnriched},
	}

	sched := NewObsidianSyncScheduler(
		&mockBookDataSource{books: books},
		&mockVocabularyReader{words: words, total: 1},
		store, nil,
	)
	sched.RunNow()

	time.Sleep(200 * time.Millisecond)

	assert.Equal(t, "success", db.getSetting("obsidian_sync_last_status"))
	assert.Contains(t, db.getSetting("obsidian_sync_last_message"), "1 vocabulary words")
}

func TestObsidianSyncScheduler_ReportsFailedBook(t *testing.T) {
	exportDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(exportDir, "kindle", "Blocked.md"), 0750))
	db := newMockSettingsDB()
	db.settings["obsidian_sync_enabled"] = "true"
	db.settings["obsidian_sync_export_dir"] = exportDir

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
