// Package database provides the data access layer for the application.
//
// # Architecture
//
// The database layer is organized into domain-specific sub-packages:
//
//	database/
//	├── database.go      # Connection setup, migrations, source seeding
//	├── books/           # Book and highlight CRUD operations
//	├── tags/            # Tag management and associations
//	├── vocabulary/      # Vocabulary word management
//	├── favourites/      # Favourite highlight tracking
//	├── sync/            # Sync progress tracking
//	├── settings/        # Application settings
//	├── sources/         # Import sources
//	└── audit/           # Audit log
//
// # Using Sub-packages
//
// Each sub-package provides a Repository type with domain-specific operations:
//
//	// Initialize database connection
//	db, err := database.NewDatabase("./app.db")
//
//	// Create domain-specific repositories
//	booksRepo := books.NewRepository(db.DB, sources.NewRepository(db.DB))
//	tagsRepo := tags.NewRepository(db.DB)
//	vocabRepo := vocabulary.NewRepository(db.DB)
//
//	// Use repositories
//	book, err := booksRepo.GetBookByID(123)
//	tags, err := tagsRepo.GetAllTags()
//
// # Interface Implementations
//
// Each sub-package implements specific interfaces:
//
//   - books.Repository: implements exporters.BookReader
//   - tags.Repository: implements http.TagStore
//   - vocabulary.Repository: implements http.VocabularyStore
//   - favourites.Repository: implements http.FavouritesStore
//   - sync.Repository: implements metadata.ProgressReporter
package database
