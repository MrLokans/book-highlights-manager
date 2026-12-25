package tags

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrlokans/assistant/internal/testutil"
)

func tagNames(t *testing.T, repo *Repository) []string {
	t.Helper()
	tags, err := repo.GetAllTags()
	require.NoError(t, err)
	var names []string
	for _, tag := range tags {
		names = append(names, tag.Name)
	}
	return names
}

func TestRepository_CreateTag_DuplicateName(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	_, err := repo.CreateTag("fiction")
	require.NoError(t, err)

	// Unique constraint on (user_id, name) should reject duplicate
	_, err = repo.CreateTag("fiction")
	assert.Error(t, err)
}

func TestRepository_GetOrCreateTag_CaseInsensitive(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	tag1, err := repo.CreateTag("Fiction")
	require.NoError(t, err)

	tag2, err := repo.GetOrCreateTag("fiction")
	require.NoError(t, err)
	assert.Equal(t, tag1.ID, tag2.ID)
}

func TestRepository_SearchTags(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	_, err := repo.CreateTag("science-fiction")
	require.NoError(t, err)
	_, err = repo.CreateTag("history")
	require.NoError(t, err)

	tags, err := repo.SearchTags("fic")
	require.NoError(t, err)
	assert.Len(t, tags, 1)
	assert.Equal(t, "science-fiction", tags[0].Name)
}

func TestRepository_SearchTags_CaseInsensitive(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	_, err := repo.CreateTag("Science-Fiction")
	require.NoError(t, err)

	tags, err := repo.SearchTags("science")
	require.NoError(t, err)
	assert.Len(t, tags, 1)
}

func TestRepository_DeleteTag_NonExistent(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	// Deleting a non-existent tag should not error (GORM soft behavior)
	err := repo.DeleteTag(99999)
	assert.NoError(t, err)
}

func TestRepository_DeleteOrphanTags_PreservesLinkedTags(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	source := testutil.SeedSource(t, db, "test-source")
	book := testutil.SeedBook(t, db, "Test Book", "Author", source.ID)
	highlight := testutil.SeedHighlight(t, db, book.ID, "text")
	testutil.SeedTag(t, db, "orphan")
	onBook := testutil.SeedTag(t, db, "on-book")
	onHighlight := testutil.SeedTag(t, db, "on-highlight")
	require.NoError(t, repo.AddTagToBook(book.ID, onBook.ID))
	require.NoError(t, repo.AddTagToHighlight(highlight.ID, onHighlight.ID))

	deleted, err := repo.DeleteOrphanTags()
	require.NoError(t, err)
	assert.Equal(t, int64(1), deleted)
	assert.Equal(t, []string{"on-book", "on-highlight"}, tagNames(t, repo))
}

func TestRepository_RemoveTagFromBook(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	source := testutil.SeedSource(t, db, "test-source")
	book := testutil.SeedBook(t, db, "Test Book", "Author", source.ID)
	tag := testutil.SeedTag(t, db, "removable")

	err := repo.AddTagToBook(book.ID, tag.ID)
	require.NoError(t, err)

	err = repo.RemoveTagFromBook(book.ID, tag.ID)
	require.NoError(t, err)

	assert.Empty(t, tagNames(t, repo), "deleted with its last use")
}

func TestRepository_RemoveTagFromBook_TagStillLinkedElsewhere(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	source := testutil.SeedSource(t, db, "test-source")
	book1 := testutil.SeedBook(t, db, "Book 1", "Author", source.ID)
	book2 := testutil.SeedBook(t, db, "Book 2", "Author", source.ID)
	tag := testutil.SeedTag(t, db, "shared-tag")

	require.NoError(t, repo.AddTagToBook(book1.ID, tag.ID))
	require.NoError(t, repo.AddTagToBook(book2.ID, tag.ID))

	err := repo.RemoveTagFromBook(book1.ID, tag.ID)
	require.NoError(t, err)

	assert.Equal(t, []string{"shared-tag"}, tagNames(t, repo), "still on book2")
}

func TestRepository_RemoveTagFromHighlight(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	source := testutil.SeedSource(t, db, "test-source")
	book := testutil.SeedBook(t, db, "Test Book", "Author", source.ID)
	first := testutil.SeedHighlight(t, db, book.ID, "first")
	second := testutil.SeedHighlight(t, db, book.ID, "second")
	tag := testutil.SeedTag(t, db, "shared")
	require.NoError(t, repo.AddTagToHighlight(first.ID, tag.ID))
	require.NoError(t, repo.AddTagToHighlight(second.ID, tag.ID))

	require.NoError(t, repo.RemoveTagFromHighlight(first.ID, tag.ID))
	assert.Equal(t, []string{"shared"}, tagNames(t, repo), "still on the second highlight")

	require.NoError(t, repo.RemoveTagFromHighlight(second.ID, tag.ID))
	assert.Empty(t, tagNames(t, repo), "deleted with its last use")
}

func TestRepository_GetBookByID(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	source := testutil.SeedSource(t, db, "test-source")
	book := testutil.SeedBook(t, db, "My Book", "Author", source.ID)
	testutil.SeedHighlight(t, db, book.ID, "highlight 1")

	found, err := repo.GetBookByID(book.ID)
	require.NoError(t, err)
	assert.Equal(t, "My Book", found.Title)
	assert.Len(t, found.Highlights, 1)
}

func TestRepository_GetBookByID_NotFound(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	_, err := repo.GetBookByID(99999)
	assert.Error(t, err)
}

func TestRepository_GetHighlightByID_NotFound(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	_, err := repo.GetHighlightByID(99999)
	assert.Error(t, err)
}

func TestRepository_TagLinks_MissingRecord(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := NewRepository(db)

	source := testutil.SeedSource(t, db, "test-source")
	book := testutil.SeedBook(t, db, "Test Book", "Author", source.ID)
	highlight := testutil.SeedHighlight(t, db, book.ID, "text")
	tag := testutil.SeedTag(t, db, "tag")

	assert.Error(t, repo.AddTagToBook(99999, tag.ID), "add to missing book")
	assert.Error(t, repo.AddTagToBook(book.ID, 99999), "add missing tag to book")
	assert.Error(t, repo.RemoveTagFromBook(99999, tag.ID), "remove from missing book")
	assert.Error(t, repo.AddTagToHighlight(99999, tag.ID), "add to missing highlight")
	assert.Error(t, repo.AddTagToHighlight(highlight.ID, 99999), "add missing tag to highlight")
	assert.Error(t, repo.RemoveTagFromHighlight(99999, tag.ID), "remove from missing highlight")
}
