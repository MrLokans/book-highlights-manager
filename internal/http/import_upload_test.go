package http

import (
	"bytes"
	"database/sql"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrlokans/assistant/internal/entities"
	"github.com/mrlokans/assistant/internal/exporters"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	annotationsSQL = `CREATE TABLE ZAEANNOTATION (ZANNOTATIONASSETID TEXT, ZANNOTATIONLOCATION TEXT, ZANNOTATIONSELECTEDTEXT TEXT,
		ZANNOTATIONNOTE TEXT, ZANNOTATIONREPRESENTATIVETEXT TEXT, ZFUTUREPROOFING5 TEXT, ZANNOTATIONSTYLE INTEGER,
		ZANNOTATIONMODIFICATIONDATE REAL, ZPLLOCATIONRANGESTART INTEGER, ZANNOTATIONDELETED INTEGER DEFAULT 0);
		INSERT INTO ZAEANNOTATION (ZANNOTATIONASSETID, ZANNOTATIONSELECTEDTEXT, ZANNOTATIONNOTE, ZANNOTATIONSTYLE, ZANNOTATIONMODIFICATIONDATE, ZPLLOCATIONRANGESTART)
		VALUES ('a', 'Text', 'Note', 1, 86400, 1)`
	booksSQL = `CREATE TABLE ZBKLIBRARYASSET (ZASSETID TEXT, ZTITLE TEXT, ZAUTHOR TEXT); INSERT INTO ZBKLIBRARYASSET VALUES ('a', 'Title', 'Author')`
)

// sqliteFile returns the bytes of a database built by the given statements.
func sqliteFile(t *testing.T, statements string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "db.sqlite")
	db, err := sql.Open("sqlite3", path)
	require.NoError(t, err)
	_, err = db.Exec(statements)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	content, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	return string(content)
}

// multipartBody builds an upload with one file per field and returns it with its content type.
func multipartBody(t *testing.T, files map[string]string) (body, contentType string) {
	t.Helper()
	buf := &bytes.Buffer{}
	form := multipart.NewWriter(buf)
	for field, content := range files {
		part, err := form.CreateFormFile(field, "upload.sqlite")
		require.NoError(t, err)
		_, err = part.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, form.Close())
	return buf.String(), form.FormDataContentType()
}

func TestImports_StoreBooks(t *testing.T) {
	const kindle = "Title (Author)\r\n- Your Highlight on page 8 | Location 64-64 | Added on Tuesday, April 15, 2025 10:16:21 PM\r\n\r\nText\r\n==========\r\n" +
		"Title (Author)\r\n- Your Note on page 8 | Location 64 | Added on Tuesday, April 15, 2025 10:17:00 PM\r\n\r\nNote\r\n==========\r\n"
	const csv = "Highlight,Book Title,Book Author,Note,Highlighted at\nText,Title,Author,Note,2024-01-15 14:30:00+00:00\nOther,Title,Someone Else,,\n,Title,Author,no text,\n"
	const moon = `{"highlights":[{"id":7,"book_title":"Title","filename":"/books/Title - Author.epub","time":1700000000000,"original":"Text","note":"Note"}]}`

	tests := []struct {
		name, path, body string
		files            map[string]string
		source           string
		date             string
		books            int64
		want             string // substring of the response
		action, audit    string
	}{
		{"kindle", "/settings/kindle/import", "", map[string]string{"clippings_file": kindle}, "kindle", "2025-04-15T22:16:21Z", 1,
			"Kindle import successful", "kindle_import", "Imported 1 books with 1 highlights (1 new) from Kindle"},
		{"readwise csv", "/settings/readwise/import-csv", "", map[string]string{"csv_file": csv}, "", "2024-01-15T14:30:00Z", 2,
			"Line 4: skipped", "readwise_csv_import", "Imported 2 books with 2 highlights (2 new) from Readwise CSV"},
		{"moon+ reader", "/import/moonreader", moon, nil, "moonreader", "2023-11-14T22:13:20Z", 1,
			`"highlights_added": 1`, "moonreader_import", "Imported 1 books with 1 highlights (1 new) from Moon+ Reader"},
		{"apple books", "/settings/applebooks/import", "", map[string]string{"annotation_db": sqliteFile(t, annotationsSQL), "book_db": sqliteFile(t, booksSQL)},
			"apple_books", "2001-01-02T00:00:00Z", 1,
			"Apple Books import successful", "applebooks_import", "Imported 1 books with 1 highlights (1 new) from Apple Books"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, db := testConfig(t)
			body, contentType := tt.body, "application/json"
			if tt.files != nil {
				body, contentType = multipartBody(t, tt.files)
			}

			w := serve(NewRouter(cfg), http.MethodPost, tt.path, body, "Content-Type", contentType)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			assert.Contains(t, w.Body.String(), tt.want)

			var count int64
			db.DB.Model(&entities.Book{}).Count(&count)
			assert.Equal(t, tt.books, count)
			book, err := cfg.BookReader.GetBookByTitleAndAuthor("Title", "Author")
			require.NoError(t, err)
			if tt.source != "" {
				assert.Equal(t, tt.source, book.Source.Name)
			}
			require.Len(t, book.Highlights, 1)
			assert.Equal(t, "Text", book.Highlights[0].Text)
			assert.Equal(t, "Note", book.Highlights[0].Note)
			assert.Equal(t, tt.date, book.Highlights[0].HighlightedAt.UTC().Format(time.RFC3339))

			var event entities.AuditEvent
			require.Eventually(t, func() bool {
				return db.DB.Limit(1).Find(&event).RowsAffected == 1
			}, 2*time.Second, 5*time.Millisecond)
			assert.Equal(t, tt.action, event.Action)
			assert.Equal(t, tt.audit, event.Description)
			assert.Equal(t, entities.AuditStatusSuccess, event.Status)
		})
	}
}

func TestImports_RejectBadUploads(t *testing.T) {
	annotations, books := sqliteFile(t, annotationsSQL), sqliteFile(t, booksSQL)
	otherTable := sqliteFile(t, `CREATE TABLE other_table (id INTEGER)`)
	const apple = "/settings/applebooks/import"
	tests := []struct {
		name, path string
		files      map[string]string
		want       string
	}{
		{"kindle: no file", "/settings/kindle/import", nil, "Clippings file not provided"},
		{"csv: no file", "/settings/readwise/import-csv", nil, "No CSV file provided"},
		{"csv: column missing", "/settings/readwise/import-csv", map[string]string{"csv_file": "Highlight,Book Title\nText,Title\n"}, "missing required header: book author"},
		{"moon+ reader: nothing sent", "/import/moonreader", nil, "error"},
		{"apple: no annotations", apple, map[string]string{"book_db": books}, "Annotation database: file not provided"},
		{"apple: no books", apple, map[string]string{"annotation_db": annotations}, "Book database: file not provided"},
		{"apple: annotations not sqlite", apple, map[string]string{"annotation_db": "text", "book_db": books}, "Annotation database: not a valid SQLite database"},
		{"apple: books not sqlite", apple, map[string]string{"annotation_db": annotations, "book_db": "text"}, "Book database: not a valid SQLite database"},
		{"apple: annotation table missing", apple, map[string]string{"annotation_db": otherTable, "book_db": books}, "missing required table: ZAEANNOTATION"},
		{"apple: book table missing", apple, map[string]string{"annotation_db": annotations, "book_db": otherTable}, "missing required table: ZBKLIBRARYASSET"},
		{"apple: annotation column missing", apple, map[string]string{"annotation_db": sqliteFile(t, `CREATE TABLE ZAEANNOTATION (ZANNOTATIONSELECTEDTEXT TEXT)`), "book_db": books},
			"missing required column: ZAEANNOTATION.ZANNOTATIONASSETID"},
		{"apple: book column missing", apple, map[string]string{"annotation_db": annotations, "book_db": sqliteFile(t, `CREATE TABLE ZBKLIBRARYASSET (ZASSETID TEXT, ZAUTHOR TEXT)`)},
			"missing required column: ZBKLIBRARYASSET.ZTITLE"},
	}
	cfg, _ := testConfig(t)
	router := NewRouter(cfg)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, contentType := multipartBody(t, tt.files)
			w := serve(router, http.MethodPost, tt.path, body, "Content-Type", contentType)
			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Contains(t, w.Body.String(), tt.want)
		})
	}

	w := serve(router, http.MethodPost, "/import/moonreader", `{"highlights":[]}`, "Content-Type", "application/json")
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "no highlights provided")
}

type partlyFailingExporter struct{}

func (partlyFailingExporter) Export([]entities.Book) (exporters.ExportResult, error) {
	return exporters.ExportResult{BooksFailed: 1, FailedTitles: []string{"Broken Book"}}, nil
}

func TestImport_ReportsFailedBooks(t *testing.T) {
	cfg, db := testConfig(t)
	cfg.BookExporter = partlyFailingExporter{}
	body, contentType := multipartBody(t, map[string]string{"csv_file": "Highlight,Book Title,Book Author\nText,Broken Book,Author\n"})

	w := serve(NewRouter(cfg), http.MethodPost, "/settings/readwise/import-csv", body, "Content-Type", contentType)

	assert.Contains(t, w.Body.String(), "not fully imported, failed books: Broken Book")
	var event entities.AuditEvent
	require.Eventually(t, func() bool {
		return db.DB.Limit(1).Find(&event).RowsAffected == 1
	}, 2*time.Second, 5*time.Millisecond)
	assert.Equal(t, entities.AuditStatusFailed, event.Status)
	assert.Contains(t, event.ErrorMsg, "Broken Book")
}
