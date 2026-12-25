package kindle

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mrlokans/assistant/internal/entities"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test fixtures are adapted from https://github.com/biokraft/kindle2readwise/tree/main/tests/fixtures

func TestParser_ParseEntries(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  ClippingEntry
	}{
		{
			"highlight with page and location",
			`The_Power_of_Now (Eckhart Tolle)
- Your Highlight on page 8 | Location 64-65 | Added on Tuesday, April 15, 2025 10:16:21 PM

would change for the better. Values would shift in the flotsam
==========
`,
			ClippingEntry{
				Title: "The_Power_of_Now", Author: "Eckhart Tolle", Type: EntryTypeHighlight, Page: 8, Location: 64, LocationEnd: 65,
				AddedAt: time.Date(2025, 4, 15, 22, 16, 21, 0, time.UTC),
				Text:    "would change for the better. Values would shift in the flotsam",
			},
		},
		{
			"note",
			`The_Power_of_Now (Eckhart Tolle)
- Your Note on page 31 | Location 307 | Added on Tuesday, April 15, 2025 11:33:26 PM

Watch the thinker or be present in the moment
==========
`,
			ClippingEntry{
				Title: "The_Power_of_Now", Author: "Eckhart Tolle", Type: EntryTypeNote, Page: 31, Location: 307,
				AddedAt: time.Date(2025, 4, 15, 23, 33, 26, 0, time.UTC),
				Text:    "Watch the thinker or be present in the moment",
			},
		},
		{
			"location only, day before month",
			`Fahrenheit 451 (Ray Bradbury)
- Your Highlight at location 784-785 | Added on Saturday, 26 March 2016 18:37:26

Who knows who might be the target of the well-read man?
==========
`,
			ClippingEntry{
				Title: "Fahrenheit 451", Author: "Ray Bradbury", Type: EntryTypeHighlight, Location: 784, LocationEnd: 785,
				AddedAt: time.Date(2016, 3, 26, 18, 37, 26, 0, time.UTC),
				Text:    "Who knows who might be the target of the well-read man?",
			},
		},
		{
			"page range only, no author",
			`Harry_Potter_und_die_Kammer_des_Schreckens
- Your Highlight on page 207-208 | Added on Monday, April 21, 2025 8:55:24 PM

Harry drehte sich auf die Seite
==========
`,
			ClippingEntry{
				Title: "Harry_Potter_und_die_Kammer_des_Schreckens", Type: EntryTypeHighlight, Page: 207, PageEnd: 208,
				AddedAt: time.Date(2025, 4, 21, 20, 55, 24, 0, time.UTC),
				Text:    "Harry drehte sich auf die Seite",
			},
		},
		{
			"several lines, no closing separator",
			`Test Book (Test Author)
- Your Highlight on page 1 | Location 10-15 | Added on Wednesday, January 1, 2025 12:00:00 PM

This highlight spans
multiple lines of text
`,
			ClippingEntry{
				Title: "Test Book", Author: "Test Author", Type: EntryTypeHighlight, Page: 1, Location: 10, LocationEnd: 15,
				AddedAt: time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC),
				Text:    "This highlight spans\nmultiple lines of text",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entries, err := NewParser().ParseEntries(strings.NewReader(tt.input))
			require.NoError(t, err)
			assert.Equal(t, []ClippingEntry{tt.want}, entries)
		})
	}
}

func TestParser_Parse_GroupsIntoBooks(t *testing.T) {
	f, err := os.Open("testdata/sample_clippings.txt")
	if err != nil {
		t.Fatalf("failed to open test file: %v", err)
	}
	defer f.Close()

	parser := NewParser()
	books, err := parser.Parse(f)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should have 4 books: The_Power_of_Now, Harry_Potter, The Selfish Gene, Fahrenheit 451
	if len(books) != 4 {
		t.Fatalf("expected 4 books, got %d", len(books))
	}

	// Check Harry Potter book has 2 highlights
	var harryPotter *entities.Book
	for i := range books {
		if strings.Contains(books[i].Title, "Harry_Potter") {
			harryPotter = &books[i]
			break
		}
	}
	if harryPotter == nil {
		t.Fatal("Harry Potter book not found")
	}
	if len(harryPotter.Highlights) != 2 {
		t.Errorf("expected 2 highlights for Harry Potter, got %d", len(harryPotter.Highlights))
	}

	// Check all books have kindle source
	for _, book := range books {
		if book.Source.Name != "kindle" {
			t.Errorf("expected source 'kindle', got '%s'", book.Source.Name)
		}
	}
}

func TestParser_Parse_AttachesNotesToHighlights(t *testing.T) {
	f, err := os.Open("testdata/with_notes.txt")
	if err != nil {
		t.Fatalf("failed to open test file: %v", err)
	}
	defer f.Close()

	parser := NewParser()
	books, err := parser.Parse(f)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(books) != 1 {
		t.Fatalf("expected 1 book, got %d", len(books))
	}

	book := books[0]

	// Should have 3 highlights: 2 regular + 1 note-only
	if len(book.Highlights) != 3 {
		t.Fatalf("expected 3 highlights, got %d", len(book.Highlights))
	}

	// First highlight should have attached note
	firstHighlight := book.Highlights[0]
	assert.Equal(t, time.Date(2025, 4, 15, 22, 16, 21, 0, time.UTC), firstHighlight.HighlightedAt)
	if firstHighlight.Note == "" {
		t.Error("expected first highlight to have attached note")
	}
	if !strings.Contains(firstHighlight.Note, "This is the key insight") {
		t.Errorf("expected note content, got '%s'", firstHighlight.Note)
	}

	// Find standalone note
	var standaloneNote *entities.Highlight
	for i := range book.Highlights {
		if book.Highlights[i].Style == entities.HighlightStyleNoteOnly {
			standaloneNote = &book.Highlights[i]
			break
		}
	}
	if standaloneNote == nil {
		t.Fatal("standalone note not found")
	}
	if !strings.Contains(standaloneNote.Note, "Standalone note") {
		t.Errorf("unexpected standalone note content: %s", standaloneNote.Note)
	}
}

func TestParser_Parse_EdgeCases(t *testing.T) {
	f, err := os.Open("testdata/edge_cases.txt")
	if err != nil {
		t.Fatalf("failed to open test file: %v", err)
	}
	defer f.Close()

	parser := NewParser()
	books, err := parser.Parse(f)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should have 3 books: Greenlights (1 highlight, empty one skipped),
	// Multi-Line Book (1 highlight), Book Without Author (1 highlight)
	// Empty_Content_Book should be skipped entirely
	if len(books) != 3 {
		t.Fatalf("expected 3 books, got %d", len(books))
	}

	// Verify book without author
	var noAuthorBook *entities.Book
	for i := range books {
		if books[i].Title == "Book Without Author" {
			noAuthorBook = &books[i]
			break
		}
	}
	if noAuthorBook == nil {
		t.Fatal("Book Without Author not found")
	}
	if noAuthorBook.Author != "" {
		t.Errorf("expected empty author, got '%s'", noAuthorBook.Author)
	}

	// Verify multi-line book has special characters in title
	var multiLineBook *entities.Book
	for i := range books {
		if strings.Contains(books[i].Title, "Multi-Line") {
			multiLineBook = &books[i]
			break
		}
	}
	if multiLineBook == nil {
		t.Fatal("Multi-Line book not found")
	}
	if multiLineBook.Author != "Jane Doe-Smith" {
		t.Errorf("expected author 'Jane Doe-Smith', got '%s'", multiLineBook.Author)
	}
}

func TestParseTitleAuthor(t *testing.T) {
	tests := []struct {
		input          string
		expectedTitle  string
		expectedAuthor string
	}{
		{
			input:          "The_Power_of_Now (Eckhart Tolle)",
			expectedTitle:  "The_Power_of_Now",
			expectedAuthor: "Eckhart Tolle",
		},
		{
			input:          "The Selfish Gene: 30th Anniversary Edition (Richard Dawkins)",
			expectedTitle:  "The Selfish Gene: 30th Anniversary Edition",
			expectedAuthor: "Richard Dawkins",
		},
		{
			input:          "Harry_Potter_und_die_Kammer_des_Schreckens",
			expectedTitle:  "Harry_Potter_und_die_Kammer_des_Schreckens",
			expectedAuthor: "",
		},
		{
			input:          "Book With (Nested (Parentheses)) (Author Name)",
			expectedTitle:  "Book With (Nested (Parentheses))",
			expectedAuthor: "Author Name",
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			title, author := parseTitleAuthor(tt.input)
			if title != tt.expectedTitle {
				t.Errorf("expected title '%s', got '%s'", tt.expectedTitle, title)
			}
			if author != tt.expectedAuthor {
				t.Errorf("expected author '%s', got '%s'", tt.expectedAuthor, author)
			}
		})
	}
}

func TestParseDate(t *testing.T) {
	tests := []struct {
		input    string
		expected time.Time
	}{
		{
			input:    "- Your Highlight on page 8 | Location 64-64 | Added on Tuesday, April 15, 2025 10:16:21 PM",
			expected: time.Date(2025, 4, 15, 22, 16, 21, 0, time.UTC),
		},
		{
			input:    "- Your Highlight on page 92 | location 1406-1407 | Added on Saturday, 26 March 2016 14:59:39",
			expected: time.Date(2016, 3, 26, 14, 59, 39, 0, time.UTC),
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := parseDate(tt.input)
			if !result.Equal(tt.expected) {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestParseRange(t *testing.T) {
	tests := []struct {
		pattern    *regexp.Regexp
		input      string
		start, end int
	}{
		{pagePattern, "on page 8", 8, 0},
		{pagePattern, "on page 207-207", 207, 207},
		{pagePattern, "page 1-5", 1, 5},
		{pagePattern, "no page here", 0, 0},
		{locationPattern, "Location 64-64", 64, 64},
		{locationPattern, "location 1406-1407", 1406, 1407},
		{locationPattern, "at location 784-785", 784, 785},
		{locationPattern, "Location 307", 307, 0},
		{locationPattern, "no location here", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			start, end := parseRange(tt.pattern, tt.input)
			assert.Equal(t, tt.start, start)
			assert.Equal(t, tt.end, end)
		})
	}
}

func TestParser_ByteOrderMarkIsNotPartOfTheTitle(t *testing.T) {
	entry := "\ufeffBook (Author)\r\n- Your Highlight on page 1 | location 1-2 | Added on Monday, January 1, 2024 10:00:00 AM\r\n\r\nFirst\r\n==========\r\n"
	second := strings.Replace(strings.TrimPrefix(entry, "\ufeff"), "First", "Second", 1)

	books, err := NewParser().Parse(strings.NewReader(entry + second))
	require.NoError(t, err)
	require.Len(t, books, 1)
	assert.Equal(t, "Book", books[0].Title)
	assert.Len(t, books[0].Highlights, 2)
}
