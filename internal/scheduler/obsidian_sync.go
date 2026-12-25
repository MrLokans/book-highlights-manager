package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/mrlokans/assistant/internal/audit"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/exporters"
	"github.com/mrlokans/assistant/internal/settingsstore"
)

// ObsidianSyncDataSource provides data needed for Obsidian exports.
type ObsidianSyncDataSource interface {
	GetAllBooks() ([]entities.Book, error)
}

// VocabularyReader provides vocabulary data for Obsidian exports.
type VocabularyReader interface {
	GetAllWords(limit, offset int) ([]entities.Word, int64, error)
}

// ObsidianSyncScheduler manages periodic exports to Obsidian vault
type ObsidianSyncScheduler struct {
	books         ObsidianSyncDataSource
	vocabulary    VocabularyReader
	settingsStore *settingsstore.SettingsStore
	auditService  *audit.Service

	cronJob
}

// NewObsidianSyncScheduler creates a new scheduler instance
func NewObsidianSyncScheduler(books ObsidianSyncDataSource, vocabulary VocabularyReader, settingsStore *settingsstore.SettingsStore, auditService *audit.Service) *ObsidianSyncScheduler {
	return &ObsidianSyncScheduler{
		books:         books,
		vocabulary:    vocabulary,
		settingsStore: settingsStore,
		auditService:  auditService,
		cronJob:       newCronJob("Obsidian sync"),
	}
}

// Start begins the scheduler if sync is enabled
func (s *ObsidianSyncScheduler) Start() error {
	config := s.settingsStore.GetObsidianSyncConfig()

	if !config.Enabled {
		slog.Info("Obsidian sync scheduler: disabled")
		return nil
	}

	if config.ExportDir == "" {
		slog.Info("Obsidian sync scheduler: export directory not configured, skipping")
		return nil
	}

	return s.start(config.Schedule, func(context.Context) { s.runSync() })
}

// Reschedule applies changed settings
func (s *ObsidianSyncScheduler) Reschedule() error {
	s.Stop()
	return s.Start()
}

// RunNow triggers an immediate sync
func (s *ObsidianSyncScheduler) RunNow() {
	go s.runSync()
}

// runSync performs the actual sync operation
func (s *ObsidianSyncScheduler) runSync() {
	config := s.settingsStore.GetObsidianSyncConfig()

	if !config.Enabled {
		slog.Info("Obsidian sync: skipped (disabled)")
		return
	}

	if config.ExportDir == "" {
		slog.Warn("Obsidian sync: skipped (export directory not configured)")
		_ = s.settingsStore.SetObsidianSyncStatus("failed", "Export directory not configured")
		s.logAudit("Export directory not configured", fmt.Errorf("export directory not configured"))
		return
	}

	slog.Info("Obsidian sync: starting export", "dir", config.ExportDir)
	startTime := time.Now()

	books, err := s.books.GetAllBooks()
	if err != nil {
		errMsg := fmt.Sprintf("Failed to get books from database: %v", err)
		slog.Error("Obsidian sync failed", "error", errMsg)
		_ = s.settingsStore.SetObsidianSyncStatus("failed", errMsg)
		s.logAudit(errMsg, err)
		return
	}

	if len(books) == 0 {
		slog.Info("Obsidian sync: no books to export")
		_ = s.settingsStore.SetObsidianSyncStatus("success", "No books to export")
		s.logAudit("No books to export", nil)
		return
	}

	exporter := exporters.NewMarkdownExporter(config.ExportDir)
	result, err := exporter.Export(books)
	if err != nil {
		errMsg := fmt.Sprintf("Export failed: %v", err)
		slog.Error("Obsidian sync failed", "error", errMsg)
		_ = s.settingsStore.SetObsidianSyncStatus("failed", errMsg)
		s.logAudit(errMsg, err)
		return
	}

	// Export vocabulary words
	var wordCount int
	if s.vocabulary != nil {
		words, _, vocabErr := s.vocabulary.GetAllWords(0, 0)
		if vocabErr != nil {
			slog.Warn("Obsidian sync: failed to get vocabulary words", "error", vocabErr)
		} else if len(words) > 0 {
			if exportErr := exporter.ExportVocabulary(words); exportErr != nil {
				slog.Warn("Obsidian sync: failed to export vocabulary", "error", exportErr)
			} else {
				wordCount = len(words)
			}
		}
	}

	if failures := result.Failures(); failures != nil {
		errMsg := fmt.Sprintf("Exported %d of %d books; failed: %s", result.BooksProcessed, len(books), exporters.SummarizeTitles(result.FailedTitles))
		slog.Error("Obsidian sync incomplete", "error", errMsg)
		_ = s.settingsStore.SetObsidianSyncStatus("failed", errMsg)
		s.logAudit(errMsg, failures)
		return
	}

	duration := time.Since(startTime)
	successMsg := fmt.Sprintf("Exported %d books, %d highlights, %d vocabulary words in %v",
		result.BooksProcessed, result.HighlightsProcessed, wordCount, duration.Round(time.Millisecond))
	slog.Info("Obsidian sync completed", "summary", successMsg)
	_ = s.settingsStore.SetObsidianSyncStatus("success", successMsg)
	s.logAudit(successMsg, nil)
}

func (s *ObsidianSyncScheduler) logAudit(description string, err error) {
	if s.auditService == nil {
		return
	}
	s.auditService.LogSync(0, "obsidian_sync", description, err)
}
