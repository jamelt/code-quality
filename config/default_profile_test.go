package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// The default profile lists every setting at its built-in value, so it
// doubles as the reference: decoded on its own (not over the defaults) it
// must equal Default().
func TestDefaultProfileIsTheBuiltInDefaults(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "cmd", "code-quality", "profiles", "default.yml"))
	require.NoError(t, err)
	var got Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	require.NoError(t, dec.Decode(&got))
	assert.Equal(t, *Default(), got)
}
