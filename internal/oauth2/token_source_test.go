package oauth2

import (
	"context"
	"testing"
	"time"

	"github.com/mrlokans/assistant/internal/entities"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStaticTokenSource_Token(t *testing.T) {
	tok, err := StaticTokenSource("my-access-token").Token(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "my-access-token", tok)
}

func TestStoredTokenSource_Token(t *testing.T) {
	store := newTestStore(t, "expired")
	ctx := context.Background()

	tok, err := NewStoredTokenSource(refreshProvider{}, store, "expired").Token(ctx)
	require.NoError(t, err)
	assert.Equal(t, "new", tok, "an expired token is refreshed on use")

	stored, err := store.GetToken(entities.OAuthProviderDropbox, "expired")
	require.NoError(t, err)
	assert.Equal(t, "new", stored.AccessToken)

	_, err = NewStoredTokenSource(refreshProvider{}, store, "unknown").Token(ctx)
	assert.ErrorIs(t, err, ErrTokenNotFound)
}

func TestStoredTokenSource_IsExpiringSoon(t *testing.T) {
	ts := &StoredTokenSource{}
	assert.False(t, ts.isExpiringSoon(), "no expiry")

	for in, want := range map[time.Duration]bool{time.Hour: false, 2 * time.Minute: true, -time.Hour: true} {
		at := time.Now().Add(in)
		ts.expiresAt = &at
		assert.Equal(t, want, ts.isExpiringSoon(), in)
	}
}
