package oauth2

import (
	"context"
	"testing"
	"time"

	"github.com/mrlokans/assistant/internal/entities"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockProvider implements Provider for testing.
type mockProvider struct {
	name entities.OAuthProvider
}

func (m *mockProvider) Name() entities.OAuthProvider { return m.name }
func (m *mockProvider) BuildAuthURL(_ string) (string, string, string, error) {
	return "https://auth", "verifier", "state", nil
}
func (m *mockProvider) ExchangeCode(_ context.Context, _, _, _ string) (*TokenResponse, error) {
	return &TokenResponse{AccessToken: "tok"}, nil
}
func (m *mockProvider) RefreshToken(_ context.Context, _ string) (*TokenResponse, error) {
	return &TokenResponse{AccessToken: "new-tok"}, nil
}
func (m *mockProvider) GetAccountInfo(_ context.Context, _ string) (string, error) {
	return "account-123", nil
}

// --- TokenResponse ---

func TestTokenResponse_ExpiresAt_WithExpiry(t *testing.T) {
	resp := &TokenResponse{ExpiresIn: 3600}
	exp := resp.ExpiresAt()
	require.NotNil(t, exp)
	// Should be roughly 1 hour from now
	assert.WithinDuration(t, time.Now().Add(time.Hour), *exp, 5*time.Second)
}

func TestTokenResponse_ExpiresAt_Zero(t *testing.T) {
	resp := &TokenResponse{ExpiresIn: 0}
	assert.Nil(t, resp.ExpiresAt())
}

func TestTokenResponse_ExpiresAt_Negative(t *testing.T) {
	resp := &TokenResponse{ExpiresIn: -1}
	assert.Nil(t, resp.ExpiresAt())
}
