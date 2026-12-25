package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mrlokans/assistant/internal/config"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// bearerService returns a service and a valid API token for it.
func bearerService(t *testing.T) (*Service, string) {
	t.Helper()
	svc := NewService(setupTestDB(t), config.Auth{BcryptCost: 4, TokenExpiry: time.Hour})
	user, err := svc.CreateUser("tester", "tester@example.com", "Str0ng-Passw0rd!")
	if err != nil {
		t.Fatal(err)
	}
	token, err := svc.GenerateToken(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	return svc, token
}

func TestCSRFMiddleware_BearerAuth(t *testing.T) {
	svc, token := bearerService(t)
	router := gin.New()
	router.Use(CSRFMiddleware([]byte("test-secret-key-32-bytes-long!!"), false, svc, "test"))
	router.POST("/api/test", func(c *gin.Context) { c.Status(http.StatusOK) })

	for header, want := range map[string]int{
		"Bearer " + token:  http.StatusOK,
		"bEaReR " + token:  http.StatusOK,
		"Bearer wrong":     http.StatusForbidden,
		"Basic dXNlcjpwdw": http.StatusForbidden,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/test", nil)
		req.Header.Set("Authorization", header)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		if rr.Code != want {
			t.Errorf("Authorization %.7s...: got %d, want %d", header, rr.Code, want)
		}
	}
}

func TestCSRFMiddleware_AllowsGET(t *testing.T) {
	secret := []byte("test-secret-key-32-bytes-long!!")

	router := gin.New()
	router.Use(CSRFMiddleware(secret, false, nil, "test"))
	router.GET("/test", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	// GET requests should be allowed without CSRF token
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("Expected 200 for GET request, got %d", rr.Code)
	}
}

func TestCSRFMiddleware_BlocksPOSTWithoutToken(t *testing.T) {
	secret := []byte("test-secret-key-32-bytes-long!!")

	router := gin.New()
	router.Use(CSRFMiddleware(secret, false, nil, "test"))
	router.POST("/test", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	// POST without CSRF token should be blocked
	req := httptest.NewRequest(http.MethodPost, "/test", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("Expected 403 for POST without CSRF token, got %d", rr.Code)
	}
}

func TestCSRFMiddleware_SetsTokenInContext(t *testing.T) {
	secret := []byte("test-secret-key-32-bytes-long!!")

	var csrfToken string
	router := gin.New()
	router.Use(CSRFMiddleware(secret, false, nil, "test"))
	router.GET("/test", func(c *gin.Context) {
		csrfToken = GetCSRFToken(c)
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if csrfToken == "" {
		t.Error("Expected CSRF token to be set in context")
	}
}

// Browsers send Origin on every form post; gorilla/csrf assumes HTTPS unless told otherwise.
func TestCSRFMiddleware_ChecksOriginAgainstRequestScheme(t *testing.T) {
	router := gin.New()
	router.Use(CSRFMiddleware([]byte("test-secret-key-32-bytes-long!!"), false, nil, "test"))
	router.GET("/form", func(c *gin.Context) { c.String(http.StatusOK, GetCSRFToken(c)) })
	router.POST("/form", func(c *gin.Context) { c.Status(http.StatusOK) })

	page := httptest.NewRecorder()
	router.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/form", nil))

	tests := []struct {
		name, origin, forwardedProto string
		want                         int
	}{
		{"plain http", "http://example.com", "", http.StatusOK},
		{"https proxy", "https://example.com", "https", http.StatusOK},
		{"https proxy without X-Forwarded-Proto", "https://example.com", "", http.StatusOK},
		{"http origin on an https site", "http://example.com", "https", http.StatusForbidden},
		{"other host over http", "http://evil.test", "", http.StatusForbidden},
		{"other host over https", "https://evil.test", "", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/form", nil)
			req.Header.Set("Origin", tt.origin)
			req.Header.Set("X-CSRF-Token", page.Body.String())
			if tt.forwardedProto != "" {
				req.Header.Set("X-Forwarded-Proto", tt.forwardedProto)
			}
			for _, cookie := range page.Result().Cookies() {
				req.AddCookie(cookie)
			}
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)
			if rr.Code != tt.want {
				t.Errorf("got %d, want %d", rr.Code, tt.want)
			}
		})
	}
}

func TestGetCSRFToken_NoToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	token := GetCSRFToken(c)
	if token != "" {
		t.Errorf("Expected empty token, got %s", token)
	}
}

func TestGetCSRFToken_WithToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("csrf_token", "test-token-123")

	token := GetCSRFToken(c)
	if token != "test-token-123" {
		t.Errorf("Expected 'test-token-123', got '%s'", token)
	}
}

func TestCSRFTokenField_NoToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	field := CSRFTokenField(c)
	if field != "" {
		t.Errorf("Expected empty field, got '%s'", field)
	}
}

func TestCSRFTokenField_WithToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("csrf_token", "abc123")

	field := CSRFTokenField(c)
	expected := `<input type="hidden" name="gorilla.csrf.Token" value="abc123">`
	if field != expected {
		t.Errorf("Expected '%s', got '%s'", expected, field)
	}
}

func TestCSRFErrorHandler_JSON(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("Accept", "application/json")

	csrfErrorHandler("test")(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("Expected 403, got %d", rr.Code)
	}

	contentType := rr.Header().Get("Content-Type")
	if contentType != "application/json" {
		t.Errorf("Expected Content-Type application/json, got %s", contentType)
	}
}

func TestCSRFErrorHandler_HTML(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("Accept", "text/html")

	csrfErrorHandler("test")(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("Expected 403, got %d", rr.Code)
	}
}
