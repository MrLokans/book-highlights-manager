package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/mrlokans/assistant/internal/audit"
	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/readwise"
	"github.com/mrlokans/assistant/internal/settingsstore"
)

const readwiseSyncTimeout = 10 * time.Minute

// BookSaver persists books to the database.
type BookSaver interface {
	SaveBook(book *entities.Book) error
}

// SourceLookup resolves import sources by name.
type SourceLookup interface {
	GetByName(name string) (*entities.Source, error)
}

// ReadwiseSyncScheduler manages periodic imports from Readwise API
type ReadwiseSyncScheduler struct {
	bookSaver     BookSaver
	sourceLookup  SourceLookup
	settingsStore *settingsstore.SettingsStore
	client        *readwise.Client
	auditService  *audit.Service

	cronJob
	isSyncing bool // guarded by cronJob.mu
}

// NewReadwiseSyncScheduler creates a new scheduler instance
func NewReadwiseSyncScheduler(bookSaver BookSaver, sourceLookup SourceLookup, settingsStore *settingsstore.SettingsStore, client *readwise.Client, auditService *audit.Service) *ReadwiseSyncScheduler {
	return &ReadwiseSyncScheduler{
		bookSaver:     bookSaver,
		sourceLookup:  sourceLookup,
		settingsStore: settingsStore,
		client:        client,
		auditService:  auditService,
		cronJob:       newCronJob("Readwise sync"),
	}
}

// Start begins the scheduler if sync is enabled
func (s *ReadwiseSyncScheduler) Start() error {
	config := s.settingsStore.GetReadwiseSyncConfig()

	if !config.Enabled {
		slog.Info("Readwise sync scheduler: disabled")
		return nil
	}

	if config.Token == "" {
		slog.Info("Readwise sync scheduler: token not configured, skipping")
		return nil
	}

	return s.start(config.Schedule, s.runSync)
}

// Reschedule applies changed settings
func (s *ReadwiseSyncScheduler) Reschedule() error {
	s.Stop()
	return s.Start()
}

// RunNow triggers an immediate sync
func (s *ReadwiseSyncScheduler) RunNow() {
	s.mu.RLock()
	ctx := s.ctx
	s.mu.RUnlock()

	if ctx == nil {
		ctx = context.Background()
	}
	go s.runSync(ctx)
}

// IsSyncing returns whether a sync is currently in progress
func (s *ReadwiseSyncScheduler) IsSyncing() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.isSyncing
}

// runSync performs the actual sync operation
func (s *ReadwiseSyncScheduler) runSync(parent context.Context) {
	s.mu.Lock()
	if s.isSyncing {
		s.mu.Unlock()
		slog.Info("Readwise sync: skipped (already syncing)")
		return
	}
	s.isSyncing = true
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.isSyncing = false
		s.mu.Unlock()
	}()

	config := s.settingsStore.GetReadwiseSyncConfig()

	if !config.Enabled {
		slog.Info("Readwise sync: skipped (disabled)")
		return
	}

	if config.Token == "" {
		slog.Warn("Readwise sync: skipped (token not configured)")
		_ = s.settingsStore.SetReadwiseSyncStatus("failed", "Token not configured", 0)
		s.logAudit("Token not configured", fmt.Errorf("token not configured"))
		return
	}

	slog.Info("Readwise sync: starting import from Readwise API")
	startTime := time.Now()

	since := s.settingsStore.GetReadwiseSyncSince()
	if since != nil {
		slog.Info("Readwise sync: incremental sync", "since", since.Format(time.RFC3339))
	} else {
		slog.Info("Readwise sync: full sync (no previous successful sync)")
	}

	ctx, cancel := context.WithTimeout(parent, readwiseSyncTimeout)
	defer cancel()

	books, err := s.client.ExportAll(ctx, config.Token, since)
	if err != nil {
		errMsg := fmt.Sprintf("Failed to fetch from Readwise API: %v", err)
		slog.Error("Readwise sync failed", "error", errMsg)
		_ = s.settingsStore.SetReadwiseSyncStatus("failed", errMsg, 0)
		s.logAudit(errMsg, err)
		return
	}

	if len(books) == 0 {
		slog.Info("Readwise sync: no new books/highlights to import")
		s.advanceSince(startTime)
		_ = s.settingsStore.SetReadwiseSyncStatus("success", "No new data to import", 0)
		s.logAudit("No new data to import", nil)
		return
	}

	source, err := s.sourceLookup.GetByName("readwise")
	if err != nil {
		errMsg := fmt.Sprintf("Failed to get readwise source: %v", err)
		slog.Error("Readwise sync failed", "error", errMsg)
		_ = s.settingsStore.SetReadwiseSyncStatus("failed", errMsg, 0)
		s.logAudit(errMsg, err)
		return
	}

	var totalHighlights int
	var booksProcessed int
	var failed []string
	for _, bookData := range books {
		book := convertReadwiseBook(bookData, source.ID)

		if err := s.bookSaver.SaveBook(&book); err != nil {
			slog.Warn("Readwise sync: failed to save book", "title", book.Title, "error", err)
			failed = append(failed, book.Title)
			continue
		}
		totalHighlights += len(book.Highlights)
		booksProcessed++
	}

	if len(failed) > 0 {
		errMsg := fmt.Sprintf("Imported %d of %d books; failed: %s", booksProcessed, len(books), summarizeTitles(failed))
		slog.Error("Readwise sync incomplete", "error", errMsg)
		_ = s.settingsStore.SetReadwiseSyncStatus("failed", errMsg, totalHighlights)
		s.logAudit(errMsg, fmt.Errorf("%d books failed to save", len(failed)))
		return
	}

	s.advanceSince(startTime)
	duration := time.Since(startTime)
	successMsg := fmt.Sprintf("Imported %d books with %d highlights in %v",
		booksProcessed, totalHighlights, duration.Round(time.Millisecond))
	slog.Info("Readwise sync completed", "summary", successMsg)
	_ = s.settingsStore.SetReadwiseSyncStatus("success", successMsg, totalHighlights)
	s.logAudit(successMsg, nil)
}

// advanceSince makes the next sync fetch only changes made after this one started.
func (s *ReadwiseSyncScheduler) advanceSince(startedAt time.Time) {
	if err := s.settingsStore.SetReadwiseSyncSince(startedAt); err != nil {
		slog.Warn("Readwise sync: couldn't store the sync start, the next sync refetches", "error", err)
	}
}

// summarizeTitles lists up to three titles, so status messages stay short.
func summarizeTitles(titles []string) string {
	const limit = 3
	if len(titles) <= limit {
		return strings.Join(titles, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(titles[:limit], ", "), len(titles)-limit)
}

func (s *ReadwiseSyncScheduler) logAudit(description string, err error) {
	if s.auditService == nil {
		return
	}
	s.auditService.LogSync(0, "readwise_sync", description, err)
}

// convertReadwiseBook converts Readwise API book data to our Book entity
func convertReadwiseBook(data readwise.BookData, sourceID uint) entities.Book {
	book := entities.Book{
		Title:      data.Title,
		Author:     data.Author,
		CoverURL:   data.CoverImageURL,
		ASIN:       data.ASIN,
		ExternalID: strconv.Itoa(data.UserBookID),
		SourceID:   sourceID,
	}

	for _, h := range data.Highlights {
		highlight := convertReadwiseHighlight(h, sourceID)
		book.Highlights = append(book.Highlights, highlight)
	}

	return book
}

// convertReadwiseHighlight converts Readwise API highlight data to our Highlight entity
func convertReadwiseHighlight(data readwise.HighlightData, sourceID uint) entities.Highlight {
	locationType := mapLocationTypeFromReadwise(data.LocationType)

	highlight := entities.Highlight{
		Text:          data.Text,
		Note:          data.Note,
		LocationType:  locationType,
		LocationValue: data.Location,
		LocationEnd:   data.EndLocation,
		Color:         data.Color,
		HighlightedAt: data.HighlightedAt,
		IsFavorite:    data.IsFavorite,
		IsDiscarded:   data.IsDiscarded,
		ExternalID:    strconv.Itoa(data.ID),
		SourceID:      sourceID,
	}

	return highlight
}

// mapLocationTypeFromReadwise maps Readwise location types to our enum
func mapLocationTypeFromReadwise(locationType string) entities.LocationType {
	switch locationType {
	case "page":
		return entities.LocationTypePage
	case "location":
		return entities.LocationTypeLocation
	case "time_offset":
		return entities.LocationTypeTime
	case "order":
		return entities.LocationTypePosition
	default:
		return entities.LocationTypeNone
	}
}
