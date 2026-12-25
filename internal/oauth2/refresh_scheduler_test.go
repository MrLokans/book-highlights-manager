package oauth2

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrlokans/assistant/internal/crypto"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/tokenstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// refreshProvider issues a new access token and lets a test act in the middle of a refresh.
type refreshProvider struct {
	Provider
	onRefresh func()
}

func (refreshProvider) Name() entities.OAuthProvider { return entities.OAuthProviderDropbox }

func (p refreshProvider) RefreshToken(context.Context, string) (*TokenResponse, error) {
	if p.onRefresh != nil {
		p.onRefresh()
	}
	return &TokenResponse{AccessToken: "new", ExpiresIn: 3600}, nil
}

func newTestStore(t *testing.T, accounts ...string) *tokenstore.TokenStore {
	t.Helper()
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	store, err := tokenstore.New(tokenstore.Config{DatabasePath: filepath.Join(t.TempDir(), "tokens.db"), EncryptionKey: key})
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	expired := time.Now().Add(-time.Minute)
	for _, account := range accounts {
		require.NoError(t, store.SaveToken(&entities.DecryptedToken{
			Provider: entities.OAuthProviderDropbox, AccountID: account,
			AccessToken: "old", RefreshToken: "refresh", ExpiresAt: &expired,
		}))
	}
	return store
}

func TestRefreshScheduler_RefreshesExpiringToken(t *testing.T) {
	store := newTestStore(t, "a")
	s := NewRefreshScheduler(store, testRegistry(refreshProvider{}), RefreshConfig{RefreshMargin: time.Minute}, nil)

	s.refreshExpiringTokens(context.Background())

	token, err := store.GetToken(entities.OAuthProviderDropbox, "a")
	require.NoError(t, err)
	assert.Equal(t, "new", token.AccessToken)
	assert.Equal(t, "refresh", token.RefreshToken, "kept when the provider sends no new one")
}

func TestRefreshScheduler_TokenDeletedDuringRefresh(t *testing.T) {
	store := newTestStore(t, "a", "b")
	disconnect := func() {
		for _, account := range []string{"a", "b"} {
			assert.NoError(t, store.DeleteToken(entities.OAuthProviderDropbox, account))
		}
	}
	s := NewRefreshScheduler(store, testRegistry(refreshProvider{onRefresh: disconnect}), RefreshConfig{RefreshMargin: time.Minute}, nil)

	assert.NotPanics(t, func() { s.refreshExpiringTokens(context.Background()) })
}

func testRegistry(p Provider) *Registry {
	r := NewRegistry()
	r.Register(p)
	return r
}
