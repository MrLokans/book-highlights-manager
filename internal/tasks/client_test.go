package tasks

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestClient(t *testing.T, dbPath string) *Client {
	t.Helper()
	client, err := NewClient(dbPath, Config{Workers: 1, ReleaseAfter: time.Minute, CleanupInterval: time.Hour})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, client.Close()) })
	return client
}

func TestNewClient_UsesItsOwnDatabase(t *testing.T) {
	dir := t.TempDir()
	newTestClient(t, filepath.Join(dir, "test.db"))
	assert.FileExists(t, filepath.Join(dir, "test-tasks.db"))
	assert.NoFileExists(t, filepath.Join(dir, "test.db"))
}

type signallingCleaner chan struct{}

func (c signallingCleaner) DeleteOrphanTags() (int64, error) {
	c <- struct{}{}
	return 1, nil
}

func TestClient_RunsQueuedTaskAndStops(t *testing.T) {
	client := newTestClient(t, filepath.Join(t.TempDir(), "test.db"))
	cleaned := make(signallingCleaner, 1)
	client.Register(NewCleanupOrphanTagsQueue(cleaned))
	go client.Start(t.Context())

	ids, err := client.Add(CleanupOrphanTagsTask{}).Save()
	require.NoError(t, err)
	assert.Len(t, ids, 1)
	select {
	case <-cleaned:
	case <-time.After(5 * time.Second):
		t.Fatal("task was not executed within timeout")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	assert.True(t, client.Stop(ctx), "stop should succeed gracefully")
}
