package workingsetcache

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/VictoriaMetrics/fastcache"
)

func TestCacheWholeModeKeepsAccessedEntries(t *testing.T) {
	// The minimum fastcache capacity.
	const maxBytes = 32 * 1024 * 1024
	const hotCount = 10_000

	// Save an empty cache with maxBytes capacity, so it is loaded in modeWhole.
	cachePath := filepath.Join(t.TempDir(), "cache")
	fc := fastcache.New(maxBytes)
	if err := fc.SaveToFile(cachePath); err != nil {
		t.Fatalf("cannot save cache: %s", err)
	}
	fc.Reset()

	c := loadWithExpire(cachePath, maxBytes, time.Hour)
	defer c.Stop()
	if mode := c.Mode(); mode != modeWhole {
		t.Fatalf("unexpected cache mode; got %d; want %d", mode, modeWhole)
	}

	key := func(prefix string, i int) []byte {
		return fmt.Appendf(nil, "%s_%d", prefix, i)
	}
	value := func(prefix string, i int) []byte {
		return fmt.Appendf(nil, "value_for_%s_%d_%0100d", prefix, i, i)
	}

	for i := range hotCount {
		c.Set(key("hot", i), value("hot", i))
	}
	for i := range hotCount {
		if v := c.Get(nil, key("hot", i)); string(v) != string(value("hot", i)) {
			t.Fatalf("unexpected value for hot entry %d; got %q; want %q", i, v, value("hot", i))
		}
	}

	// Add entries, which are never accessed, with the summary size of 1.5x of the cache capacity.
	// Hot entries must survive, since they were accessed.
	entrySize := 4 + len(key("cold", 0)) + len(value("cold", 0))
	for i := range int(1.5 * maxBytes / float64(entrySize)) {
		c.Set(key("cold", i), value("cold", i))
	}

	for i := range hotCount {
		if v := c.Get(nil, key("hot", i)); string(v) != string(value("hot", i)) {
			t.Fatalf("unexpected value for hot entry %d; got %q; want %q", i, v, value("hot", i))
		}
	}
}
