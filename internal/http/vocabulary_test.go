package http

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mrlokans/assistant/internal/entities"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVocabulary_AddUpdateDelete(t *testing.T) {
	cfg, db := testConfig(t)
	router := NewRouter(cfg)
	require.NoError(t, db.DB.Create(&entities.Book{Title: "Title", Author: "Author", Highlights: []entities.Highlight{{Text: "An ephemeral thing"}}}).Error)
	stored := func() (word entities.Word) {
		require.NoError(t, db.DB.First(&word).Error)
		return word
	}

	add := `{"word":"ephemeral","context":"ctx","highlight_id":1}`
	require.Equal(t, http.StatusCreated, serve(router, "POST", "/api/vocabulary", add).Code)
	word := stored()
	assert.Equal(t, "ephemeral", word.Word)
	assert.Equal(t, "ctx", word.Context)
	assert.Equal(t, entities.WordStatusPending, word.Status)
	assert.Equal(t, "Title", word.SourceBookTitle)
	assert.Equal(t, "Author", word.SourceBookAuthor)
	assert.Equal(t, "An ephemeral thing", word.SourceHighlightText)
	require.NotNil(t, word.HighlightID)
	require.NotNil(t, word.BookID)

	assert.Equal(t, http.StatusConflict, serve(router, "POST", "/api/vocabulary", add).Code, "same word from the same highlight")
	assert.Equal(t, http.StatusBadRequest, serve(router, "POST", "/api/vocabulary", `{}`).Code)
	var count int64
	db.DB.Model(&entities.Word{}).Count(&count)
	assert.EqualValues(t, 1, count)

	require.NoError(t, db.DB.Model(&word).Updates(entities.Word{Status: entities.WordStatusFailed, EnrichmentError: "not found"}).Error)
	require.Equal(t, http.StatusOK, serve(router, "PATCH", "/api/vocabulary/1", `{"context":"new ctx"}`).Code)
	assert.Equal(t, "new ctx", stored().Context)
	assert.Equal(t, entities.WordStatusFailed, stored().Status, "only a new spelling needs a new lookup")
	require.Equal(t, http.StatusOK, serve(router, "PATCH", "/api/vocabulary/1", `{"word":"transient"}`).Code)
	assert.Equal(t, "transient", stored().Word)
	assert.Equal(t, entities.WordStatusPending, stored().Status)
	assert.Empty(t, stored().EnrichmentError)

	require.Equal(t, http.StatusOK, serve(router, "DELETE", "/api/vocabulary/1", "").Code)
	assert.Equal(t, http.StatusNotFound, serve(router, "GET", "/api/vocabulary/1", "").Code)
	assert.Equal(t, http.StatusNotFound, serve(router, "PATCH", "/api/vocabulary/1", `{"word":"x"}`).Code)
}

func TestVocabulary_Read(t *testing.T) {
	cfg, db := testConfig(t)
	router := NewRouter(cfg)
	require.NoError(t, db.DB.Create(&entities.Book{Title: "Title", Author: "Author", Highlights: []entities.Highlight{{Text: "Text"}}}).Error)
	highlightID := uint(1)
	require.NoError(t, db.DB.Create(&[]entities.Word{
		{Word: "ephemeral", Status: entities.WordStatusPending, HighlightID: &highlightID},
		{Word: "cogent", Status: entities.WordStatusEnriched},
	}).Error)

	tests := []struct {
		path              string
		ephemeral, cogent bool
	}{
		{"/api/vocabulary", true, true},
		{"/api/vocabulary?status=pending", true, false},
		{"/api/vocabulary/search?q=cog", false, true},
		{"/api/vocabulary/1", true, false},
		{"/api/highlights/1/vocabulary", true, false},
		{"/vocabulary", true, true},
	}
	for _, tt := range tests {
		for _, htmx := range []string{"", "true"} {
			w := serve(router, "GET", tt.path, "", "HX-Request", htmx)
			require.Equal(t, http.StatusOK, w.Code, tt.path)
			assert.Equal(t, tt.ephemeral, strings.Contains(w.Body.String(), "ephemeral"), "%s htmx=%s", tt.path, htmx)
			assert.Equal(t, tt.cogent, strings.Contains(w.Body.String(), "cogent"), "%s htmx=%s", tt.path, htmx)
		}
	}

	w := serve(router, "GET", "/api/vocabulary?limit=1&offset=1", "")
	assert.Contains(t, w.Body.String(), `"limit":1,"offset":1,"total":2`)
	assert.NotEqual(t, strings.Contains(w.Body.String(), "ephemeral"), strings.Contains(w.Body.String(), "cogent"), "one word per page")
	assert.Contains(t, serve(router, "GET", "/api/vocabulary", "", "HX-Request", "true").Header().Get("Content-Type"), "text/html")
}
