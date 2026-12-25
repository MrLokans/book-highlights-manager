package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/mrlokans/assistant/internal/config"
	"github.com/mrlokans/assistant/internal/entities"
)

func setupTestRouter(t *testing.T) (*gin.Engine, *Service, *SessionManager) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	// Setup database
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	if err := db.AutoMigrate(&entities.User{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}

	// Get SQL DB for session store
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("failed to get SQL DB: %v", err)
	}

	// Create sessions table required by sqlite3store
	_, err = sqlDB.Exec(`CREATE TABLE IF NOT EXISTS sessions (
		token TEXT PRIMARY KEY,
		data BLOB NOT NULL,
		expiry REAL NOT NULL
	);
	CREATE INDEX IF NOT EXISTS sessions_expiry_idx ON sessions(expiry);`)
	if err != nil {
		t.Fatalf("failed to create sessions table: %v", err)
	}

	// Create auth config
	cfg := config.Auth{
		Mode:            config.AuthModeLocal,
		SessionLifetime: 24 * time.Hour,
		BcryptCost:      4,
		SecureCookies:   false, // For testing
	}

	// Create service
	svc := NewService(db, cfg)

	// Create session manager
	sm, err := NewSessionManager(sqlDB, cfg)
	if err != nil {
		t.Fatalf("failed to create session manager: %v", err)
	}

	// Create middleware
	middleware := NewMiddleware(svc, sm, cfg)

	// Setup router
	router := gin.New()
	router.Use(sm.SessionLoadSave())
	router.Use(middleware.Handler())

	// Add test routes
	router.GET("/public", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "public"})
	})

	router.GET("/protected", func(c *gin.Context) {
		userID := GetUserID(c)
		c.JSON(http.StatusOK, gin.H{"user_id": userID})
	})

	return router, svc, sm
}

func TestIntegration_NoAuthMode(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cfg := config.Auth{
		Mode: config.AuthModeNone,
	}

	// Create middleware for no-auth mode
	middleware := NewMiddleware(nil, nil, cfg)

	router := gin.New()
	router.Use(middleware.Handler())
	router.GET("/test", func(c *gin.Context) {
		userID := GetUserID(c)
		c.JSON(http.StatusOK, gin.H{"user_id": userID})
	})

	// Request without auth should succeed
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected 200, got %d", w.Code)
	}

	// Should return DefaultUserID
	if !strings.Contains(w.Body.String(), `"user_id":0`) {
		t.Errorf("Expected user_id:0, got %s", w.Body.String())
	}
}

func TestIntegration_TokenGenerateUseRevokeFlow(t *testing.T) {
	router, svc, _ := setupTestRouter(t)

	// Create a user
	user, err := svc.CreateUser("tokenuser", "token@example.com", "password12345")
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Add API route for testing
	router.GET("/api/me", func(c *gin.Context) {
		userID := GetUserID(c)
		c.JSON(http.StatusOK, gin.H{"user_id": userID})
	})

	// Step 1: Generate token
	token, err := svc.GenerateToken(user.ID)
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	// Step 2: Use token to access protected endpoint
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Token authentication failed: %d - %s", w.Code, w.Body.String())
	}

	// Step 3: Revoke token
	err = svc.RevokeToken(user.ID)
	if err != nil {
		t.Fatalf("Failed to revoke token: %v", err)
	}

	// Step 4: Verify revoked token no longer works
	revokedReq := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	revokedReq.Header.Set("Authorization", "Bearer "+token)
	revokedW := httptest.NewRecorder()
	router.ServeHTTP(revokedW, revokedReq)

	if revokedW.Code != http.StatusUnauthorized {
		t.Errorf("Expected 401 with revoked token, got %d", revokedW.Code)
	}

	// Step 5: Generate new token and verify it works
	newToken, err := svc.GenerateToken(user.ID)
	if err != nil {
		t.Fatalf("Failed to generate new token: %v", err)
	}

	newTokenReq := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	newTokenReq.Header.Set("Authorization", "Bearer "+newToken)
	newTokenW := httptest.NewRecorder()
	router.ServeHTTP(newTokenW, newTokenReq)

	if newTokenW.Code != http.StatusOK {
		t.Errorf("New token authentication failed: %d", newTokenW.Code)
	}
}

func TestIntegration_MalformedBearerToken(t *testing.T) {
	router, _, _ := setupTestRouter(t)

	router.GET("/api/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	testCases := []struct {
		name   string
		header string
	}{
		{"Empty Bearer", "Bearer "},
		{"Just Bearer", "Bearer"},
		{"Wrong scheme", "Basic abc123"},
		{"No space", "Bearerabc123"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
			req.Header.Set("Authorization", tc.header)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != http.StatusUnauthorized {
				t.Errorf("%s: expected 401, got %d", tc.name, w.Code)
			}
		})
	}
}
