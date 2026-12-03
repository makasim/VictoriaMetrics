// Package fastcache implements fast in-memory cache.
//
// The package has been extracted from https://victoriametrics.com/
package fastcache

import (
	"fmt"
	"sync"
	"sync/atomic"

	xxhash "github.com/cespare/xxhash/v2"
)

const bucketsCount = 512

const chunkSize = 64 * 1024

const bucketSizeBits = 40

const genSizeBits = 64 - bucketSizeBits

const maxGen = 1<<genSizeBits - 1

const maxBucketSize uint64 = 1 << bucketSizeBits

// Stats represents cache stats.
//
// Use Cache.UpdateStats for obtaining fresh stats from the cache.
type Stats struct {
	// GetCalls is the number of Get calls.
	GetCalls uint64

	// SetCalls is the number of Set calls.
	SetCalls uint64

	// Misses is the number of cache misses.
	Misses uint64

	// Collisions is the number of cache collisions.
	//
	// Usually the number of collisions must be close to zero.
	// High number of collisions suggest something wrong with cache.
	Collisions uint64

	// Corruptions is the number of detected corruptions of the cache.
	//
	// Corruptions may occur when corrupted cache is loaded from file.
	Corruptions uint64

	// EntriesCount is the current number of entries in the cache.
	EntriesCount uint64

	// BytesSize is the current size of the cache in bytes.
	BytesSize uint64

	// MaxBytesSize is the maximum allowed size of the cache in bytes (aka capacity).
	MaxBytesSize uint64

	// BigStats contains stats for GetBig/SetBig methods.
	BigStats
}

// Reset resets s, so it may be re-used again in Cache.UpdateStats.
func (s *Stats) Reset() {
	*s = Stats{}
}

// BigStats contains stats for GetBig/SetBig methods.
type BigStats struct {
	// GetBigCalls is the number of GetBig calls.
	GetBigCalls uint64

	// SetBigCalls is the number of SetBig calls.
	SetBigCalls uint64

	// TooBigKeyErrors is the number of calls to SetBig with too big key.
	TooBigKeyErrors uint64

	// InvalidMetavalueErrors is the number of calls to GetBig resulting
	// to invalid metavalue.
	InvalidMetavalueErrors uint64

	// InvalidValueLenErrors is the number of calls to GetBig resulting
	// to a chunk with invalid length.
	InvalidValueLenErrors uint64

	// InvalidValueHashErrors is the number of calls to GetBig resulting
	// to a chunk with invalid hash value.
	InvalidValueHashErrors uint64
}

func (bs *BigStats) reset() {
	atomic.StoreUint64(&bs.GetBigCalls, 0)
	atomic.StoreUint64(&bs.SetBigCalls, 0)
	atomic.StoreUint64(&bs.TooBigKeyErrors, 0)
	atomic.StoreUint64(&bs.InvalidMetavalueErrors, 0)
	atomic.StoreUint64(&bs.InvalidValueLenErrors, 0)
	atomic.StoreUint64(&bs.InvalidValueHashErrors, 0)
}

// Cache is a fast thread-safe inmemory cache optimized for big number
// of entries.
//
// It has much lower impact on GC comparing to a simple `map[string][]byte`.
//
// Use New or LoadFromFile* for creating new cache instance.
// Concurrent goroutines may call any Cache methods on the same cache instance.
//
// Call Reset when the cache is no longer needed. This reclaims the allocated
// memory.
type Cache struct {
	buckets [bucketsCount]bucket

	bigStats BigStats
}

// New returns new cache with the given maxBytes capacity in bytes.
//
// maxBytes must be smaller than the available RAM size for the app,
// since the cache holds data in memory.
//
// If maxBytes is less than 32MB, then the minimum cache capacity is 32MB.
func New(maxBytes int) *Cache {
	if maxBytes <= 0 {
		panic(fmt.Errorf("maxBytes must be greater than 0; got %d", maxBytes))
	}
	var c Cache
	maxBucketBytes := uint64((maxBytes + bucketsCount - 1) / bucketsCount)
	for i := range c.buckets[:] {
		c.buckets[i].Init(maxBucketBytes)
	}
	return &c
}

// Set stores (k, v) in the cache.
//
// Get must be used for reading the stored entry.
//
// The stored entry may be evicted at any time either due to cache
// overflow or due to unlikely hash collision.
// Pass higher maxBytes value to New if the added items disappear
// frequently.
//
// (k, v) entries with summary size exceeding 64KB aren't stored in the cache.
// SetBig can be used for storing entries exceeding 64KB.
//
// k and v contents may be modified after returning from Set.
func (c *Cache) Set(k, v []byte) {
	h := xxhash.Sum64(k)
	idx := h % bucketsCount
	c.buckets[idx].Set(k, v, h)
}

// Get appends value by the key k to dst and returns the result.
//
// Get allocates new byte slice for the returned value if dst is nil.
//
// Get returns only values stored in c via Set.
//
// k contents may be modified after returning from Get.
func (c *Cache) Get(dst, k []byte) []byte {
	h := xxhash.Sum64(k)
	idx := h % bucketsCount
	dst, _ = c.buckets[idx].Get(dst, k, h, true)
	return dst
}

// HasGet works identically to Get, but also returns whether the given key
// exists in the cache. This method makes it possible to differentiate between a
// stored nil/empty value versus and non-existing value.
func (c *Cache) HasGet(dst, k []byte) ([]byte, bool) {
	h := xxhash.Sum64(k)
	idx := h % bucketsCount
	return c.buckets[idx].Get(dst, k, h, true)
}

// Has returns true if entry for the given key k exists in the cache.
func (c *Cache) Has(k []byte) bool {
	h := xxhash.Sum64(k)
	idx := h % bucketsCount
	_, ok := c.buckets[idx].Get(nil, k, h, false)
	return ok
}

// Del deletes value for the given k from the cache.
//
// k contents may be modified after returning from Del.
func (c *Cache) Del(k []byte) {
	h := xxhash.Sum64(k)
	idx := h % bucketsCount
	c.buckets[idx].Del(h)
}

// EnableClock enables CLOCK eviction for c.
//
// By default the cache evicts the oldest entries (FIFO) when it is full.
// With CLOCK eviction, entries accessed via Get, HasGet or Has since they were written
// are moved to the head of the cache instead of being evicted, while entries,
// which weren't accessed, are evicted first. This keeps frequently accessed entries
// in the cache when it is filled with entries, which aren't accessed again.
//
// CLOCK eviction needs additional memory - 2KB per every 64KB of cache data.
//
// The access information isn't saved to file, so it must be enabled after LoadFromFile* calls.
func (c *Cache) EnableClock() {
	for i := range c.buckets[:] {
		c.buckets[i].EnableClock()
	}
}

// Reset removes all the items from the cache.
func (c *Cache) Reset() {
	for i := range c.buckets[:] {
		c.buckets[i].Reset()
	}
	c.bigStats.reset()
}

// UpdateStats adds cache stats to s.
//
// Call s.Reset before calling UpdateStats if s is re-used.
func (c *Cache) UpdateStats(s *Stats) {
	for i := range c.buckets[:] {
		c.buckets[i].UpdateStats(s)
	}
	s.GetBigCalls += atomic.LoadUint64(&c.bigStats.GetBigCalls)
	s.SetBigCalls += atomic.LoadUint64(&c.bigStats.SetBigCalls)
	s.TooBigKeyErrors += atomic.LoadUint64(&c.bigStats.TooBigKeyErrors)
	s.InvalidMetavalueErrors += atomic.LoadUint64(&c.bigStats.InvalidMetavalueErrors)
	s.InvalidValueLenErrors += atomic.LoadUint64(&c.bigStats.InvalidValueLenErrors)
	s.InvalidValueHashErrors += atomic.LoadUint64(&c.bigStats.InvalidValueHashErrors)
}

type bucket struct {
	mu sync.RWMutex

	getCalls uint64
	setCalls uint64
	misses   uint64

	// chunks is a ring buffer with encoded (k, v) pairs.
	// It consists of 64KB chunks.
	chunks [][]byte

	// m maps hash(k) to idx of (k, v) pair in chunks.
	m map[uint64]uint64

	// gen is the generation of chunks.
	gen uint64

	// idx points to chunks for writing the next (k, v) pair.
	idx uint64

	collisions  uint64
	corruptions uint64

	// clock enables CLOCK eviction. See Cache.EnableClock.
	clock bool

	// refs contains access bits for entries in chunks when clock is enabled.
	//
	// refs[chunkIdx] has a bit per every 4 bytes of chunks[chunkIdx].
	// Every entry occupies at least 4 bytes, so entries never share bits.
	// Bits are set via atomic operations under b.mu.RLock, and are cleared under b.mu.Lock.
	refs [][]uint64
}

// refsWordsPerChunk is the number of uint64 words needed for storing a bit per every 4 bytes of a chunk.
const refsWordsPerChunk = chunkSize / 4 / 64

func (b *bucket) EnableClock() {
	b.mu.Lock()
	b.clock = true
	b.refs = make([][]uint64, len(b.chunks))
	for i, chunk := range b.chunks {
		if chunk != nil {
			b.refs[i] = make([]uint64, refsWordsPerChunk)
		}
	}
	b.mu.Unlock()
}

func (b *bucket) Init(maxBytes uint64) {
	if maxBytes == 0 {
		panic(fmt.Errorf("maxBytes cannot be zero"))
	}
	if maxBytes >= maxBucketSize {
		panic(fmt.Errorf("too big maxBytes=%d; should be smaller than %d", maxBytes, maxBucketSize))
	}
	maxChunks := (maxBytes + chunkSize - 1) / chunkSize
	b.chunks = make([][]byte, maxChunks)
	b.m = make(map[uint64]uint64)
	b.Reset()
}

func (b *bucket) Reset() {
	b.mu.Lock()
	chunks := b.chunks
	for i := range chunks {
		putChunk(chunks[i])
		chunks[i] = nil
	}
	b.m = make(map[uint64]uint64)
	if b.clock {
		b.refs = make([][]uint64, len(chunks))
	}
	b.idx = 0
	b.gen = 1
	atomic.StoreUint64(&b.getCalls, 0)
	atomic.StoreUint64(&b.setCalls, 0)
	atomic.StoreUint64(&b.misses, 0)
	atomic.StoreUint64(&b.collisions, 0)
	atomic.StoreUint64(&b.corruptions, 0)
	b.mu.Unlock()
}

func (b *bucket) cleanLocked() {
	bGen := b.gen & ((1 << genSizeBits) - 1)
	bIdx := b.idx
	bm := b.m
	newItems := 0
	for _, v := range bm {
		gen := v >> bucketSizeBits
		idx := v & ((1 << bucketSizeBits) - 1)
		if (gen+1 == bGen || gen == maxGen && bGen == 1) && idx >= bIdx || gen == bGen && idx < bIdx {
			newItems++
		}
	}
	if newItems < len(bm) {
		// Re-create b.m with valid items, which weren't expired yet instead of deleting expired items from b.m.
		// This should reduce memory fragmentation and the number Go objects behind b.m.
		// See https://github.com/VictoriaMetrics/VictoriaMetrics/issues/5379
		bmNew := make(map[uint64]uint64, newItems)
		for k, v := range bm {
			gen := v >> bucketSizeBits
			idx := v & ((1 << bucketSizeBits) - 1)
			if (gen+1 == bGen || gen == maxGen && bGen == 1) && idx >= bIdx || gen == bGen && idx < bIdx {
				bmNew[k] = v
			}
		}
		b.m = bmNew
	}
}

func (b *bucket) UpdateStats(s *Stats) {
	s.GetCalls += atomic.LoadUint64(&b.getCalls)
	s.SetCalls += atomic.LoadUint64(&b.setCalls)
	s.Misses += atomic.LoadUint64(&b.misses)
	s.Collisions += atomic.LoadUint64(&b.collisions)
	s.Corruptions += atomic.LoadUint64(&b.corruptions)

	b.mu.RLock()
	s.EntriesCount += uint64(len(b.m))
	bytesSize := uint64(0)
	for _, chunk := range b.chunks {
		bytesSize += uint64(cap(chunk))
	}
	s.BytesSize += bytesSize
	s.MaxBytesSize += uint64(len(b.chunks)) * chunkSize
	b.mu.RUnlock()
}

func (b *bucket) Set(k, v []byte, h uint64) {
	atomic.AddUint64(&b.setCalls, 1)
	if len(k) >= (1<<16) || len(v) >= (1<<16) {
		// Too big key or value - its length cannot be encoded
		// with 2 bytes (see below). Skip the entry.
		return
	}
	var kvLenBuf [4]byte
	kvLenBuf[0] = byte(uint16(len(k)) >> 8)
	kvLenBuf[1] = byte(len(k))
	kvLenBuf[2] = byte(uint16(len(v)) >> 8)
	kvLenBuf[3] = byte(len(v))
	kvLen := uint64(len(kvLenBuf) + len(k) + len(v))
	if kvLen >= chunkSize {
		// Do not store too big keys and values, since they do not
		// fit a chunk.
		return
	}

	b.mu.Lock()
	chunks := b.chunks
	needClean := false
	idx := b.idx
	idxNew := idx + kvLen
	chunkIdx := idx / chunkSize
	chunkIdxNew := idxNew / chunkSize
	if chunkIdxNew > chunkIdx {
		if chunkIdxNew >= uint64(len(chunks)) {
			idx = 0
			chunkIdx = 0
			b.gen++
			if b.gen&((1<<genSizeBits)-1) == 0 {
				b.gen++
			}
			needClean = true
		} else {
			idx = chunkIdxNew * chunkSize
			chunkIdx = chunkIdxNew
		}
		if b.clock {
			// Keep entries accessed since they were written at the head of the chunk.
			idx += b.reinsertAccessedLocked(chunkIdx, kvLen)
		} else {
			chunks[chunkIdx] = chunks[chunkIdx][:0]
		}
		idxNew = idx + kvLen
	}
	chunk := chunks[chunkIdx]
	if chunk == nil {
		chunk = getChunk()
		chunk = chunk[:0]
		if b.clock {
			b.refs[chunkIdx] = make([]uint64, refsWordsPerChunk)
		}
	}
	chunk = append(chunk, kvLenBuf[:]...)
	chunk = append(chunk, k...)
	chunk = append(chunk, v...)
	chunks[chunkIdx] = chunk
	b.m[h] = idx | (b.gen << bucketSizeBits)
	b.idx = idxNew
	if needClean {
		b.cleanLocked()
	}
	b.mu.Unlock()
}

// reinsertAccessedLocked prepares chunks[chunkIdx] for writing new entries when clock is enabled.
//
// The chunk contains the oldest entries in the bucket. Entries accessed since they were written
// are moved to the beginning of the chunk, so they become the newest entries.
// Their access bits are cleared, so they are evicted on the next pass if they aren't accessed again.
//
// Other entries are evicted lazily in the same way as without clock: they remain readable
// until they are overwritten by new entries. This is important for buckets with a single chunk,
// since such a chunk contains the most recently written entries too.
//
// Accessed entries are moved only while there is a room for the new entry with kvLen size,
// so a single Set call never touches more than one chunk.
//
// Returns the size of the moved entries.
//
// b.mu must be locked and b.gen must be already updated for the chunk.
func (b *bucket) reinsertAccessedLocked(chunkIdx, kvLen uint64) uint64 {
	chunk := b.chunks[chunkIdx]
	if chunk == nil {
		// The chunk wasn't used yet.
		return 0
	}

	// Entries in the chunk were written with the previous generation.
	bGen := b.gen & ((1 << genSizeBits) - 1)
	prevGen := bGen - 1
	if bGen == 1 {
		prevGen = maxGen
	}

	// The first pass calculates the size of entries to move, so the second pass knows
	// which of the remaining entries are going to be overwritten by the moved entries.
	movedLen := b.moveAccessedLocked(chunkIdx, prevGen, kvLen, false, 0)
	b.moveAccessedLocked(chunkIdx, prevGen, kvLen, true, movedLen)

	clear(b.refs[chunkIdx])
	b.chunks[chunkIdx] = chunk[:movedLen]
	return movedLen
}

// moveAccessedLocked iterates over entries in chunks[chunkIdx] written with prevGen
// and returns the summary size of accessed entries, which fit the chunk together with the new entry with kvLen size.
//
// If move is set, then it moves these entries to the beginning of the chunk and deletes the remaining entries
// located before movedLen, since they are overwritten by the moved entries.
func (b *bucket) moveAccessedLocked(chunkIdx, prevGen, kvLen uint64, move bool, movedLen uint64) uint64 {
	chunk := b.chunks[chunkIdx]
	refs := b.refs[chunkIdx]
	chunkStart := chunkIdx * chunkSize
	dstIdx := uint64(0)
	srcIdx := uint64(0)
	for srcIdx+4 <= uint64(len(chunk)) {
		kvLenBuf := chunk[srcIdx : srcIdx+4]
		keyLen := (uint64(kvLenBuf[0]) << 8) | uint64(kvLenBuf[1])
		valLen := (uint64(kvLenBuf[2]) << 8) | uint64(kvLenBuf[3])
		entryLen := 4 + keyLen + valLen
		if srcIdx+entryLen > uint64(len(chunk)) {
			// Corrupted data during the load from file.
			break
		}
		bitIdx := srcIdx / 4
		accessed := atomic.LoadUint64(&refs[bitIdx/64])&(1<<(bitIdx%64)) != 0
		if !accessed && (!move || srcIdx >= movedLen) {
			// Fast path - the entry stays in place.
			srcIdx += entryLen
			continue
		}

		h := xxhash.Sum64(chunk[srcIdx+4 : srcIdx+4+keyLen])
		if b.m[h] != (chunkStart+srcIdx)|(prevGen<<bucketSizeBits) {
			// The entry has been deleted or overwritten.
			srcIdx += entryLen
			continue
		}
		if accessed && dstIdx+entryLen+kvLen < chunkSize {
			if move {
				// The entry can be moved only to lower offset, so it never overwrites entries, which weren't processed yet.
				copy(chunk[dstIdx:], chunk[srcIdx:srcIdx+entryLen])
				b.m[h] = (chunkStart + dstIdx) | (b.gen << bucketSizeBits)
			}
			dstIdx += entryLen
		} else if move && srcIdx < movedLen {
			// The entry is overwritten by the moved entries.
			delete(b.m, h)
		}
		srcIdx += entryLen
	}
	return dstIdx
}

func (b *bucket) Get(dst, k []byte, h uint64, returnDst bool) ([]byte, bool) {
	b.mu.RLock()
	atomic.AddUint64(&b.getCalls, 1)
	found := false
	chunks := b.chunks
	v := b.m[h]
	bGen := b.gen & ((1 << genSizeBits) - 1)
	if v > 0 {
		gen := v >> bucketSizeBits
		idx := v & ((1 << bucketSizeBits) - 1)
		if gen == bGen && idx < b.idx || gen+1 == bGen && idx >= b.idx || gen == maxGen && bGen == 1 && idx >= b.idx {
			chunkIdx := idx / chunkSize
			if chunkIdx >= uint64(len(chunks)) {
				// Corrupted data during the load from file. Just skip it.
				atomic.AddUint64(&b.corruptions, 1)
				goto end
			}
			chunk := chunks[chunkIdx]
			idx %= chunkSize
			entryIdx := idx
			if idx+4 >= chunkSize {
				// Corrupted data during the load from file. Just skip it.
				atomic.AddUint64(&b.corruptions, 1)
				goto end
			}
			kvLenBuf := chunk[idx : idx+4]
			keyLen := (uint64(kvLenBuf[0]) << 8) | uint64(kvLenBuf[1])
			valLen := (uint64(kvLenBuf[2]) << 8) | uint64(kvLenBuf[3])
			idx += 4
			if idx+keyLen+valLen >= chunkSize {
				// Corrupted data during the load from file. Just skip it.
				atomic.AddUint64(&b.corruptions, 1)
				goto end
			}
			if string(k) == string(chunk[idx:idx+keyLen]) {
				idx += keyLen
				if returnDst {
					dst = append(dst, chunk[idx:idx+valLen]...)
				}
				found = true
				if b.clock {
					b.markAccessed(chunkIdx, entryIdx, gen != bGen)
				}
			} else {
				atomic.AddUint64(&b.collisions, 1)
			}
		}
	}
end:
	b.mu.RUnlock()
	if !found {
		atomic.AddUint64(&b.misses, 1)
	}
	return dst, found
}

// markAccessed marks the entry at entryIdx offset in chunks[chunkIdx] as accessed.
//
// isPrevGen must be set if the entry was written with the previous generation.
//
// b.mu must be read-locked.
func (b *bucket) markAccessed(chunkIdx, entryIdx uint64, isPrevGen bool) {
	if isPrevGen && chunkIdx == b.idx/chunkSize {
		// The entry is located in the chunk, which is being overwritten with new entries.
		// Its access bit may belong to a new entry, so do not set it.
		return
	}
	refs := b.refs[chunkIdx]
	if refs == nil {
		return
	}
	bitIdx := entryIdx / 4
	word := &refs[bitIdx/64]
	bit := uint64(1) << (bitIdx % 64)
	// Check the bit before setting it in order to avoid contention on frequently accessed entries.
	if atomic.LoadUint64(word)&bit == 0 {
		atomic.OrUint64(word, bit)
	}
}

func (b *bucket) Del(h uint64) {
	b.mu.Lock()
	delete(b.m, h)
	b.mu.Unlock()
}
