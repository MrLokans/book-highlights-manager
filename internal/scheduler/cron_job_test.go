package scheduler

import (
	"net/http"
	"testing"
	"time"

	"github.com/mrlokans/assistant/internal/settingsstore"
	"github.com/robfig/cron/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReschedule_ReplacesOldSchedule(t *testing.T) {
	db := obsidianSettings(t, t.TempDir())
	db.settings["obsidian_sync_schedule"] = "0 * * * *"
	sched := NewObsidianSyncScheduler(&mockBookDataSource{}, nil, settingsstore.New(db), nil)

	require.NoError(t, sched.Reschedule())
	db.settings["obsidian_sync_schedule"] = "5 3 1 1 *"
	require.NoError(t, sched.Reschedule())
	assert.Len(t, sched.cron.Entries(), 1)
	next := sched.GetNextRunTime()
	require.NotNil(t, next)
	assert.Equal(t, "01-01 03:05", next.Format("01-02 15:04"))

	db.settings["obsidian_sync_enabled"] = "false"
	require.NoError(t, sched.Reschedule())
	assert.Empty(t, sched.cron.Entries())
	assert.False(t, sched.IsRunning())
}

// Saving settings while a scheduled sync runs used to hang: Stop held the lock the sync needs to finish.
func TestReschedule_AbortsRunningSync(t *testing.T) {
	inFlight := make(chan struct{}, 1)
	_, client := newReadwiseTestClient(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		inFlight <- struct{}{}
		<-r.Context().Done()
	}))
	db := newMockSettingsDB()
	db.settings["readwise_sync_enabled"] = "true"
	db.settings["readwise_sync_token"] = "tok"
	db.settings["readwise_sync_schedule"] = "0 0 1 1 *"
	sched := NewReadwiseSyncScheduler(&mockBookSaver{}, nil, settingsstore.New(db), client, nil)
	// Fire every second, so the test doesn't wait for a real schedule.
	sched.cron = cron.New(cron.WithParser(everySecond{}))
	require.NoError(t, sched.Reschedule())

	select {
	case <-inFlight:
	case <-time.After(5 * time.Second):
		t.Fatal("scheduled sync didn't start")
	}

	done := make(chan error, 1)
	go func() { done <- sched.Reschedule() }()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Reschedule hangs while a sync is running")
	}
	sched.Stop()
	assert.False(t, sched.IsSyncing())
}

type everySecond struct{}

func (everySecond) Parse(string) (cron.Schedule, error) { return cron.Every(time.Second), nil }
