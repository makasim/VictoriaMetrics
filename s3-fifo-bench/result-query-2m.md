# Query test: 2M active series, no churn, steady queries + cache wiper

Window: 2026-12-03T14:15:43Z .. 14:55:50Z, 15s samples from both vmstorages' /metrics.

## Setup

- 1429 targets (~2M series), scrape interval 10s, no churn.
- Both vmstorages: 4 CPU / 4G, `-storage.cacheSizeStorageTSID=512MiB` (all the series fit),
  `-storage.cacheSizeStorageMetricName=128MiB`, `-memory.allowedBytes=1GiB` (storage/metricIDs = 64MiB).
  - FIFO (stock v1.157.0): metricName 128MiB (holds ~1.6M names, ~80 bytes per name), metricIDs 64MiB.
  - S3-FIFO (workingsetcache-s3-fifo 37e84ae58c, ghost 4x): metricName main 96MiB + small 32MiB,
    metricIDs main 32MiB + small 32MiB.
- Steady load: vmalert, 17 recording rules in 4 groups every 15s, reading ~310k series.
  ~760k metricName lookups per 15s per node.
- Wiper: `count({__name__=~".+"})` with `nocache=1`, reads all ~2M names, then a 3m pause.
  A run takes 65-155s, so a wipe starts every ~4-5 minutes.

## Per wipe cycle

A cycle is from a wipe start to the next wipe start. Misses and CPU are summed over the cycle.

| wipe start | FIFO metricName misses | S3-FIFO metricName misses | FIFO metricIDs misses | S3-FIFO metricIDs misses | FIFO CPU-s | S3-FIFO CPU-s | FIFO 15s windows with misses | S3-FIFO 15s windows with misses |
|---|---|---|---|---|---|---|---|---|
| 14:19:55 | 1,435,496 | 1,791,898 | 2,073,349 | 1,791,213 | 284 | 277 | 4 | 2 |
| 14:24:25 | 2,293,899 | 1,796,188 | 2,075,859 | 1,579,783 | 262 | 246 | 4 | 2 |
| 14:28:29 | 2,231,383 | 1,690,088 | 2,074,785 | 1,580,036 | 319 | 277 | 4 | 3 |
| 14:33:14 | 2,208,304 | 1,691,488 | 2,077,418 | 1,580,234 | 325 | 302 | 5 | 3 |
| 14:38:07 | 2,241,006 | 1,698,346 | 2,075,604 | 1,580,401 | 305 | 282 | 4 | 3 |
| 14:42:42 | 2,195,215 | 1,707,707 | 2,074,930 | 1,580,517 | 262 | 237 | 4 | 2 |
| 14:46:48 | 2,215,026 | 1,689,974 | 2,086,017 | 1,580,574 | 331 | 310 | 5 | 3 |
| 14:51:51 | 2,217,329 | 1,689,939 | 2,075,179 | 1,580,645 | 297 | 288 | 4 | 3 |

The first cycle is a warm-up: the FIFO metricName cache was still filling (and in split mode before it).

Steady cycles (14:24 .. 14:55):

| | FIFO | S3-FIFO | S3-FIFO / FIFO |
|---|---|---|---|
| metricName misses per cycle | ~2.22M | ~1.70M | 0.76 |
| metricIDs misses per cycle | ~2.08M | ~1.58M | 0.76 |
| CPU-s per cycle | ~300 | ~277 | 0.92 |
| 15s windows with misses per wipe | 4-5 | 2-3 | |

## Observations

- Between wipes both nodes have 0% misses in both caches.
- The wipe reads ~2M names. FIFO misses ~2.2M names per cycle, i.e. more than the wipe itself reads:
  ~200k of the steady working set (~310k series) is evicted and missed again by the steady rules.
  S3-FIFO misses ~1.7M: the steady set stays in main, and part of the wipe's names survive between wipes.
- S3-FIFO finishes its part of the wipe 15-30s earlier (2-3 windows with misses vs 4-5).
  The FIFO node keeps missing for another 15-30s: the wipe and the steady rules both miss there.
- storage/metricIDs: the steady rules never missed on either node, i.e. 64MiB keeps the steady set in both.
  The wipe itself misses ~2.08M on FIFO vs ~1.58M on S3-FIFO.
- The wipe query takes 65-155s, it is limited by vmselect (2 CPU), not by vmstorage.

## Notes

- 128MiB holds ~1.6M names in FIFO (~80 bytes per name), so the wipe is ~1.25x the FIFO cache size.
- The wiper interval was changed twice at the start (5m -> 2m -> 3m pause); a cut-off wipe hit at ~14:18:40,
  before the first cycle in the table.
