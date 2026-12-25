package entities

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLocationTypeString(t *testing.T) {
	assert.Equal(t, LocationTypePage, LocationType("page"))
	assert.Equal(t, LocationTypeLocation, LocationType("location"))
	assert.Equal(t, LocationTypeTime, LocationType("time"))
	assert.Equal(t, LocationTypePosition, LocationType("position"))
	assert.Equal(t, LocationTypeNone, LocationType("none"))
}

func TestHighlightStyleConstants(t *testing.T) {
	assert.Equal(t, HighlightStyleHighlight, HighlightStyle("highlight"))
	assert.Equal(t, HighlightStyleUnderline, HighlightStyle("underline"))
	assert.Equal(t, HighlightStyleStrikethrough, HighlightStyle("strikethrough"))
}

func TestWordStatusConstants(t *testing.T) {
	assert.Equal(t, WordStatusPending, WordStatus("pending"))
	assert.Equal(t, WordStatusEnriched, WordStatus("enriched"))
	assert.Equal(t, WordStatusFailed, WordStatus("failed"))
}

func TestSyncTypeConstants(t *testing.T) {
	assert.Equal(t, SyncTypeMetadata, SyncType("metadata"))
}

func TestSyncStatusConstants(t *testing.T) {
	assert.Equal(t, SyncStatusRunning, SyncStatus("running"))
	assert.Equal(t, SyncStatusCompleted, SyncStatus("completed"))
	assert.Equal(t, SyncStatusFailed, SyncStatus("failed"))
}

func TestOAuthProviderConstants(t *testing.T) {
	assert.Equal(t, OAuthProviderDropbox, OAuthProvider("dropbox"))
}
