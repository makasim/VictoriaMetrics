# FIFO vs S3-FIFO in workingsetcache: results so far

## Setup and traffic

- **Load:** vmagent scrapes node-exporter through nginx, about 1,400 series per target, every 10s. It writes to two vminserts with replication factor 2, so both vmstorages receive identical data. 4 CPUs per vmstorage, 3 in the first three insert tests.
- **Nodes compared:**
  - Stock v1.157.0 (FIFO, curr/prev split, switching to whole mode when full).
  - The branch build (S3-FIFO: 10% small queue, 90% main queue with CLOCK, ghost queue of evicted keys).
- **Insert tests:** 30% of targets replaced every minute, so new series are created constantly. The tsid cache (`storage/tsid`) is 192MiB unless stated. Each figure is averaged over 20 minutes after 10 minutes of warm-up.
- **Select test:** 2M series, no churn.
  - Steady load: 17 vmalert rules every 15s, reading about 310k series (16% of the total).
  - A wiper query, `count({__name__=~".+"})`, reads all 2M series, then pauses 3 minutes.
  - Caches: `storage/metricName` is 128MiB and `storage/metricIDs` is 64MiB on both nodes.

**Excess slow inserts** = slow-path inserts minus new series. These are existing series that had to be looked up in the index because they were evicted from the cache.

## Insert path (`storage/tsid`)

| case | active series | FIFO excess/s | S3-FIFO excess/s | FIFO miss | S3-FIFO miss | FIFO CPU (cores) | S3-FIFO CPU (cores) | FIFO RSS MiB | S3-FIFO RSS MiB |
|---|---|---|---|---|---|---|---|---|---|
| split mode (FIFO stays in split mode, `-cacheExpireDuration=2m`) | 200k | 0 | 22 | 2.61% | 2.67% | 0.12 | 0.12 | 597 | 663 |
| whole mode, series fit the cache | 800k | 1,784 | 605 | 3.75% | 3.00% | 0.54 | 0.45 | 1,467 | 1,414 |
| whole mode, S3-FIFO worse (equal 192MiB) | 1.2M | 28,602 | 66,124 | 17.7% | 37.0% | 2.68 | 2.48 | 1,570 | 1,539 |
| whole mode, S3-FIFO with extra memory (224MiB + 19MiB ghost) | 1.2M | 27,197 | 5,379 | 14.9% | 5.1% | 2.38 | 1.12 | 1,563 | 1,613 |

- **Split mode:** no difference. Both miss ratios equal the new-series rate. S3-FIFO fills the whole cache and costs about 65MiB more RSS.
- **Whole mode, series fit:** S3-FIFO does 3× fewer excess inserts and uses 17% less CPU. At 1M series the gap narrows to 0.69× (7.1k vs 4.9k excess/s).
- **S3-FIFO worse:** at equal memory, S3-FIFO's main is 160MiB. With the CLOCK duplicate copies that holds only about 1.1M entries, fewer than the 1.2M active series, so it thrashes. Both nodes were CPU-bound and ingestion lagged. A 4× bigger ghost queue didn't help: miss ratio 33.8%, excess 65.6k/s.
- **S3-FIFO with extra memory:** with main at FIFO's full 192MiB, S3-FIFO does 5× fewer excess inserts and uses half the CPU, for about 27% more cache memory. After about 11:07 FIFO was pinned at its 3-core limit and ingestion lagged on both nodes.

## Select path (2M series, no churn)

Averages per wipe cycle, 7 cycles:

| | FIFO | S3-FIFO | S3-FIFO / FIFO |
|---|---|---|---|
| `storage/metricName` misses per cycle | ~2.22M | ~1.70M | 0.76 |
| `storage/metricIDs` misses per cycle | ~2.08M | ~1.58M | 0.76 |
| CPU-seconds per cycle | ~300 | ~277 | 0.92 |
| 15s windows with misses per wipe | 4–5 | 2–3 | |
| misses between wipes | 0 | 0 | |

- **FIFO loses about 200k of the ~310k steady series on each wipe** and re-reads them from the index. S3-FIFO keeps the steady set in main, so the wipe's names only pass through the small queue.
- **The 600k run showed the same pattern:** FIFO had about 148k extra misses over 6 wipes, S3-FIFO 338.
- **The effect is moderate.** FIFO's 128MiB holds about 1.6M names, so each wipe is only about 1.25× its cache.

## Takeaway

S3-FIFO helps when the working set nearly fills the cache: churn on the insert path, and one-off heavy queries on the select path. It hurts when its main queue (90% of the cache, less the CLOCK duplicate copies) can't hold the active set but FIFO's full cache can. Keeping main at the configured size, with small and ghost allocated on top, avoids that case, at the cost of about 27% more memory for each cache.

## Detailed results

- `result-200k.md`, `result-800k.md`, `result-1m.md`, `result-1.2m.md`
- `result-1.2m-ghost4x.md`, `result-1.2m-s3fifo-224mib.md`
- `result-query-600k.md`, `result-query-2m.md`
