package http

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/mrlokans/assistant/internal/auth"
)

// ProfileController handles user profile operations.
type ProfileController struct {
	authService *auth.Service
}

// NewProfileController creates a new ProfileController.
func NewProfileController(authService *auth.Service) *ProfileController {
	return &ProfileController{
		authService: authService,
	}
}

// ProfilePage renders the user profile page.
func (pc *ProfileController) ProfilePage(c *gin.Context) {
	userID := auth.GetUserID(c)
	if userID == 0 {
		c.Redirect(http.StatusFound, "/login?next=/profile")
		return
	}

	user, err := pc.authService.GetUserByID(userID)
	if err != nil {
		c.String(http.StatusInternalServerError, "Error loading user: %s", err.Error())
		return
	}

	// Check if user has a token set
	hasToken := user.TokenHash != ""

	RenderPage(c, http.StatusOK, "profile", gin.H{
		"ActivePage": "profile",
		"User":       user,
		"HasToken":   hasToken,
	})
}

// ChangePassword handles password change requests.
func (pc *ProfileController) ChangePassword(c *gin.Context) {
	userID := auth.GetUserID(c)
	if userID == 0 {
		renderFailure(c, http.StatusUnauthorized, "password-result", "Not authenticated")
		return
	}

	currentPassword := c.PostForm("current_password")
	newPassword := c.PostForm("new_password")
	confirmPassword := c.PostForm("confirm_password")

	if newPassword != confirmPassword {
		renderFailure(c, http.StatusBadRequest, "password-result", "New passwords do not match")
		return
	}

	if len(newPassword) < 8 {
		renderFailure(c, http.StatusBadRequest, "password-result", "Password must be at least 8 characters")
		return
	}

	err := pc.authService.ChangePassword(userID, currentPassword, newPassword)
	if err != nil {
		errMsg := "Failed to change password"
		if err == auth.ErrInvalidPassword {
			errMsg = "Current password is incorrect"
		}
		renderFailure(c, http.StatusBadRequest, "password-result", errMsg)
		return
	}

	c.HTML(http.StatusOK, "password-result", gin.H{
		"Success": true,
	})
}

// GenerateToken creates a new API token for the user, replacing any existing one.
func (pc *ProfileController) GenerateToken(c *gin.Context) {
	userID := auth.GetUserID(c)
	if userID == 0 {
		c.HTML(http.StatusUnauthorized, "token-result", gin.H{
			"Error": "Not authenticated",
		})
		return
	}

	token, err := pc.authService.GenerateToken(userID)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "token-result", gin.H{
			"Error": "Failed to generate token: " + err.Error(),
		})
		return
	}

	c.HTML(http.StatusOK, "token-result", gin.H{
		"Token": token,
	})
}

// RevokeToken removes the user's API token.
func (pc *ProfileController) RevokeToken(c *gin.Context) {
	userID := auth.GetUserID(c)
	if userID == 0 {
		c.HTML(http.StatusUnauthorized, "token-result", gin.H{
			"Error": "Not authenticated",
		})
		return
	}

	err := pc.authService.RevokeToken(userID)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "token-result", gin.H{
			"Error": "Failed to revoke token: " + err.Error(),
		})
		return
	}

	c.HTML(http.StatusOK, "token-result", gin.H{
		"Revoked": true,
	})
}
