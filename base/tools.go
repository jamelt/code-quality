package base

import (
	"os"
	"path/filepath"
)

// ToolsDir is where code-quality's own Node tools live: $CODEQUALITY_TOOLS,
// else $XDG_DATA_HOME/code-quality/tools, else ~/.local/share/code-quality/tools.
func ToolsDir() string {
	if dir, ok := os.LookupEnv("CODEQUALITY_TOOLS"); ok {
		return dir
	}
	if data := os.Getenv("XDG_DATA_HOME"); data != "" {
		return filepath.Join(data, "code-quality", "tools")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".local", "share", "code-quality", "tools")
	}
	return ""
}
