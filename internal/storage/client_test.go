package storage

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFilterFiles_ByExtension(t *testing.T) {
	files := []FileInfo{
		{Name: "doc.txt"},
		{Name: "img.png"},
		{Name: "notes.txt"},
		{Name: "photo.jpg"},
	}

	txtFiles := FilterFiles(files, func(f FileInfo) bool {
		return strings.HasSuffix(f.Name, ".txt")
	})

	assert.Len(t, txtFiles, 2)
	assert.Equal(t, "doc.txt", txtFiles[0].Name)
	assert.Equal(t, "notes.txt", txtFiles[1].Name)
}
