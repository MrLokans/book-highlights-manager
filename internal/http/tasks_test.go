package http

import (
	"testing"

	"github.com/mikestefanello/backlite"
	"github.com/stretchr/testify/assert"
)

func TestTaskStatusToString(t *testing.T) {
	tests := []struct {
		status   backlite.TaskStatus
		expected string
	}{
		{backlite.TaskStatusPending, "pending"},
		{backlite.TaskStatusRunning, "running"},
		{backlite.TaskStatusSuccess, "success"},
		{backlite.TaskStatusFailure, "failure"},
		{backlite.TaskStatusNotFound, "not_found"},
		{backlite.TaskStatus(99), "unknown"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.expected, taskStatusToString(tt.status))
	}
}
