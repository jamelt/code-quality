package llm

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/pkg/errors"
)

// Cache keeps answers on disk by content: the same prompt version, model,
// check and code never cost a second call.
type Cache struct {
	dir string
}

// NewCache uses dir, or the user cache directory when dir is empty.
func NewCache(dir string) (*Cache, error) {
	if dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return nil, errors.Wrap(err, "find cache directory")
		}
		dir = filepath.Join(base, "codequality", "llm")
	}
	return &Cache{dir: dir}, errors.Wrap(os.MkdirAll(dir, 0o755), "create cache directory")
}

// Key hashes everything an answer depends on.
func Key(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Cache

// Get returns the cached items for key.
func (c *Cache) Get(key string) ([]Item, bool) {
	data, err := os.ReadFile(c.path(key))
	if err != nil {
		return nil, false
	}
	var items []Item
	if json.Unmarshal(data, &items) != nil {
		return nil, false
	}
	return items, true
}

// Put stores items for key; a cache that cannot be written only costs speed.
func (c *Cache) Put(key string, items []Item) {
	if data, err := json.Marshal(items); err == nil {
		_ = os.WriteFile(c.path(key), data, 0o644)
	}
}

func (c *Cache) path(key string) string {
	return filepath.Join(c.dir, key+".json")
}
