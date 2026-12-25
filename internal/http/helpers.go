package http

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/mrlokans/assistant/internal/audit"
	"github.com/mrlokans/assistant/internal/auth"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/exporters"
)

// ParsePageParam extracts and validates a page number from query parameters.
// Returns 1 if the parameter is missing, invalid, or less than 1.
func ParsePageParam(c *gin.Context) int {
	pageStr := c.DefaultQuery("page", "1")
	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		return 1
	}
	return page
}

// --- Response Types ---

// ErrorResponse is the standard error response format for all API errors.
type ErrorResponse struct {
	Error   string `json:"error"`
	Code    string `json:"code,omitempty"`    // machine-readable error code
	Details any    `json:"details,omitempty"` // additional context (validation errors, etc.)
}

// SuccessResponse is a standard success response with optional data.
type SuccessResponse struct {
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// Pagination holds parsed and validated pagination parameters.
type Pagination struct {
	Limit  int
	Offset int
}

const (
	defaultPaginationLimit = 50
	maxPaginationLimit     = 100
)

// ParsePagination extracts limit and offset from query parameters with validation.
// Defaults to limit=50, offset=0. Limit is capped at 100.
// An optional default limit can be passed to override the default of 50.
func ParsePagination(c *gin.Context, defaultLimit ...int) Pagination {
	limit := defaultPaginationLimit
	if len(defaultLimit) > 0 && defaultLimit[0] > 0 {
		limit = defaultLimit[0]
	}

	if limitStr := c.Query("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}
	if limit > maxPaginationLimit {
		limit = maxPaginationLimit
	}

	offset := 0
	if offsetStr := c.Query("offset"); offsetStr != "" {
		if o, err := strconv.Atoi(offsetStr); err == nil && o >= 0 {
			offset = o
		}
	}

	return Pagination{Limit: limit, Offset: offset}
}

// PaginatedResponse wraps paginated data with metadata.
type PaginatedResponse struct {
	Data       any   `json:"data"`
	Total      int64 `json:"total"`
	Limit      int   `json:"limit"`
	Offset     int   `json:"offset"`
	HasMore    bool  `json:"has_more"`
	TotalPages int   `json:"total_pages,omitempty"`
}

// NewPaginatedResponse creates a PaginatedResponse with computed metadata.
func NewPaginatedResponse(data any, total int64, p Pagination) PaginatedResponse {
	totalPages := 0
	if p.Limit > 0 {
		totalPages = (int(total) + p.Limit - 1) / p.Limit
	}
	return PaginatedResponse{
		Data:       data,
		Total:      total,
		Limit:      p.Limit,
		Offset:     p.Offset,
		HasMore:    int64(p.Offset+p.Limit) < total,
		TotalPages: totalPages,
	}
}

// --- Error Response Helpers ---

// respondBadRequest sends a 400 Bad Request response.
func respondBadRequest(c *gin.Context, message string) {
	c.JSON(http.StatusBadRequest, ErrorResponse{Error: message})
}

// respondNotFound sends a 404 Not Found response.
func respondNotFound(c *gin.Context, resource string) {
	c.JSON(http.StatusNotFound, ErrorResponse{Error: resource + " not found"})
}

// respondInternalError logs the error and sends a 500 Internal Server Error response.
// The actual error is logged but not exposed to the client.
func respondInternalError(c *gin.Context, err error, context string) {
	slog.Error("Internal error", "context", context, "error", err)
	c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "internal server error"})
}

// respondError sends an error response with the given status code.
// Use the specific helpers (respondBadRequest, respondNotFound, etc.) when possible.
func respondError(c *gin.Context, status int, message string) {
	c.JSON(status, ErrorResponse{Error: message})
}

// --- Success Response Helpers ---

// respondSuccess sends a 200 OK response with a message.
func respondSuccess(c *gin.Context, message string) {
	c.JSON(http.StatusOK, SuccessResponse{Message: message})
}

// respondCreated sends a 201 Created response with data.
func respondCreated(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, data)
}

// respondAccepted sends a 202 Accepted response (for async operations).
func respondAccepted(c *gin.Context, message string, data any) {
	c.JSON(http.StatusAccepted, SuccessResponse{Message: message, Data: data})
}

// --- Parameter Parsing ---

// parseIDParam extracts and validates an unsigned integer ID from URL parameters.
// Returns the parsed ID or responds with a 400 error and returns 0, false.
func parseIDParam(c *gin.Context, paramName string) (uint, bool) {
	idStr := c.Param(paramName)
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		respondBadRequest(c, "invalid "+paramName)
		return 0, false
	}
	return uint(id), true
}

// parseQueryID extracts and validates an unsigned integer ID from query parameters.
// Returns the parsed ID or responds with a 400 error and returns 0, false.
func parseQueryID(c *gin.Context, paramName string) (uint, bool) {
	idStr := c.Query(paramName)
	if idStr == "" {
		respondBadRequest(c, paramName+" is required")
		return 0, false
	}
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		respondBadRequest(c, "invalid "+paramName)
		return 0, false
	}
	return uint(id), true
}

// isFormPost reports whether the body is an HTML form rather than JSON.
// Browsers leave unticked checkboxes out of a form, so there a missing field means "off".
func isFormPost(c *gin.Context) bool {
	return c.ContentType() == gin.MIMEPOSTForm || c.ContentType() == gin.MIMEMultipartPOSTForm
}

// --- HTMX Support ---

// isHTMXRequest returns true if the request is an HTMX request.
func isHTMXRequest(c *gin.Context) bool {
	return c.GetHeader("HX-Request") == "true"
}

// respondHTMXOrJSON renders an HTML template for HTMX requests or returns JSON otherwise.
// For HTMX requests, it renders the template with the given data.
// For regular requests, it returns JSON with the given data.
func respondHTMXOrJSON(c *gin.Context, template string, data any) {
	if isHTMXRequest(c) {
		c.HTML(http.StatusOK, template, data)
		return
	}
	c.JSON(http.StatusOK, data)
}

// --- Page Rendering ---

// RenderPage renders an HTML template with automatic injection of common context
// (Auth, Demo, Analytics, Version). Pass page-specific data in the data map.
func RenderPage(c *gin.Context, status int, template string, data gin.H) {
	if data == nil {
		data = gin.H{}
	}
	if _, exists := data["ActivePage"]; !exists {
		data["ActivePage"] = ""
	}
	// Inject common template context
	data["Auth"] = GetAuthTemplateData(c)
	data["Demo"] = GetDemoTemplateData(c)
	data["Analytics"] = GetAnalyticsTemplateData(c)
	data["Version"] = GetVersionTemplateData(c)

	c.HTML(status, template, data)
}

// --- Legacy Helpers (deprecated, use typed alternatives above) ---

// jsonError responds with a JSON error in a consistent format.
//
// Deprecated: Use respondBadRequest, respondNotFound, or respondError instead.
func jsonError(c *gin.Context, status int, message string) {
	c.JSON(status, ErrorResponse{Error: message})
}

// importBooks saves and exports books and records the import in the audit log.
func importBooks(c *gin.Context, exporter exporters.BookExporter, auditService *audit.Service, source, sourceName string, books []entities.Book) (exporters.ExportResult, error) {
	result, err := exporter.Export(books)

	if auditService != nil {
		auditErr := err
		if auditErr == nil {
			auditErr = result.Failures()
		}
		desc := fmt.Sprintf("Imported %d books with %d highlights (%d new) from %s", result.BooksProcessed, result.HighlightsProcessed, result.HighlightsAdded, sourceName)
		auditService.LogImport(auth.GetUserID(c), source, desc, result.BooksProcessed, result.HighlightsProcessed, auditErr)
	}
	return result, err
}

// failureWarnings lists what an import couldn't store, for the "import-result" template.
func failureWarnings(result exporters.ExportResult) []string {
	if err := result.Failures(); err != nil {
		return []string{"Some books were not fully imported, " + err.Error()}
	}
	return nil
}
