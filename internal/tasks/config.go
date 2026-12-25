package tasks

import "time"

// Config holds configuration for the task queue system.
type Config struct {
	// Workers is the number of concurrent task workers.
	Workers int

	// ReleaseAfter is when stuck tasks are released back to queue.
	ReleaseAfter time.Duration

	// CleanupInterval is how often to clean up completed tasks.
	CleanupInterval time.Duration
}
