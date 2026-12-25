// Package scheduler manages cron-based background sync operations.
package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/mrlokans/assistant/internal/settingsstore"
	"github.com/robfig/cron/v3"
)

// cronJob runs one function on a cron schedule. Embedded by the sync schedulers.
type cronJob struct {
	name string
	cron *cron.Cron

	mu        sync.RWMutex
	entryID   cron.EntryID
	isRunning bool
	ctx       context.Context // cancelled by Stop; nil while stopped
	cancel    context.CancelFunc
}

func newCronJob(name string) cronJob {
	return cronJob{
		name: name,
		cron: cron.New(cron.WithParser(cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow))),
	}
}

func (j *cronJob) start(schedule string, run func(context.Context)) error {
	j.mu.Lock()
	defer j.mu.Unlock()

	if j.isRunning {
		return nil
	}

	if err := settingsstore.ValidateCronSchedule(schedule); err != nil {
		return fmt.Errorf("invalid cron schedule '%s': %w", schedule, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	entryID, err := j.cron.AddFunc(schedule, func() { run(ctx) })
	if err != nil {
		cancel()
		return fmt.Errorf("failed to schedule sync job: %w", err)
	}

	j.entryID, j.ctx, j.cancel = entryID, ctx, cancel
	j.cron.Start()
	j.isRunning = true

	nextRun, _ := settingsstore.GetNextRunTime(schedule)
	slog.Info(j.name+" scheduler started",
		"schedule", schedule,
		"description", settingsstore.GetCronDescription(schedule),
		"next_run", nextRun)
	return nil
}

// Stop cancels a running sync's context, waits for the sync to finish and clears the schedule.
func (j *cronJob) Stop() {
	j.mu.Lock()
	if !j.isRunning {
		j.mu.Unlock()
		return
	}
	j.cron.Remove(j.entryID) // cron.Stop keeps entries, so they would fire again after a restart
	j.cancel()
	j.ctx, j.cancel = nil, nil
	j.isRunning = false
	finished := j.cron.Stop()
	j.mu.Unlock()

	// Wait without the lock: a running sync needs it to finish.
	<-finished.Done()
	slog.Info(j.name + " scheduler: stopped")
}

// IsRunning returns whether the scheduler is active
func (j *cronJob) IsRunning() bool {
	j.mu.RLock()
	defer j.mu.RUnlock()
	return j.isRunning
}

// GetNextRunTime returns when the next sync will occur, or nil if none is scheduled
func (j *cronJob) GetNextRunTime() *time.Time {
	j.mu.RLock()
	defer j.mu.RUnlock()

	if !j.isRunning {
		return nil
	}
	next := j.cron.Entry(j.entryID).Next
	return &next
}
