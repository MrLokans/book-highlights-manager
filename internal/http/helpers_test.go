package http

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

func TestParseIDParam(t *testing.T) {
	for value, want := range map[string]uint{"123": 123, "abc": 0, "-1": 0} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: value}}

		id, ok := parseIDParam(c, "id")

		assert.Equal(t, want, id, value)
		assert.Equal(t, want != 0, ok, value)
		if !ok {
			assert.Equal(t, http.StatusBadRequest, w.Code, value)
			assert.Contains(t, w.Body.String(), "invalid id", value)
		}
	}
}

func TestIsHTMXRequest(t *testing.T) {
	tests := []struct {
		name     string
		header   string
		expected bool
	}{
		{"HTMX request", "true", true},
		{"Non-HTMX request", "", false},
		{"Invalid header", "false", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("GET", "/", nil)
			if tt.header != "" {
				c.Request.Header.Set("HX-Request", tt.header)
			}

			result := isHTMXRequest(c)

			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestRespondNotFound(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	respondNotFound(c, "book")

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), "book not found")
}

func TestRespondError(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	respondError(c, http.StatusConflict, "conflict message")

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Contains(t, w.Body.String(), "conflict message")
}

func TestRespondAccepted(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	respondAccepted(c, "processing", gin.H{"id": 1})

	assert.Equal(t, http.StatusAccepted, w.Code)
	assert.Contains(t, w.Body.String(), "processing")
}

func TestParsePagination(t *testing.T) {
	for query, want := range map[string]Pagination{
		"":                   {Limit: 50},
		"limit=10&offset=20": {Limit: 10, Offset: 20},
		"limit=500":          {Limit: 100}, // capped
		"limit=abc":          {Limit: 50},
		"limit=-5":           {Limit: 50},
		"limit=0":            {Limit: 50},
		"offset=-1":          {Limit: 50},
		"offset=xyz":         {Limit: 50},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/test?"+query, nil)
		assert.Equal(t, want, ParsePagination(c), query)
	}
}

func TestMarkColorAndInitial(t *testing.T) {
	cases := map[string]string{
		"":          "yellow",
		"#FFFFFF00": "yellow", // Kindle/Moon+ ARGB yellow
		"#FF00FF00": "green",
		"#FFFF0000": "pink",
		"#FF0000FF": "blue",
		"#FFFF00FF": "pink",
		"#FFA500":   "orange",
		"#808080":   "yellow",
		"garbage":   "yellow",
	}
	for in, want := range cases {
		assert.Equal(t, want, markColor(in), in)
	}
	assert.Equal(t, "Ż", initial("żółw"))
	assert.Equal(t, "?", initial(""))
}
