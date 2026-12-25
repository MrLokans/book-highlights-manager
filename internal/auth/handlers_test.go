package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrlokans/assistant/internal/config"
	"github.com/mrlokans/assistant/internal/entities"
)

// authClient drives the real auth routes and keeps cookies like a browser.
type authClient struct {
	handler http.Handler
	svc     *Service
	cookies []*http.Cookie
}

func newAuthClient(t *testing.T, cfg config.Auth) *authClient {
	t.Helper()
	router, svc, sm := setupTestRouter(t)
	ac, err := NewController(svc, sm, "../../templates", cfg, "test", nil)
	require.NoError(t, err)
	t.Cleanup(ac.Stop)
	ac.RegisterRoutes(router)
	return &authClient{handler: router, svc: svc}
}

func (c *authClient) do(method, path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, cookie := range c.cookies {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	c.handler.ServeHTTP(w, req)
	if set := w.Result().Cookies(); len(set) > 0 {
		c.cookies = set
	}
	return w
}

func (c *authClient) login(password, next string) *httptest.ResponseRecorder {
	return c.do(http.MethodPost, "/login", url.Values{"username": {"reader"}, "password": {password}, "next": {next}})
}

func TestSetup_CreatesOneAdminOnly(t *testing.T) {
	setup := func(username string) url.Values {
		return url.Values{
			"username": {username}, "email": {username + "@example.com"},
			"password": {"password12345"}, "confirm_password": {"password12345"},
		}
	}
	owner := newAuthClient(t, config.Auth{})

	w := owner.do(http.MethodPost, "/setup", setup("reader"))
	assert.Equal(t, "/", w.Header().Get("Location"))
	assert.Equal(t, http.StatusOK, owner.do(http.MethodGet, "/protected", nil).Code, "setup signs the owner in")

	intruder := &authClient{handler: owner.handler}
	w = intruder.do(http.MethodPost, "/setup", setup("intruder"))
	assert.Equal(t, "/login", w.Header().Get("Location"))
	assert.Equal(t, http.StatusFound, intruder.do(http.MethodGet, "/protected", nil).Code)
	_, err := owner.svc.Authenticate("intruder", "password12345")
	assert.ErrorIs(t, err, ErrUserNotFound)
}

func TestLoginAndLogout(t *testing.T) {
	c := newAuthClient(t, config.Auth{})
	_, err := c.svc.CreateUser("reader", "reader@example.com", "password12345")
	require.NoError(t, err)

	c.login("wrong-password", "/")
	assert.Equal(t, http.StatusFound, c.do(http.MethodGet, "/protected", nil).Code)

	for next, want := range map[string]string{"/tags?id=1": "/tags?id=1", "//evil.example": "/", "https://evil.example": "/"} {
		w := c.login("password12345", next)
		assert.Equal(t, http.StatusFound, w.Code)
		assert.Equal(t, want, w.Header().Get("Location"))
	}
	assert.Equal(t, http.StatusOK, c.do(http.MethodGet, "/protected", nil).Code)

	stolen := &authClient{handler: c.handler, cookies: c.cookies}
	assert.Equal(t, "/login", c.do(http.MethodPost, "/logout", nil).Header().Get("Location"))
	assert.Equal(t, http.StatusFound, stolen.do(http.MethodGet, "/protected", nil).Code, "the old cookie stops working too")
}

func TestLogin_RateLimitRefusesCorrectPassword(t *testing.T) {
	c := newAuthClient(t, config.Auth{MaxLoginAttempts: 2})
	_, err := c.svc.CreateUser("reader", "reader@example.com", "password12345")
	require.NoError(t, err)

	c.login("wrong-password", "/")
	c.login("wrong-password", "/")
	assert.Contains(t, c.login("password12345", "/").Body.String(), "Too many login attempts")
	assert.Equal(t, http.StatusFound, c.do(http.MethodGet, "/protected", nil).Code)
}

func TestRateLimiter_WindowAndLockoutExpire(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rl := NewRateLimiter(RateLimitConfig{MaxAttempts: 2, WindowDuration: time.Minute, LockoutDuration: time.Hour, CleanupInterval: 24 * time.Hour})
		defer rl.Stop()

		rl.RecordFailure("ip", "reader")
		time.Sleep(2 * time.Minute)
		locked, _ := rl.RecordFailure("ip", "reader")
		assert.False(t, locked, "the first failure is outside the window")

		locked, _ = rl.RecordFailure("ip", "reader")
		assert.True(t, locked)
		time.Sleep(59 * time.Minute)
		allowed, _ := rl.Allow("ip", "reader")
		assert.False(t, allowed)
		time.Sleep(2 * time.Minute)
		allowed, _ = rl.Allow("ip", "reader")
		assert.True(t, allowed)
	})
}

func TestService_LocksAccountAfterFiveFailures(t *testing.T) {
	db := setupTestDB(t)
	svc := NewService(db, config.Auth{BcryptCost: 4})
	user, err := svc.CreateUser("reader", "reader@example.com", "password12345")
	require.NoError(t, err)

	for range 5 {
		_, err = svc.Authenticate("reader", "wrong-password")
		require.ErrorIs(t, err, ErrInvalidPassword)
	}
	_, err = svc.Authenticate("reader", "password12345")
	require.ErrorIs(t, err, ErrAccountLocked)

	require.NoError(t, db.Model(user).Update("locked_until", time.Now().Add(-time.Second)).Error)
	_, err = svc.Authenticate("reader", "password12345")
	require.NoError(t, err)
	var stored entities.User
	require.NoError(t, db.First(&stored, user.ID).Error)
	assert.Zero(t, stored.FailedLoginCount, "a sign-in starts the count again")
}

func TestService_TokenExpires(t *testing.T) {
	db := setupTestDB(t)
	svc := NewService(db, config.Auth{BcryptCost: 4, TokenExpiry: time.Hour})
	user, err := svc.CreateUser("reader", "reader@example.com", "password12345")
	require.NoError(t, err)
	token, err := svc.GenerateToken(user.ID)
	require.NoError(t, err)

	_, err = svc.ValidateToken(token)
	require.NoError(t, err)
	require.NoError(t, db.Model(user).Update("token_created_at", time.Now().Add(-2*time.Hour)).Error)
	_, err = svc.ValidateToken(token)
	assert.ErrorIs(t, err, ErrTokenExpired)
}
