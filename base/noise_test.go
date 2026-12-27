package base

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNoiseComment(t *testing.T) {
	for text, noise := range map[string]bool{
		" ----- setup -----":              true,
		" end of loop":                    true,
		" end of a file is not an error.": false,
		" 2024-01-02: fixed the race":     true,
		" Created by Sam":                 true,
		" Service":                        false,
		" fmt: skip":                      false,
		" Load reads the file.":           false,
	} {
		assert.Equal(t, noise, NoiseComment(text, "") != "", text)
	}
	assert.NotEmpty(t, NoiseComment(" if", "\t}"), "a comment on a closing brace")
}
