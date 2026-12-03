package workingsetcache

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/VictoriaMetrics/fastcache"
)

func TestCacheSizes(t *testing.T) {
	f := func(maxBytes, mainBytesExpected, smallBytesExpected int) {
		t.Helper()

		mainBytes, smallBytes := cacheSizes(maxBytes)
		if mainBytes != mainBytesExpected {
			t.Fatalf("unexpected mainBytes for maxBytes=%d; got %d; want %d", maxBytes, mainBytes, mainBytesExpected)
		}
		if smallBytes != smallBytesExpected {
			t.Fatalf("unexpected smallBytes for maxBytes=%d; got %d; want %d", maxBytes, smallBytes, smallBytesExpected)
		}
	}

	const mib = 1024 * 1024

	// Too small for S3-FIFO eviction.
	f(1024, 1024, 0)
	f(32*mib, 32*mib, 0)

	// The minimum size for S3-FIFO eviction.
	f(64*mib, 32*mib, 32*mib)
	f(33*mib, 32*mib, 32*mib)

	f(192*mib, 160*mib, 32*mib)
	f(1024*mib, 928*mib, 96*mib)
}

func TestCacheGetSet(t *testing.T) {
	f := func(maxBytes int) {
		t.Helper()

		c := New(maxBytes)
		defer c.Stop()

		const n = 1000
		for i := range n {
			c.Set(testKey("k", i), testValue("v1", i))
		}
		// The first access moves entries to the main cache.
		for i := range n {
			testMustHave(t, c, testKey("k", i), testValue("v1", i))
		}
		for i := range n {
			testMustHave(t, c, testKey("k", i), testValue("v1", i))
			if !c.Has(testKey("k", i)) {
				t.Fatalf("missing entry %d", i)
			}
		}

		// Update entries in the main cache.
		for i := range n {
			c.Set(testKey("k", i), testValue("v2", i))
		}
		for i := range n {
			testMustHave(t, c, testKey("k", i), testValue("v2", i))
		}

		// Has must move entries to the main cache as Get does.
		for i := range n {
			c.Set(testKey("h", i), testValue("v", i))
		}
		for i := range n {
			if !c.Has(testKey("h", i)) {
				t.Fatalf("missing entry %d", i)
			}
		}
		for i := range n {
			testMustHave(t, c, testKey("h", i), testValue("v", i))
		}

		if c.Has(testKey("missing", 0)) {
			t.Fatalf("unexpected entry")
		}
		if v := c.Get(nil, testKey("missing", 0)); len(v) > 0 {
			t.Fatalf("unexpected value %q", v)
		}

		var cs fastcache.Stats
		c.UpdateStats(&cs)
		if cs.EntriesCount != 2*n {
			t.Fatalf("unexpected number of entries; got %d; want %d", cs.EntriesCount, 2*n)
		}
		if cs.Misses != 2 {
			t.Fatalf("unexpected number of misses; got %d; want 2", cs.Misses)
		}

		c.Reset()
		for i := range n {
			if c.Has(testKey("k", i)) {
				t.Fatalf("unexpected entry %d after Reset", i)
			}
		}
	}

	// CLOCK eviction.
	f(32 * 1024 * 1024)

	// S3-FIFO eviction.
	f(64 * 1024 * 1024)
}

func TestCacheKeepsAccessedEntries(t *testing.T) {
	const maxBytes = 64 * 1024 * 1024
	const hotCount = 10_000

	c := New(maxBytes)
	defer c.Stop()

	for i := range hotCount {
		c.Set(testKey("hot", i), testValue("hot", i))
	}
	for i := range hotCount {
		testMustHave(t, c, testKey("hot", i), testValue("hot", i))
	}

	// Add entries, which are never accessed, with the summary size of 3x of the cache capacity.
	// Hot entries must survive, since the entries, which are never accessed, are evicted from the small cache.
	entrySize := 4 + len(testKey("cold", 0)) + len(testValue("cold", 0))
	for i := range 3 * maxBytes / entrySize {
		c.Set(testKey("cold", i), testValue("cold", i))
	}

	for i := range hotCount {
		testMustHave(t, c, testKey("hot", i), testValue("hot", i))
	}
}

func TestCacheGhost(t *testing.T) {
	const maxBytes = 64 * 1024 * 1024
	const keysCount = 1000

	c := New(maxBytes)
	defer c.Stop()

	coldValue := make([]byte, 4000)
	evictSmall := func(prefix string) {
		// Overwrite the small cache three times with entries, which are never accessed.
		_, smallBytes := cacheSizes(maxBytes)
		entrySize := 4 + len(testKey(prefix, 0)) + len(coldValue)
		for i := range 3 * smallBytes / entrySize {
			c.Set(testKey(prefix, i), coldValue)
		}
	}

	for i := range keysCount {
		c.Set(testKey("k", i), testValue("v", i))
	}
	evictSmall("cold1")
	for i := range keysCount {
		if c.Has(testKey("k", i)) {
			t.Fatalf("entry %d must be evicted from the small cache", i)
		}
	}

	// The keys are remembered by the ghost, so they are set to the main cache and survive the eviction from the small cache.
	for i := range keysCount {
		c.Set(testKey("k", i), testValue("v", i))
	}
	evictSmall("cold2")
	found := 0
	for i := range keysCount {
		if v := c.Get(nil, testKey("k", i)); string(v) == string(testValue("v", i)) {
			found++
		}
	}
	// The ghost may forget some keys, since they are overwritten by other keys.
	if found < keysCount*7/10 {
		t.Fatalf("too few entries survived; got %d; want at least %d", found, keysCount*7/10)
	}
}

func TestCacheSaveLoad(t *testing.T) {
	f := func(maxBytes int) {
		t.Helper()

		const n = 1000
		cachePath := filepath.Join(t.TempDir(), "cache")

		c := Load(cachePath, maxBytes)
		for i := range n {
			c.Set(testKey("k", i), testValue("v", i))
		}
		// Move entries to the main cache, since only the main cache is saved.
		for i := range n {
			testMustHave(t, c, testKey("k", i), testValue("v", i))
		}
		c.MustSave(cachePath)
		c.Stop()

		c = Load(cachePath, maxBytes)
		defer c.Stop()
		for i := range n {
			testMustHave(t, c, testKey("k", i), testValue("v", i))
		}

		// The cache with other main cache size cannot be loaded.
		c.MustSave(cachePath)
		c2 := Load(cachePath, 4*maxBytes)
		defer c2.Stop()
		if c2.Has(testKey("k", 0)) {
			t.Fatalf("unexpected entry in the cache loaded with other size")
		}
	}

	// CLOCK eviction.
	f(32 * 1024 * 1024)

	// S3-FIFO eviction.
	f(64 * 1024 * 1024)
}

func testKey(prefix string, i int) []byte {
	return fmt.Appendf(nil, "%s_%d", prefix, i)
}

func testValue(prefix string, i int) []byte {
	return fmt.Appendf(nil, "value_for_%s_%d_%0100d", prefix, i, i)
}

func testMustHave(t *testing.T, c *Cache, key, valueExpected []byte) {
	t.Helper()

	if v := c.Get(nil, key); string(v) != string(valueExpected) {
		t.Fatalf("unexpected value for %q; got %q; want %q", key, v, valueExpected)
	}
}
