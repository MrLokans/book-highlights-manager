package moonreader

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLocalNote_GetText(t *testing.T) {
	assert.Equal(t, "original", (&LocalNote{Original: "original", NoteText: "note"}).GetText())
	assert.Equal(t, "note", (&LocalNote{NoteText: "note"}).GetText())
}

func TestLocalNote_GetColorHex(t *testing.T) {
	assert.Equal(t, "#FFFFFF00", (&LocalNote{Color: "-256"}).GetColorHex())
	assert.Equal(t, "#FFFFFF00", (&LocalNote{Color: "invalid"}).GetColorHex())
}

func TestLocalNote_GetAuthor(t *testing.T) {
	note := &LocalNote{Filename: "Title - Author.epub", BookTitle: "Title"}
	assert.Equal(t, "Author", note.GetAuthor())
}
