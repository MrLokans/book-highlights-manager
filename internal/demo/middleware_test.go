package demo

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// serve sends a request through m to a handler that accepts everything.
func serve(m *Middleware, method, path string, header http.Header) *httptest.ResponseRecorder {
	router := gin.New()
	router.Use(m.Handler())
	router.Handle(method, path, func(c *gin.Context) { c.String(http.StatusOK, "OK") })

	req := httptest.NewRequest(method, path, nil)
	req.Header = header
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestMiddleware_BlocksWrites(t *testing.T) {
	tests := []struct {
		enabled      bool
		method, path string
		want         int
	}{
		{true, http.MethodGet, "/test", http.StatusOK},
		{true, http.MethodHead, "/test", http.StatusOK},
		{true, http.MethodOptions, "/test", http.StatusOK},
		{true, http.MethodPost, "/test", http.StatusForbidden},
		{true, http.MethodPut, "/test", http.StatusForbidden},
		{true, http.MethodPatch, "/test", http.StatusForbidden},
		{true, http.MethodDelete, "/test", http.StatusForbidden},
		{true, http.MethodPost, "/login", http.StatusOK},
		{true, http.MethodPost, "/logout", http.StatusOK},
		{true, http.MethodPost, "/auth/callback", http.StatusOK},
		{false, http.MethodPost, "/test", http.StatusOK},
	}
	for _, tt := range tests {
		m := NewMiddleware(tt.enabled)
		assert.Equal(t, tt.enabled, m.IsEnabled())
		assert.Equal(t, tt.want, serve(m, tt.method, tt.path, http.Header{}).Code, "%s %s, enabled: %t", tt.method, tt.path, tt.enabled)
	}
}

func TestMiddleware_BlockedResponse(t *testing.T) {
	m := NewMiddleware(true)

	w := serve(m, http.MethodPost, "/test", http.Header{"Accept": {"application/json"}})
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.JSONEq(t, `{"error": "This action is disabled in demo mode", "demo_mode": true}`, w.Body.String())

	w = serve(m, http.MethodPost, "/test", http.Header{"Hx-Request": {"true"}})
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, "none", w.Header().Get("HX-Reswap"))
	assert.JSONEq(t, `{"showToast": {"message": "This action is disabled in demo mode", "type": "warning"}}`, w.Header().Get("HX-Trigger"))
}

func TestMiddleware_InjectContext(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		NewMiddleware(enabled).InjectContext()(c)
		got, exists := c.Get(ContextKeyDemoMode)
		assert.True(t, exists)
		assert.Equal(t, enabled, got)
	}
}
