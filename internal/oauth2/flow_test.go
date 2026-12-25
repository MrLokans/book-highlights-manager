package oauth2

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewFlowHandler(t *testing.T) {
	p := &mockProvider{name: "test"}
	fh := NewFlowHandler(p, nil)
	assert.NotNil(t, fh)
}

func TestGetManualAuthURL(t *testing.T) {
	p := &mockProvider{name: "test"}
	fh := NewFlowHandler(p, nil)

	authURL, codeVerifier, err := fh.GetManualAuthURL()
	require.NoError(t, err)
	assert.Equal(t, "https://auth", authURL)
	assert.Equal(t, "verifier", codeVerifier)
}

func TestStartWebFlow(t *testing.T) {
	p := &mockProvider{name: "test"}
	fh := NewFlowHandler(p, nil)

	authURL, state, codeVerifier, err := fh.StartWebFlow(WebFlowConfig{
		RedirectURL: "http://localhost/cb",
	})
	require.NoError(t, err)
	assert.Equal(t, "https://auth", authURL)
	assert.Equal(t, "state", state)
	assert.Equal(t, "verifier", codeVerifier)
}

func TestCompleteWebFlow_StateMismatch(t *testing.T) {
	p := &mockProvider{name: "test"}
	fh := NewFlowHandler(p, nil)

	_, err := fh.CompleteWebFlow(context.Background(), "code", "verifier", "http://localhost/cb", "expected", "wrong")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "state mismatch")
}

func TestCompleteWebFlow_Success_NoStore(t *testing.T) {
	p := &mockProvider{name: "test"}
	fh := NewFlowHandler(p, nil)

	result, err := fh.CompleteWebFlow(context.Background(), "code", "verifier", "http://localhost/cb", "state", "state")
	require.NoError(t, err)
	assert.Equal(t, "tok", result.AccessToken)
	assert.Equal(t, "account-123", result.AccountID)
}

func TestCompleteWebFlow_EmptyExpectedState(t *testing.T) {
	p := &mockProvider{name: "test"}
	fh := NewFlowHandler(p, nil)

	// Empty expected state skips verification
	result, err := fh.CompleteWebFlow(context.Background(), "code", "verifier", "", "", "anything")
	require.NoError(t, err)
	assert.Equal(t, "tok", result.AccessToken)
}
