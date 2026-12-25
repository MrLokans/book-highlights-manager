package exporters

import (
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/utils"
)

// MarkdownExporter writes books and highlights as markdown files with YAML frontmatter.
type MarkdownExporter struct {
	ExportDir string // Directory for markdown exports
	Result    ExportResult
}

// NewMarkdownExporter creates an exporter targeting the given directory.
func NewMarkdownExporter(exportDir string) *MarkdownExporter {
	return &MarkdownExporter{
		ExportDir: exportDir,
		Result:    ExportResult{},
	}
}

// ErrExportDirNotConfigured is returned when the export directory is not configured
var ErrExportDirNotConfigured = fmt.Errorf("obsidian export directory not configured")

func (exporter *MarkdownExporter) ensureDirs() (string, error) {
	// Check if export directory is configured
	if exporter.ExportDir == "" {
		return "", ErrExportDirNotConfigured
	}

	if _, err := os.Stat(exporter.ExportDir); os.IsNotExist(err) {
		return "", fmt.Errorf("export directory does not exist: %s", exporter.ExportDir)
	}

	return exporter.ExportDir, nil
}

func (exporter *MarkdownExporter) exportBook(book entities.Book, exportDir string) (string, error) {
	// Determine source folder
	sourceFolder := "unknown"
	if book.Source.Name != "" {
		sourceFolder = book.Source.Name
	}

	// Create source subdirectory
	sourceDir := fmt.Sprintf("%s/%s", exportDir, sourceFolder)
	// 0755, not 0750: the export dir lives in a synced vault, and the sync
	// daemon (e.g. Syncthing) runs as another user. If it can't enter a
	// subdirectory, its file watcher fails for the whole vault. The notes
	// themselves are written 0644 anyway.
	if err := os.MkdirAll(sourceDir, 0755); err != nil { //nolint:gosec // G301: must be world-readable for vault sync, see above
		return "", fmt.Errorf("failed to create source directory: %w", err)
	}

	// Sanitize title for filename
	safeTitle := sanitizeFilename(book.Title)
	outputPath := fmt.Sprintf("%s/%s.md", sourceDir, safeTitle)

	fmt.Printf("Exporting book: %s to %s\n", book.Title, outputPath)

	if err := writeNote(outputPath, GenerateMarkdown(&book)); err != nil {
		return "", err
	}
	return outputPath, nil
}

// writeNote leaves a file that already has this content alone, so vault sync sees no change.
func writeNote(path, content string) error {
	path = filepath.Clean(path)
	if current, err := os.ReadFile(path); err == nil && string(current) == content {
		return nil
	}
	return os.WriteFile(path, []byte(content), 0o644) //nolint:gosec // G306: must be world-readable for vault sync
}

// noteDate formats the day a record was stored; records that never were get today's date.
func noteDate(added time.Time) string {
	if added.IsZero() {
		added = time.Now()
	}
	return added.Local().Format("2006-01-02")
}

// sanitizeFilename removes/replaces characters that are invalid in filenames
func sanitizeFilename(name string) string {
	// Replace problematic characters with safe alternatives
	replacer := strings.NewReplacer(
		"/", "-",
		"\\", "-",
		":", "-",
		"*", "",
		"?", "",
		"\"", "'",
		"<", "",
		">", "",
		"|", "-",
	)
	return replacer.Replace(name)
}

// GenerateMarkdown renders a book and its highlights as a markdown string.
func GenerateMarkdown(book *entities.Book) string {
	var builder strings.Builder

	sourceFolder := "unknown"
	if book.Source.Name != "" {
		sourceFolder = book.Source.Name
	}

	fmt.Fprintf(&builder, "---\n")
	fmt.Fprintf(&builder, "content_source: %s\n", sourceFolder)
	fmt.Fprintf(&builder, "content_type: book_highlights\n")
	fmt.Fprintf(&builder, "created_at: %s\n", noteDate(book.CreatedAt))
	fmt.Fprintf(&builder, "title: \"%s\"\n", strings.ReplaceAll(book.Title, "\"", "\\\""))
	fmt.Fprintf(&builder, "author: \"%s\"\n", strings.ReplaceAll(book.Author, "\"", "\\\""))
	fmt.Fprintf(&builder, "highlights_count: %d\n", len(book.Highlights))

	// Include book tags in YAML frontmatter
	fmt.Fprintf(&builder, "tags: [%s]\n", strings.Join(collectAllTags(book), ", "))

	// Count favorites for summary
	favoriteCount := countFavorites(book.Highlights)
	if favoriteCount > 0 {
		fmt.Fprintf(&builder, "favorite_count: %d\n", favoriteCount)
	}

	fmt.Fprintf(&builder, "---\n\n")

	// Book header with author
	fmt.Fprintf(&builder, "# %s\n", book.Title)
	if book.Author != "" {
		fmt.Fprintf(&builder, "*by %s*\n\n", book.Author)
	} else {
		fmt.Fprintf(&builder, "\n")
	}

	fmt.Fprintf(&builder, "## Highlights\n\n")

	for _, highlight := range book.Highlights {
		renderHighlight(&builder, &highlight)
	}

	return builder.String()
}

// renderHighlight renders a single highlight using Obsidian callout syntax
func renderHighlight(builder *strings.Builder, highlight *entities.Highlight) {
	calloutType := getCalloutType(highlight)

	// Build callout header with timestamp
	timestamp := formatHighlightTime(highlight)

	// Add chapter/bookmark info if available
	locationInfo := ""
	if highlight.Chapter != "" {
		locationInfo = fmt.Sprintf(" • %s", highlight.Chapter)
	}

	// Add favorite marker to callout header
	favoriteMarker := ""
	if highlight.IsFavorite {
		favoriteMarker = "⭐ "
	}

	fmt.Fprintf(builder, "> [!%s] %s%s%s\n", calloutType, favoriteMarker, timestamp, locationInfo)

	// Format the highlight text with proper callout indentation
	text := strings.TrimSpace(highlight.Text)
	for _, line := range strings.Split(text, "\n") {
		fmt.Fprintf(builder, "> %s\n", line)
	}

	// Add note if present
	if highlight.Note != "" {
		fmt.Fprintf(builder, "> \n")
		fmt.Fprintf(builder, "> **Note:** %s\n", highlight.Note)
	}

	// Add style indicators for underline/strikethrough
	var indicators []string
	if highlight.Style == entities.HighlightStyleUnderline {
		indicators = append(indicators, "📝 underlined")
	}
	if highlight.Style == entities.HighlightStyleStrikethrough {
		indicators = append(indicators, "❌ crossed out")
	}
	if len(indicators) > 0 {
		fmt.Fprintf(builder, "> \n")
		fmt.Fprintf(builder, "> *%s*\n", strings.Join(indicators, " • "))
	}

	// Add highlight-specific tags if present
	if len(highlight.Tags) > 0 {
		highlightTags := make([]string, len(highlight.Tags))
		for i, tag := range highlight.Tags {
			highlightTags[i] = "#" + strings.ReplaceAll(tag.Name, " ", "-")
		}
		fmt.Fprintf(builder, "> \n")
		fmt.Fprintf(builder, "> Tags: %s\n", strings.Join(highlightTags, " "))
	}

	fmt.Fprintf(builder, "\n")
}

// getCalloutType determines the Obsidian callout type based on highlight properties
func getCalloutType(highlight *entities.Highlight) string {
	// Style takes priority
	switch highlight.Style {
	case entities.HighlightStyleStrikethrough:
		return "failure"
	case entities.HighlightStyleUnderline:
		return "success"
	}

	// Then check color
	if highlight.Color != "" {
		return utils.ColorToCalloutType(highlight.Color)
	}

	return "quote"
}

// formatHighlightTime returns a formatted timestamp string for the highlight
func formatHighlightTime(highlight *entities.Highlight) string {
	if !highlight.HighlightedAt.IsZero() {
		return highlight.HighlightedAt.Format("2006-01-02 15:04")
	}
	return "(no date)"
}

// collectAllTags gathers unique tags from book and all its highlights
func collectAllTags(book *entities.Book) []string {
	tagMap := make(map[string]bool)

	// Always include base tags
	tagMap["highlights"] = true
	tagMap["books"] = true

	// Add book-level tags
	for _, tag := range book.Tags {
		tagMap[tag.Name] = true
	}

	// Add highlight-level tags
	for _, highlight := range book.Highlights {
		for _, tag := range highlight.Tags {
			tagMap[tag.Name] = true
		}
	}

	// Sorted, so an unchanged book gives an unchanged file.
	return slices.Sorted(maps.Keys(tagMap))
}

// countFavorites counts how many highlights are marked as favorites
func countFavorites(highlights []entities.Highlight) int {
	count := 0
	for _, h := range highlights {
		if h.IsFavorite {
			count++
		}
	}
	return count
}

// GenerateVocabularyMarkdown generates markdown content for all vocabulary words
func GenerateVocabularyMarkdown(words []entities.Word) string {
	var builder strings.Builder

	var oldest time.Time
	for i := range words {
		if added := words[i].CreatedAt; oldest.IsZero() || added.Before(oldest) {
			oldest = added
		}
	}
	fmt.Fprintf(&builder, "---\n")
	fmt.Fprintf(&builder, "content_type: vocabulary\n")
	fmt.Fprintf(&builder, "created_at: %s\n", noteDate(oldest))
	fmt.Fprintf(&builder, "word_count: %d\n", len(words))

	// Count enriched words
	enrichedCount := 0
	for _, w := range words {
		if w.Status == entities.WordStatusEnriched {
			enrichedCount++
		}
	}
	fmt.Fprintf(&builder, "enriched_count: %d\n", enrichedCount)
	fmt.Fprintf(&builder, "tags: [vocabulary, words]\n")
	fmt.Fprintf(&builder, "---\n\n")
	fmt.Fprintf(&builder, "# Vocabulary\n\n")
	fmt.Fprintf(&builder, "A collection of %d words saved from reading highlights.\n\n", len(words))

	for _, word := range words {
		writeWordEntry(&builder, word)
	}

	return builder.String()
}

func writeWordEntry(builder *strings.Builder, word entities.Word) {
	fmt.Fprintf(builder, "## %s\n\n", word.Word)

	if word.SourceBookTitle != "" {
		fmt.Fprintf(builder, "**Source:** %s", word.SourceBookTitle)
		if word.SourceBookAuthor != "" {
			fmt.Fprintf(builder, " by %s", word.SourceBookAuthor)
		}
		fmt.Fprintf(builder, "\n\n")
	}

	if word.Context != "" {
		fmt.Fprintf(builder, "> %s\n\n", strings.ReplaceAll(word.Context, "\n", "\n> "))
	}

	if len(word.Definitions) > 0 {
		fmt.Fprintf(builder, "### Definitions\n\n")
		for _, def := range word.Definitions {
			if def.PartOfSpeech != "" {
				fmt.Fprintf(builder, "**%s**\n", def.PartOfSpeech)
			}
			fmt.Fprintf(builder, "- %s\n", def.Definition)
			if def.Example != "" {
				fmt.Fprintf(builder, "  - *Example: %s*\n", def.Example)
			}
		}
		fmt.Fprintf(builder, "\n")
	}

	fmt.Fprintf(builder, "---\n\n")
}

// ExportVocabulary exports all vocabulary words to a single markdown file
func (exporter *MarkdownExporter) ExportVocabulary(words []entities.Word) error {
	exportDir, err := exporter.ensureDirs()
	if err != nil {
		return err
	}

	outputPath := fmt.Sprintf("%s/vocabulary.md", exportDir)
	fmt.Printf("Exporting vocabulary (%d words) to %s\n", len(words), outputPath)

	if err := writeNote(outputPath, GenerateVocabularyMarkdown(words)); err != nil {
		return fmt.Errorf("failed to write vocabulary file: %w", err)
	}

	return nil
}

// Export writes all books as markdown files and returns a summary.
func (exporter *MarkdownExporter) Export(books []entities.Book) (ExportResult, error) {
	// Reset result state for each export
	exporter.Result = ExportResult{}

	exportDir, dirsErr := exporter.ensureDirs()
	if dirsErr != nil {
		return ExportResult{}, dirsErr
	}

	for _, book := range books {
		_, err := exporter.exportBook(book, exportDir)
		if err != nil {
			slog.Error("Failed to export book", "title", book.Title, "error", err)
			exporter.Result.addFailure(book.Title)
			continue
		}
		exporter.Result.BooksProcessed++
		exporter.Result.HighlightsProcessed += len(book.Highlights)
	}

	return exporter.Result, nil
}
