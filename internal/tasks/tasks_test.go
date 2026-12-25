package tasks

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mikestefanello/backlite"
	"github.com/stretchr/testify/assert"
)

type failingCleaner struct{}

func (failingCleaner) DeleteOrphanTags() (int64, error) { return 0, errors.New("db error") }

func TestCleanupOrphanTagsProcessor_Errors(t *testing.T) {
	err := CleanupOrphanTagsProcessor(failingCleaner{})(context.Background(), CleanupOrphanTagsTask{})
	assert.ErrorContains(t, err, "db error")
	err = CleanupOrphanTagsProcessor(nil)(context.Background(), CleanupOrphanTagsTask{})
	assert.ErrorContains(t, err, "not configured")
}

// Queued tasks are stored under the queue name, so a renamed queue would never run them.
func TestQueueConfigs(t *testing.T) {
	tests := []struct {
		task     backlite.Task
		name     string
		attempts int
		timeout  time.Duration
	}{
		{EnrichBookTask{}, "enrich_book", 3, 2 * time.Minute},
		{EnrichAllBooksTask{}, "enrich_all_books", 1, time.Hour},
		{EnrichWordTask{}, "enrich_word", 3, time.Minute},
		{EnrichAllPendingWordsTask{}, "enrich_all_words", 1, 30 * time.Minute},
		{CleanupOrphanTagsTask{}, "cleanup_orphan_tags", 1, time.Minute},
	}
	for _, tt := range tests {
		cfg := tt.task.Config()
		assert.Equal(t, tt.name, cfg.Name)
		assert.Equal(t, tt.attempts, cfg.MaxAttempts, tt.name)
		assert.Equal(t, tt.timeout, cfg.Timeout, tt.name)
	}
}
