package oauth2

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mrlokans/assistant/internal/audit"
	"github.com/mrlokans/assistant/internal/tokenstore"
)

// RefreshConfig contains configuration for the token refresh scheduler
type RefreshConfig struct {
	CheckInterval time.Duration // How often to check for expiring tokens
	RefreshMargin time.Duration // Refresh tokens expiring within this duration
}

// RefreshScheduler handles background token refresh for one provider's accounts
type RefreshScheduler struct {
	tokenStore   *tokenstore.TokenStore
	provider     Provider
	config       RefreshConfig
	auditService *audit.Service

	stopCh chan struct{}
	doneCh chan struct{}
}

// NewRefreshScheduler creates a new token refresh scheduler
func NewRefreshScheduler(
	store *tokenstore.TokenStore,
	provider Provider,
	config RefreshConfig,
	auditService *audit.Service,
) *RefreshScheduler {
	return &RefreshScheduler{
		tokenStore:   store,
		provider:     provider,
		config:       config,
		auditService: auditService,
		stopCh:       make(chan struct{}),
		doneCh:       make(chan struct{}),
	}
}

// Start begins the background refresh scheduler
func (s *RefreshScheduler) Start(ctx context.Context) {
	slog.Info("OAuth2 token refresh scheduler started", "interval", s.config.CheckInterval, "margin", s.config.RefreshMargin)

	ticker := time.NewTicker(s.config.CheckInterval)
	defer ticker.Stop()

	// Run an initial check
	s.refreshExpiringTokens(ctx)

	for {
		select {
		case <-ticker.C:
			s.refreshExpiringTokens(ctx)
		case <-s.stopCh:
			slog.Info("OAuth2 token refresh scheduler stopping")
			close(s.doneCh)
			return
		case <-ctx.Done():
			slog.Info("OAuth2 token refresh scheduler context cancelled")
			close(s.doneCh)
			return
		}
	}
}

// Stop gracefully stops the scheduler
func (s *RefreshScheduler) Stop() {
	close(s.stopCh)
	<-s.doneCh
}

func (s *RefreshScheduler) refreshExpiringTokens(ctx context.Context) {
	name := s.provider.Name()
	tokens, err := s.tokenStore.ListTokens(name)
	if err != nil {
		slog.Error("Error refreshing tokens", "provider", name, "error", err)
		return
	}

	for _, token := range tokens {
		if !token.IsExpiringSoon(s.config.RefreshMargin) {
			continue
		}

		err := NewStoredTokenSource(s.provider, s.tokenStore, token.AccountID).ForceRefresh(ctx)
		if errors.Is(err, ErrTokenNotFound) {
			continue // disconnected since the listing
		}
		if err != nil {
			slog.Error("Failed to refresh token", "provider", name, "account", token.AccountID, "error", err)
			s.logAudit(fmt.Sprintf("Failed to refresh %s token for %s", name, token.AccountID), err)
			continue
		}

		slog.Info("Successfully refreshed token", "provider", name, "account", token.AccountID)
		s.logAudit(fmt.Sprintf("Refreshed %s token for %s", name, token.AccountID), nil)
	}
}

func (s *RefreshScheduler) logAudit(description string, err error) {
	if s.auditService == nil {
		return
	}
	s.auditService.LogSync(0, "oauth_token_refresh", description, err)
}
