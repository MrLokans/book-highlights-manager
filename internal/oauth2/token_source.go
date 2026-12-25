package oauth2

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/mrlokans/assistant/internal/tokenstore"
)

// TokenSource provides access tokens with automatic refresh capability
type TokenSource interface {
	// Token returns a valid access token, refreshing if necessary
	Token(ctx context.Context) (string, error)
}

// StoredTokenSource provides tokens from the token store with automatic refresh
type StoredTokenSource struct {
	mu sync.Mutex

	provider   Provider
	tokenStore *tokenstore.TokenStore
	accountID  string

	// Cached token data
	accessToken string
	expiresAt   *time.Time
}

// refreshMargin is how long before expiry a token is refreshed on use.
const refreshMargin = 5 * time.Minute

// NewStoredTokenSource creates a TokenSource that retrieves and refreshes tokens from the store
func NewStoredTokenSource(
	provider Provider,
	store *tokenstore.TokenStore,
	accountID string,
) *StoredTokenSource {
	return &StoredTokenSource{
		provider:   provider,
		tokenStore: store,
		accountID:  accountID,
	}
}

// Token returns a valid access token, refreshing if necessary
func (s *StoredTokenSource) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// If we have a valid cached token, return it
	if s.accessToken != "" && !s.isExpiringSoon() {
		return s.accessToken, nil
	}

	// Load from store
	token, err := s.tokenStore.GetToken(s.provider.Name(), s.accountID)
	if err != nil {
		return "", fmt.Errorf("failed to get token from store: %w", err)
	}
	if token == nil {
		return "", fmt.Errorf("%w for provider %s, account %s", ErrTokenNotFound, s.provider.Name(), s.accountID)
	}

	// Update cache
	s.accessToken = token.AccessToken
	s.expiresAt = token.ExpiresAt

	// Check if refresh is needed
	if s.isExpiringSoon() {
		if token.RefreshToken == "" {
			return "", fmt.Errorf("token expired and no refresh token available")
		}

		if err := s.refreshLocked(ctx, token.RefreshToken); err != nil {
			return "", fmt.Errorf("failed to refresh token: %w", err)
		}
	}

	// Update last used timestamp
	_ = s.tokenStore.UpdateLastUsed(s.provider.Name(), s.accountID)

	return s.accessToken, nil
}

// ForceRefresh forces a token refresh
func (s *StoredTokenSource) ForceRefresh(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	token, err := s.tokenStore.GetToken(s.provider.Name(), s.accountID)
	if err != nil {
		return fmt.Errorf("failed to get token from store: %w", err)
	}
	if token == nil {
		return fmt.Errorf("%w for provider %s, account %s", ErrTokenNotFound, s.provider.Name(), s.accountID)
	}
	if token.RefreshToken == "" {
		return fmt.Errorf("no refresh token available")
	}

	return s.refreshLocked(ctx, token.RefreshToken)
}

// refreshLocked performs token refresh (caller must hold the lock)
func (s *StoredTokenSource) refreshLocked(ctx context.Context, refreshToken string) error {
	resp, err := s.provider.RefreshToken(ctx, refreshToken)
	if err != nil {
		return err
	}

	// Update store
	newRefreshToken := resp.RefreshToken
	if newRefreshToken == "" {
		newRefreshToken = refreshToken // Keep existing refresh token if not rotated
	}

	expiresAt := resp.ExpiresAt()
	if err := s.tokenStore.UpdateTokenAfterRefresh(
		s.provider.Name(),
		s.accountID,
		resp.AccessToken,
		newRefreshToken,
		expiresAt,
	); err != nil {
		return fmt.Errorf("failed to save refreshed token: %w", err)
	}

	// Update cache
	s.accessToken = resp.AccessToken
	s.expiresAt = expiresAt

	return nil
}

// isExpiringSoon checks if the token is expired or expiring within the refresh margin
func (s *StoredTokenSource) isExpiringSoon() bool {
	if s.expiresAt == nil {
		return false // No expiry means token doesn't expire
	}
	return time.Now().Add(refreshMargin).After(*s.expiresAt)
}

// StaticTokenSource provides a fixed access token without refresh capability
type StaticTokenSource string

// Token returns the static token.
func (s StaticTokenSource) Token(context.Context) (string, error) {
	return string(s), nil
}
