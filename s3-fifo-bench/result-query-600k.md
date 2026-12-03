# Query test: 600k active series, no churn, steady queries + cache wiper

Window: 2026-12-03T13:12:34Z .. 13:47:20Z, 15s samples from both vmstorages' /metrics.

## Setup

- 429 targets (~600k series), scrape interval 10s, no churn.
- Both vmstorages: `-storage.cacheSizeStorageTSID=192MiB`, `-storage.cacheSizeStorageMetricName=64MiB`, 4 CPU / 4G.
  - FIFO (stock v1.157.0, default `-cacheExpireDuration=30m`): 64MiB, ~630k names (~106 bytes per name).
  - S3-FIFO (workingsetcache-s3-fifo 37e84ae58c, ghost 4x): main 32MiB + small 32MiB.
- Steady load: vmalert, 17 recording rules in 4 groups every 15s, reading ~95k series
  (node_cpu_seconds_total, 4 node_disk_*, 6 node_network_* metrics). ~240k metricName lookups per 15s per node.
- Wiper: `count({__name__=~".+"})` with `nocache=1` every ~5m 15s, reads all ~600k names. 12-16s per run.
- `storage/metricIDs` is ~150MiB by default (no flag), so all the series fit there. It isn't a part of the comparison.

## Steady query misses after every wipe

Sum of storage/metricName misses from the end of the wipe until the next wipe. Only the steady rules run there.

| wipe | FIFO misses | FIFO first 15s after | S3-FIFO misses |
|---|---|---|---|
| 13:16:05 | 24,227 | 10.1% | 0 |
| 13:21:19 | 21,357 | 9.1% | 0 |
| 13:26:35 | 21,078 | 9.0% | 0 |
| 13:31:49 | 21,029 | 8.9% | 24 |
| 13:37:05 | 30,458 | 12.2% | 8 |
| 13:42:21 | 30,176 | 12.2% | 306 |
| total | 148,325 | | 338 |

FIFO loses ~20-30k names of the steady working set (~95k series) on every wipe. Most of them are missed in the first 15s
after the wipe (9-12% miss ratio), then the tail lasts ~1-2 minutes. S3-FIFO keeps the steady working set in main.

## Wipe windows

| wipe window | FIFO metricName misses | S3-FIFO metricName misses | FIFO CPU | S3-FIFO CPU |
|---|---|---|---|---|
| 13:16:19 | 605,824 | 542,221 | 0.89 | 0.60 |
| 13:21:34 | 563,633 | 421,609 | 0.76 | 0.94 |
| 13:26:49 | 521,151 | 392,417 | 0.74 | 0.71 |
| 13:32:05 | 520,470 | 504,432 | 0.89 | 0.93 |
| 13:37:20 | 508,529 | 365,804 | 1.03 | 0.75 |
| 13:42:35 | 507,357 | 494,848 | 0.82 | 0.78 |

The wipe itself misses most of its names on both nodes, since neither cache holds all 600k names.
S3-FIFO misses fewer of them: part of the previous wipe's names survives in the small queue.

## Notes

- Steady-only windows: 0% metricName misses on both nodes. CPU ~0.2-0.35 cores on both.
- The FIFO baseline started in split mode and switched to whole mode during the first wipe.
- At 13:42:35 the FIFO node also missed 532,937 storage/metricIDs lookups, while S3-FIFO missed 39.
  It is likely the FIFO split-mode rotation of storage/metricIDs (`-cacheExpireDuration=30m` after the start),
  so the wipe found the cache empty. Not verified.
- 64MiB holds ~630k names in FIFO, i.e. almost all the 600k series, so the wipe is only ~1x the FIFO cache size.
  A bigger wipe relative to the cache would evict more of the steady set.
