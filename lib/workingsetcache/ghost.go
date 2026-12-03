package workingsetcache

import (
	"sync/atomic"
)

// ghost remembers hashes of keys recently set to the small cache.
//
// It is the ghost queue of S3-FIFO: a key, which is set again after it was evicted from the small cache
// without being accessed, is admitted directly into the main cache.
//
// ghost is a direct-mapped table of 32-bit fingerprints. A new key overwrites an older key in the same slot,
// so the table remembers approximately the last len(fps) keys. False positives are possible with 1/2^32 probability.
type ghost struct {
	fps []uint32
}

// ghostBytesPerSlot is the assumed average size of an entry in the main cache.
//
// The ghost has a slot per every ghostBytesPerSlot bytes of the main cache,
// so it remembers approximately the same number of keys as the main cache contains.
// It occupies 4/ghostBytesPerSlot = 2.5% of the main cache size.
const ghostBytesPerSlot = 160

func newGhost(mainBytes int) *ghost {
	n := mainBytes / ghostBytesPerSlot
	if n < 1 {
		n = 1
	}
	return &ghost{
		fps: make([]uint32, n),
	}
}

func (g *ghost) add(h uint64) {
	atomic.StoreUint32(&g.fps[h%uint64(len(g.fps))], ghostFingerprint(h))
}

func (g *ghost) has(h uint64) bool {
	return atomic.LoadUint32(&g.fps[h%uint64(len(g.fps))]) == ghostFingerprint(h)
}

func (g *ghost) reset() {
	for i := range g.fps {
		atomic.StoreUint32(&g.fps[i], 0)
	}
}

func (g *ghost) sizeBytes() uint64 {
	return uint64(len(g.fps)) * 4
}

func ghostFingerprint(h uint64) uint32 {
	fp := uint32(h >> 32)
	if fp == 0 {
		// Zero is reserved for empty slots.
		fp = 1
	}
	return fp
}
