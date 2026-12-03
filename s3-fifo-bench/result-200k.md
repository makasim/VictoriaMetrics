# Ingestion test: 200k active series, churn 30%/1m, baseline -cacheExpireDuration=2m

Window: 2026-12-03T05:43:14Z .. 2026-12-03T06:03:14Z (1200s).

| metric | FIFO (stock) | S3-FIFO | S3-FIFO / FIFO |
|---|---|---|---|
| rows/s | 40,036 | 40,034 | 1.00 |
| new series/s | 1,044 | 1,047 | 1.00 |
| slow inserts/s | 1,044 | 1,070 | 1.02 |
| excess slow inserts/s | 0 | 22 | - |
| tsid miss ratio | 2.61% | 2.67% | 1.02 |
| tsid entries (avg) | 562,333 | 1,322,528 | 2.35 |
| tsid size MiB (avg) | 120 | 194 | 1.61 |
| tsid mode (max) | 0 | 2 | - |
| tsid mode (min) | 0 | 2 | - |
| CPU cores | 0.12 | 0.12 | 1.01 |
| RSS MiB (avg) | 597 | 663 | 1.11 |

Mode: 0 = split, 1 = switching, 2 = whole. The S3-FIFO build always reports 2.

## Timeline (5m windows)

| end | excess/s FIFO | excess/s S3-FIFO | tsid miss FIFO | tsid miss S3-FIFO | CPU FIFO | CPU S3-FIFO | mode FIFO |
|---|---|---|---|---|---|---|---|
| 05:48 | 0 | 50 | 2.73% | 2.88% | 0.11 | 0.11 | 0 |
| 05:53 | 0 | 38 | 2.60% | 2.73% | 0.12 | 0.12 | 0 |
| 05:58 | 0 | 0 | 2.37% | 2.36% | 0.11 | 0.12 | 0 |
| 06:03 | 0 | 0 | 2.72% | 2.72% | 0.12 | 0.12 | 0 |
