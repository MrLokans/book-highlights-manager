package http

import (
	"log/slog"
	"net/http"

	tagsdb "github.com/mrlokans/assistant/internal/database/tags"

	"github.com/gin-gonic/gin"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/tasks"
)

// TagsController handles tag management endpoints.
type TagsController struct {
	store      *tagsdb.Repository
	taskClient *tasks.Client
}

// NewTagsController creates a tags controller.
func NewTagsController(store *tagsdb.Repository, taskClient *tasks.Client) *TagsController {
	return &TagsController{store: store, taskClient: taskClient}
}

// GetAllTags returns all tags for the current user
// GET /api/tags
func (tc *TagsController) GetAllTags(c *gin.Context) {
	tags, err := tc.store.GetAllTags()
	if err != nil {
		respondInternalError(c, err, "get all tags")
		return
	}
	c.JSON(http.StatusOK, tags)
}

// CreateTag creates a new tag
// POST /api/tags
func (tc *TagsController) CreateTag(c *gin.Context) {
	var req struct {
		Name string `json:"name" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondBadRequest(c, "name is required")
		return
	}

	tag, err := tc.store.GetOrCreateTag(req.Name)
	if err != nil {
		respondInternalError(c, err, "create tag")
		return
	}

	respondCreated(c, tag)
}

// DeleteTag removes a tag
// DELETE /api/tags/:id
func (tc *TagsController) DeleteTag(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	if err := tc.store.DeleteTag(id); err != nil {
		respondInternalError(c, err, "delete tag")
		return
	}

	if isHTMXRequest(c) {
		tags, _ := tc.store.GetAllTags()
		c.HTML(http.StatusOK, "tags-filter", gin.H{
			"Tags":          tags,
			"SelectedTagID": uint(0),
		})
		return
	}

	respondSuccess(c, "tag deleted")
}

// bindTagID reads the tag to add from the request, creating it if only a name is given.
// On failure it responds with the error and returns false.
func (tc *TagsController) bindTagID(c *gin.Context) (uint, bool) {
	var req struct {
		TagID   uint   `json:"tag_id" form:"tag_id"`
		TagName string `json:"tag_name" form:"tag_name"`
		Q       string `json:"q" form:"q"` // alias for tag_name (used by autocomplete input)
	}
	_ = c.ShouldBind(&req)

	// Use q as fallback for tag_name (autocomplete input uses q)
	if req.TagName == "" && req.Q != "" {
		req.TagName = req.Q
	}

	switch {
	case req.TagID > 0:
		return req.TagID, true
	case req.TagName != "":
		tag, err := tc.store.GetOrCreateTag(req.TagName)
		if err != nil {
			respondInternalError(c, err, "get or create tag")
			return 0, false
		}
		return tag.ID, true
	default:
		respondBadRequest(c, "tag_id or tag_name required")
		return 0, false
	}
}

func (tc *TagsController) respondBookTags(c *gin.Context, bookID uint, message string) {
	book, err := tc.store.GetBookByID(bookID)
	if err != nil {
		respondSuccess(c, message)
		return
	}
	if isHTMXRequest(c) {
		c.HTML(http.StatusOK, "book-tags", gin.H{"Book": book})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": message, "tags": book.Tags})
}

func (tc *TagsController) respondHighlightTags(c *gin.Context, highlightID uint, message string) {
	highlight, err := tc.store.GetHighlightByID(highlightID)
	if err != nil {
		respondSuccess(c, message)
		return
	}
	if isHTMXRequest(c) {
		c.HTML(http.StatusOK, "highlight-tags", highlight)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": message, "tags": highlight.Tags})
}

// AddTagToBook adds a tag to a book
// POST /api/books/:id/tags
func (tc *TagsController) AddTagToBook(c *gin.Context) {
	bookID, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	tagID, ok := tc.bindTagID(c)
	if !ok {
		return
	}

	if err := tc.store.AddTagToBook(bookID, tagID); err != nil {
		respondInternalError(c, err, "add tag to book")
		return
	}

	tc.respondBookTags(c, bookID, "tag added")
}

// RemoveTagFromBook removes a tag from a book
// DELETE /api/books/:id/tags/:tagId
func (tc *TagsController) RemoveTagFromBook(c *gin.Context) {
	bookID, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	tagID, ok := parseIDParam(c, "tagId")
	if !ok {
		return
	}

	if err := tc.store.RemoveTagFromBook(bookID, tagID); err != nil {
		respondInternalError(c, err, "remove tag from book")
		return
	}

	tc.respondBookTags(c, bookID, "tag removed")
}

// AddTagToHighlight adds a tag to a highlight
// POST /api/highlights/:id/tags
func (tc *TagsController) AddTagToHighlight(c *gin.Context) {
	highlightID, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	tagID, ok := tc.bindTagID(c)
	if !ok {
		return
	}

	if err := tc.store.AddTagToHighlight(highlightID, tagID); err != nil {
		respondInternalError(c, err, "add tag to highlight")
		return
	}

	tc.respondHighlightTags(c, highlightID, "tag added")
}

// RemoveTagFromHighlight removes a tag from a highlight
// DELETE /api/highlights/:id/tags/:tagId
func (tc *TagsController) RemoveTagFromHighlight(c *gin.Context) {
	highlightID, ok := parseIDParam(c, "id")
	if !ok {
		return
	}

	tagID, ok := parseIDParam(c, "tagId")
	if !ok {
		return
	}

	if err := tc.store.RemoveTagFromHighlight(highlightID, tagID); err != nil {
		respondInternalError(c, err, "remove tag from highlight")
		return
	}

	tc.respondHighlightTags(c, highlightID, "tag removed")
}

// TagSuggest returns tag suggestions for autocomplete
// GET /api/tags/suggest?q=query
func (tc *TagsController) TagSuggest(c *gin.Context) {
	query := c.Query("q")

	// Require minimum 2 characters for autocomplete
	if len(query) < 2 {
		respondHTMXOrJSON(c, "tag-suggestions", []entities.Tag{})
		return
	}

	tags, err := tc.store.SearchTags(query)
	if err != nil {
		respondInternalError(c, err, "search tags")
		return
	}

	respondHTMXOrJSON(c, "tag-suggestions", tags)
}

// CleanupOrphanTags removes all tags that have no associated books or highlights.
// Requires the task queue to be enabled.
// POST /api/admin/tags/cleanup
func (tc *TagsController) CleanupOrphanTags(c *gin.Context) {
	if tc.taskClient == nil {
		if isHTMXRequest(c) {
			renderFailure(c, http.StatusOK, "tags-cleanup-result", "task queue is not enabled")
			return
		}
		respondError(c, http.StatusServiceUnavailable, "task queue is not enabled")
		return
	}

	task := tasks.CleanupOrphanTagsTask{}
	ids, err := tc.taskClient.Add(task).Save()
	if err != nil {
		slog.Error("Failed to enqueue cleanup task", "error", err)
		if isHTMXRequest(c) {
			renderFailure(c, http.StatusOK, "tags-cleanup-result", "failed to start cleanup task")
			return
		}
		respondInternalError(c, err, "enqueue cleanup task")
		return
	}
	slog.Info("Enqueued CleanupOrphanTagsTask", "task_id", ids[0])

	if isHTMXRequest(c) {
		c.HTML(http.StatusOK, "tags-cleanup-result", gin.H{
			"Success": true,
			"Message": "Cleanup task started",
		})
		return
	}

	respondAccepted(c, "cleanup task started", gin.H{"task_id": ids[0]})
}
