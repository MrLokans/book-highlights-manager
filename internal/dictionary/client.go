// Package dictionary looks up word definitions in the Free Dictionary API.
package dictionary

import (
	"github.com/mrlokans/assistant/internal/entities"
)

// LookupResult contains the result of a dictionary lookup.
type LookupResult struct {
	Word          string
	Definitions   []entities.WordDefinition
	Pronunciation string
	AudioURL      string
}
