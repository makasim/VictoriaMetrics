package workingsetcache

import (
	"strings"
	"time"

	"github.com/VictoriaMetrics/VictoriaMetrics/lib/bytesutil"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/cgroup"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/fs"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/logger"
	"github.com/VictoriaMetrics/fastcache"
	"github.com/cespare/xxhash/v2"
)

// modeWhole is the cache mode returned by Cache.Mode.
//
// The cache used to have split and switching modes with rotation of caches. They were replaced by S3-FIFO eviction.
// The mode is kept for compatibility with vm_cache_mode metric.
const modeWhole = 2

// Cache is a cache for working set entries with S3-FIFO eviction.
//
// See https://s3fifo.com/
//
// The cache consists of:
//   - the small cache with FIFO eviction. It takes ~10% of maxBytes.
//     New entries are set to the small cache, and they are moved to the main cache on the first access.
//     So entries, which are never accessed after they were set, are evicted from the small cache
//     without evicting frequently accessed entries from the main cache.
//   - the main cache with CLOCK eviction. It takes ~90% of maxBytes.
//     Entries accessed since they were written are kept, while other entries are evicted first.
//   - the ghost, which remembers keys recently set to the small cache. Such keys are set directly
//     to the main cache, if they are set again after the eviction from the small cache without the access.
//
// The small cache and the ghost aren't used if maxBytes is too small. In this case the cache uses CLOCK eviction.
type Cache struct {
	main *fastcache.Cache

	// small and ghost are nil if maxBytes is too small for S3-FIFO eviction.
	small *fastcache.Cache
	ghost *ghost
}

// Load loads the cache from filePath and limits its size to maxBytes.
//
// The main cache is loaded from filePath, the small cache is loaded from the sibling directory,
// while the ghost is created empty.
//
// Stop must be called on the returned cache when it is no longer needed.
func Load(filePath string, maxBytes int) *Cache {
	mainBytes, smallBytes := cacheSizes(maxBytes)
	smallPath := smallCachePath(filePath)

	main := loadFastcache(filePath, mainBytes)
	if main == nil {
		// Do not use the small cache without the corresponding main cache.
		fs.MustRemoveDir(smallPath)
		logger.Infof("creating new cache at %s with max size %d bytes", filePath, maxBytes)
		return New(maxBytes)
	}

	var small *fastcache.Cache
	if smallBytes > 0 {
		small = loadFastcache(smallPath, smallBytes)
	} else {
		fs.MustRemoveDir(smallPath)
	}
	logger.Infof("loaded cache at %s with max size %d bytes", filePath, maxBytes)
	return newCache(main, small, mainBytes, smallBytes)
}

// loadFastcache loads fastcache with maxBytes capacity from filePath.
//
// It returns nil if there is no cache at filePath or the cache cannot be loaded.
func loadFastcache(filePath string, maxBytes int) *fastcache.Cache {
	if !fs.IsPathExist(filePath) {
		return nil
	}
	fc, err := fastcache.LoadFromFileMaxBytes(filePath, maxBytes)
	if err == nil {
		return fc
	}

	if strings.Contains(err.Error(), "unexpected number of bucket chunks") {
		// covers the cache reset due to max memory size change at
		// https://github.com/VictoriaMetrics/fastcache/blob/9bc541587b1df2a9198cb2a0425b9ada4005a505/file.go#L147
		logger.Warnf("%s; the most likely reason: changed the cache size via command-line flags or changed the number of available CPU cores during the last restart", err)
	} else {
		logger.Errorf("invalid cache at %s: %s", filePath, err)
	}

	// Remove the invalid cache.
	fs.MustRemoveDir(filePath)
	return nil
}

// smallCachePath returns the path for saving the small cache of the cache saved at filePath.
func smallCachePath(filePath string) string {
	return filePath + "_small"
}

// New creates new cache with the given maxBytes capacity.
//
// Stop must be called on the returned cache when it is no longer needed.
func New(maxBytes int) *Cache {
	mainBytes, smallBytes := cacheSizes(maxBytes)
	return newCache(fastcache.New(mainBytes), nil, mainBytes, smallBytes)
}

// newCache creates the cache with the given main and small caches.
//
// The small cache is created if it is nil and smallBytes > 0.
func newCache(main, small *fastcache.Cache, mainBytes, smallBytes int) *Cache {
	// The access information isn't saved to file, so CLOCK must be enabled after the load.
	main.EnableClock()
	c := &Cache{
		main: main,
	}
	if smallBytes > 0 {
		if small == nil {
			small = fastcache.New(smallBytes)
		}
		c.small = small
		c.ghost = newGhost(mainBytes)
	}
	return c
}

// fastcache splits its capacity into buckets and rounds up the size of every bucket to chunks.
//
// See https://github.com/VictoriaMetrics/fastcache/blob/master/fastcache.go
const (
	fastcacheBucketsCount = 512
	fastcacheChunkSize    = 64 * 1024
)

// fastcacheBucketChunks returns the number of chunks per bucket in fastcache with maxBytes capacity.
func fastcacheBucketChunks(maxBytes int) int {
	maxBucketBytes := (maxBytes + fastcacheBucketsCount - 1) / fastcacheBucketsCount
	return (maxBucketBytes + fastcacheChunkSize - 1) / fastcacheChunkSize
}

// cacheSizes returns the sizes of the main and the small caches for the cache with maxBytes capacity.
//
// The sizes are multiple of chunks, so the main and the small caches together occupy the same memory
// as a single fastcache with maxBytes capacity.
//
// smallBytes is zero if maxBytes is too small for S3-FIFO eviction.
// In this case only the main cache with maxBytes capacity is used.
func cacheSizes(maxBytes int) (mainBytes, smallBytes int) {
	chunks := fastcacheBucketChunks(maxBytes)
	smallChunks := max((chunks+5)/10, 1)
	mainChunks := chunks - smallChunks
	if mainChunks < 1 {
		return maxBytes, 0
	}
	chunkBytes := fastcacheBucketsCount * fastcacheChunkSize
	return mainChunks * chunkBytes, smallChunks * chunkBytes
}

// MustSave saves the cache to filePath.
//
// The main cache is saved to filePath, while the small cache is saved to the sibling directory.
// The ghost isn't saved.
func (c *Cache) MustSave(filePath string) {
	startTime := time.Now()

	concurrency := cgroup.AvailableCPUs()

	logger.Infof("saving cache to %s by using %d concurrent workers", filePath, concurrency)
	mustSaveFastcache(c.main, filePath, concurrency)
	if c.small != nil {
		mustSaveFastcache(c.small, smallCachePath(filePath), concurrency)
	}

	var cs fastcache.Stats
	c.UpdateStats(&cs)
	logger.Infof("cache has been successfully saved to %s in %.3f seconds; entriesCount: %d, sizeBytes: %d", filePath, time.Since(startTime).Seconds(), cs.EntriesCount, cs.BytesSize)
}

func mustSaveFastcache(fc *fastcache.Cache, filePath string, concurrency int) {
	if err := fc.SaveToFileConcurrent(filePath, concurrency); err != nil {
		logger.Panicf("FATAL: cannot save cache to %s: %s", filePath, err)
	}
}

// Stop stops the cache.
//
// The cache cannot be used after the Stop call.
func (c *Cache) Stop() {
	c.Reset()
}

// Reset resets the cache.
func (c *Cache) Reset() {
	c.main.Reset()
	if c.small != nil {
		c.small.Reset()
		c.ghost.reset()
	}
}

// Mode returns the cache mode. It is always 2, which used to mean the cache without rotation.
func (c *Cache) Mode() uint64 {
	return modeWhole
}

// UpdateStats updates fcs with cache stats.
func (c *Cache) UpdateStats(fcs *fastcache.Stats) {
	var csMain, csSmall fastcache.Stats
	c.main.UpdateStats(&csMain)
	if c.small != nil {
		c.small.UpdateStats(&csSmall)
	}

	// Every lookup starts at the main cache, while the small cache is looked up only after the miss in the main cache.
	// So the main cache misses found in the small cache aren't misses.
	misses := csMain.Misses
	if smallHits := csSmall.GetCalls - csSmall.Misses; csSmall.GetCalls >= csSmall.Misses && misses >= smallHits {
		misses -= smallHits
	}
	fcs.GetCalls += csMain.GetCalls
	fcs.Misses += misses
	fcs.SetCalls += csMain.SetCalls + csSmall.SetCalls

	fcs.Collisions += csMain.Collisions + csSmall.Collisions
	fcs.Corruptions += csMain.Corruptions + csSmall.Corruptions

	// Track the total number of entries across all the caches, since they all occupy memory.
	fcs.EntriesCount += csMain.EntriesCount + csSmall.EntriesCount
	fcs.BytesSize += csMain.BytesSize + csSmall.BytesSize
	fcs.MaxBytesSize += csMain.MaxBytesSize + csSmall.MaxBytesSize
	if c.ghost != nil {
		fcs.BytesSize += c.ghost.sizeBytes()
		fcs.MaxBytesSize += c.ghost.sizeBytes()
	}
}

// Get appends the found value for the given key to dst and returns the result.
func (c *Cache) Get(dst, key []byte) []byte {
	result := c.main.Get(dst, key)
	if len(result) > len(dst) {
		// Fast path - the entry is found in the main cache.
		return result
	}
	if c.small == nil {
		// Nothing found.
		return result
	}

	result = c.small.Get(dst, key)
	if len(result) <= len(dst) {
		// Nothing found.
		return result
	}
	// The entry is accessed for the first time since it was set. Move it to the main cache.
	c.main.Set(key, result[len(dst):])
	c.small.Del(key)
	return result
}

// Has verifies whether the cache contains the given key.
func (c *Cache) Has(key []byte) bool {
	if c.main.Has(key) {
		return true
	}
	if c.small == nil {
		return false
	}

	tmpBuf := tmpBufPool.Get()
	defer tmpBufPool.Put(tmpBuf)

	var ok bool
	tmpBuf.B, ok = c.small.HasGet(tmpBuf.B[:0], key)
	if !ok {
		return false
	}
	// The entry is accessed for the first time since it was set. Move it to the main cache.
	c.main.Set(key, tmpBuf.B)
	c.small.Del(key)
	return true
}

var tmpBufPool bytesutil.ByteBufferPool

// Set sets the given value for the given key.
func (c *Cache) Set(key, value []byte) {
	if c.small == nil {
		c.main.Set(key, value)
		return
	}

	h := xxhash.Sum64(key)
	if c.ghost.has(h) {
		// The key was set to the small cache recently, but it was evicted from there before the access.
		c.main.Set(key, value)
		c.small.Del(key)
		return
	}
	// Delete the outdated value from the main cache, since Get looks into the main cache first.
	c.main.Del(key)
	c.small.Set(key, value)
	c.ghost.add(h)
}

// GetBig appends the found value for the given key to dst and returns the result.
//
// Big entries are stored only in the main cache.
func (c *Cache) GetBig(dst, key []byte) []byte {
	return c.main.GetBig(dst, key)
}

// SetBig sets the given value for the given key.
//
// Big entries are stored only in the main cache.
func (c *Cache) SetBig(key, value []byte) {
	c.main.SetBig(key, value)
}
