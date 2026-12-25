package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/csrf"
)

// CSRFTemplateField is the template function name for getting the CSRF token field.
const CSRFTemplateField = "csrfField"

// CSRFTokenHeader is the header name for CSRF token in AJAX requests.
const CSRFTokenHeader = "X-CSRF-Token" //nolint:gosec // G101: not a credential, just an HTTP header name

// CSRFMiddleware creates a Gin middleware for CSRF protection.
// It skips CSRF checks for:
// - API routes with valid Bearer token authentication
// - Safe HTTP methods (GET, HEAD, OPTIONS, TRACE)
//
// authService validates bearer tokens before CSRF is skipped.
//
// version tags the stylesheet URLs on the fallback error page (see AssetURL).
func CSRFMiddleware(secret []byte, secure bool, authService *Service, version string) gin.HandlerFunc {
	csrfProtect := csrf.Protect(
		secret,
		csrf.Secure(secure),
		csrf.HttpOnly(true),
		csrf.SameSite(csrf.SameSiteLaxMode), // Lax like the session cookie: Strict re-mints the token on the OAuth return and breaks forms in other tabs
		csrf.Path("/"),
		csrf.ErrorHandler(csrfErrorHandler(version)),
	)

	return func(c *gin.Context) {
		// Skip CSRF for API routes with valid Bearer auth
		if isAPIWithValidBearer(c, authService) {
			c.Next()
			return
		}

		// gorilla/csrf assumes HTTPS and rejects http:// origins unless told otherwise. An https:// Origin
		// means a TLS proxy that doesn't send X-Forwarded-Proto, so those keep the HTTPS checks.
		if !IsHTTPS(c) && !strings.HasPrefix(c.GetHeader("Origin"), "https://") {
			c.Request = csrf.PlaintextHTTPRequest(c.Request)
		}

		// Apply CSRF protection
		handler := csrfProtect(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			// Store the CSRF token in the context for templates
			c.Set("csrf_token", csrf.Token(r))
			// Update request with CSRF context - session middleware runs after this
			// so session context will be added on top of CSRF context
			c.Request = r
			c.Next()
		}))

		handler.ServeHTTP(c.Writer, c.Request)
	}
}

// csrfErrorHandler handles CSRF validation failures.
func csrfErrorHandler(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeCSRFError(w, r, version)
	}
}

func writeCSRFError(w http.ResponseWriter, r *http.Request, version string) {
	accept := r.Header.Get("Accept")
	if strings.Contains(accept, "application/json") {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"CSRF token invalid or missing"}`))
		return
	}

	// For form submissions, redirect back to the original page with an error
	// This provides a better UX than showing a plain text error
	referer := r.Referer()
	if referer != "" {
		// Add error parameter to the referer URL
		separator := "?"
		if strings.Contains(referer, "?") {
			separator = "&"
		}
		http.Redirect(w, r, referer+separator+"error=Session+expired.+Please+try+again.", http.StatusSeeOther)
		return
	}

	// Fallback to HTML error page if no referer
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Session Expired</title>
<link rel="stylesheet" href="` + AssetURL(version, "tokens.css") + `">
<link rel="stylesheet" href="` + AssetURL(version, "style.css") + `">
</head>
<body>
<main class="auth-container">
<div class="auth-form">
<h1>Session expired</h1>
<p class="subtitle">Your session has expired or the form submission was invalid.</p>
<a href="/" class="btn btn-primary">Back to your library</a>
</div>
</main>
</body>
</html>`))
}

// isAPIWithValidBearer checks if this is an API request with a valid Bearer token.
func isAPIWithValidBearer(c *gin.Context, authService *Service) bool {
	authHeader := c.GetHeader("Authorization")
	if !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		return false
	}

	// Extract and validate the token
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 {
		return false
	}

	token := parts[1]
	_, err := authService.ValidateToken(token)
	return err == nil
}

// GetCSRFToken retrieves the CSRF token from the Gin context.
func GetCSRFToken(c *gin.Context) string {
	if token, exists := c.Get("csrf_token"); exists {
		if t, ok := token.(string); ok {
			return t
		}
	}
	return ""
}

// CSRFTokenField returns an HTML hidden input field with the CSRF token.
func CSRFTokenField(c *gin.Context) string {
	token := GetCSRFToken(c)
	if token == "" {
		return ""
	}
	return `<input type="hidden" name="gorilla.csrf.Token" value="` + token + `">`
}
