package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrlokans/assistant/internal/audit"
	"github.com/mrlokans/assistant/internal/config"
	auditdb "github.com/mrlokans/assistant/internal/database/audit"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/testutil"
)

func TestLogin_AuditsEveryOutcome(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		passwords  []string
		wantAction string
		wantStatus entities.AuditStatus
		wantUser   bool
	}{
		{"success", []string{"password12345"}, "login", entities.AuditStatusSuccess, true},
		{"failure", []string{"wrong-secret"}, "login_failed", entities.AuditStatusFailed, false},
		{"lockout", []string{"wrong-secret", "wrong-secret"}, "login_lockout", entities.AuditStatusFailed, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := testutil.NewTestDB(t)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			// Each connection to :memory: is its own database; audit writes happen on another goroutine.
			sqlDB.SetMaxOpenConns(1)

			cfg := config.Auth{
				Mode: config.AuthModeLocal, BcryptCost: 10,
				MaxLoginAttempts: 2, RateLimitWindow: time.Minute, LockoutDuration: time.Minute,
			}
			svc := NewService(db, cfg)
			user, err := svc.CreateUser("reader", "reader@example.com", "password12345")
			require.NoError(t, err)

			ac, err := NewController(svc, nil, "../../templates", cfg, "test", audit.NewService(auditdb.NewRepository(db)))
			require.NoError(t, err)
			t.Cleanup(ac.Stop)
			router := gin.New()
			ac.RegisterRoutes(router)

			for _, password := range tt.passwords {
				form := url.Values{"username": {"reader"}, "password": {password}}
				req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				req.RemoteAddr = "203.0.113.7:1234"
				router.ServeHTTP(httptest.NewRecorder(), req)
			}

			var event entities.AuditEvent
			require.Eventually(t, func() bool {
				return db.Where("action = ?", tt.wantAction).Limit(1).Find(&event).RowsAffected == 1
			}, 2*time.Second, 5*time.Millisecond)

			assert.Equal(t, entities.AuditEventAuth, event.EventType)
			assert.Equal(t, tt.wantStatus, event.Status)
			assert.Equal(t, "203.0.113.7", event.IPAddress)
			assert.Contains(t, event.Description, "203.0.113.7")
			assert.Equal(t, tt.wantUser, event.UserID == user.ID)
			for _, password := range tt.passwords {
				assert.NotContains(t, event.Description+event.Metadata+event.ErrorMsg, password)
			}
		})
	}
}
