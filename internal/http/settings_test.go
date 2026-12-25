package http

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/tokenstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSettingsController_SettingsPage(t *testing.T) {
	controller := NewSettingsController(nil, nil, "", "", nil, nil, true, 4)

	router := newTestRouter(t)
	router.GET("/settings", controller.SettingsPage)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/settings", nil)
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "TEMPLATE:settings")
}

func TestSettingsController_InitDropboxAuth_NoAppKey(t *testing.T) {
	controller := NewSettingsController(nil, nil, "", "", nil, nil, false, 0)

	router := newTestRouter(t)
	router.POST("/settings/oauth/dropbox/init", controller.InitDropboxAuth)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/settings/oauth/dropbox/init", nil)
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "TEMPLATE:settings-error")
}

func TestSettingsController_CheckDropboxToken_NoTokenStore(t *testing.T) {
	controller := NewSettingsController(nil, nil, "", "", nil, nil, false, 0)

	router := newTestRouter(t)
	router.POST("/settings/oauth/dropbox/check", controller.CheckDropboxToken)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/settings/oauth/dropbox/check", nil)
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	// Should render dropbox-status template showing disconnected
	assert.Contains(t, w.Body.String(), "TEMPLATE:dropbox-status")
}

func TestSettingsController_DisconnectDropbox_NoTokenStore(t *testing.T) {
	controller := NewSettingsController(nil, nil, "", "", nil, nil, false, 0)

	router := newTestRouter(t)
	router.POST("/settings/oauth/dropbox/disconnect", controller.DisconnectDropbox)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/settings/oauth/dropbox/disconnect", nil)
	router.ServeHTTP(w, req)

	// Without a token store, disconnect should still return a status
	assert.Contains(t, w.Body.String(), "TEMPLATE:dropbox-status")
}

// --- Pure utility function tests ---

func TestSettingsController_InitDropboxAuth_RedirectsAndStoresVerifier(t *testing.T) {
	controller := NewSettingsController(nil, nil, "app-key", "", nil, nil, false, 0)

	router := newTestRouter(t)
	router.POST("/settings/oauth/dropbox/init", controller.InitDropboxAuth)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "http://app.example.com/settings/oauth/dropbox/init", nil)
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusFound, w.Code)
	loc, err := url.Parse(w.Header().Get("Location"))
	assert.NoError(t, err)
	assert.Equal(t, "www.dropbox.com", loc.Host)
	assert.Equal(t, "app-key", loc.Query().Get("client_id"))
	assert.Equal(t, "http://app.example.com/settings/oauth/dropbox/callback", loc.Query().Get("redirect_uri"))

	cookie := flowCookie(t, w)
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, dropboxCallback, cookie.Path)
	assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", dropboxCallback, nil)
	c.Request.AddCookie(cookie)
	flow, ok := readDropboxFlow(c)
	require.True(t, ok)
	assert.Equal(t, loc.Query().Get("state"), flow.Get("state"))
	assert.NotEmpty(t, flow.Get("verifier"))
	assert.Equal(t, loc.Query().Get("redirect_uri"), flow.Get("redirect"))
}

func flowCookie(t *testing.T, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == dropboxFlowCookie {
			return c
		}
	}
	t.Fatal("no dropbox flow cookie set")
	return nil
}

func TestSettingsController_DropboxCallback_RejectsMissingOrMismatchedFlow(t *testing.T) {
	controller := NewSettingsController(nil, nil, "app-key", "", nil, nil, false, 0)
	router := newTestRouter(t)
	router.POST("/settings/oauth/dropbox/init", controller.InitDropboxAuth)
	router.GET(dropboxCallback, controller.DropboxCallback)

	init := httptest.NewRecorder()
	router.ServeHTTP(init, httptest.NewRequest("POST", "http://app.example.com/settings/oauth/dropbox/init", nil))
	cookie := flowCookie(t, init)

	t.Run("no flow cookie (other browser, or expired)", func(t *testing.T) {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", dropboxCallback+"?code=c&state=s", nil))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("state does not match the cookie", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", dropboxCallback+"?code=c&state=forged", nil)
		req.AddCookie(cookie)
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		// The pending flow is cleared even on failure (single use).
		assert.Equal(t, -1, flowCookie(t, w).MaxAge)
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDropbox_ConnectAndDisconnect(t *testing.T) {
	dir := t.TempDir()
	store, err := tokenstore.New(tokenstore.Config{DatabasePath: dir + "/tokens.db", KeyFilePath: dir + "/key"})
	require.NoError(t, err)
	defer store.Close()

	var verifier, revoked string
	revokeStatus := http.StatusOK
	realTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = realTransport })
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		switch r.URL.Path {
		case "/oauth2/token":
			verifier = r.FormValue("code_verifier")
			_, _ = w.WriteString(`{"access_token":"access","refresh_token":"refresh","token_type":"bearer","expires_in":14400,"account_id":"dbid:1"}`)
		case "/2/auth/token/revoke":
			revoked = r.Header.Get("Authorization")
			w.WriteHeader(revokeStatus)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
		return w.Result(), nil
	})

	controller := NewSettingsController(nil, store, "app-key", "", nil, nil, false, 0)
	router := newTestRouter(t)
	router.POST("/init", controller.InitDropboxAuth)
	router.GET(dropboxCallback, controller.DropboxCallback)
	router.POST("/disconnect", controller.DisconnectDropbox)

	for _, status := range []int{http.StatusOK, http.StatusInternalServerError} {
		revokeStatus = status
		w := serve(router, http.MethodPost, "/init", "")
		authURL, err := url.Parse(w.Header().Get("Location"))
		require.NoError(t, err)
		cookie := flowCookie(t, w)
		w = serve(router, http.MethodGet, dropboxCallback+"?code=code&state="+authURL.Query().Get("state"), "", "Cookie", cookie.Name+"="+cookie.Value)
		require.Equal(t, http.StatusOK, w.Code)
		assert.NotEmpty(t, verifier)

		token, err := store.GetTokenByProvider(entities.OAuthProviderDropbox)
		require.NoError(t, err)
		require.NotNil(t, token)
		assert.Equal(t, "dbid:1", token.AccountID)
		assert.Equal(t, "access", token.AccessToken)
		assert.Equal(t, "refresh", token.RefreshToken)
		require.NotNil(t, token.ExpiresAt)
		assert.WithinDuration(t, time.Now().Add(4*time.Hour), *token.ExpiresAt, time.Minute)

		revoked = ""
		assert.Equal(t, http.StatusOK, serve(router, http.MethodPost, "/disconnect", "").Code)
		assert.Equal(t, "Bearer access", revoked)
		token, err = store.GetTokenByProvider(entities.OAuthProviderDropbox)
		require.NoError(t, err)
		assert.Nil(t, token, "disconnecting works even when Dropbox answers %d", status)
	}
}
