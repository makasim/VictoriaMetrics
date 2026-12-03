# Ingestion test: 1.2M active series, churn 30%/1m, baseline -cacheExpireDuration=2m

Window: 2026-12-03T07:09:20Z .. 2026-12-03T07:29:20Z (1200s).

| metric | FIFO (stock) | S3-FIFO | S3-FIFO / FIFO |
|---|---|---|---|
| rows/s | 193,420 | 194,133 | 1.00 |
| new series/s | 5,548 | 5,635 | 1.02 |
| slow inserts/s | 34,150 | 71,759 | 2.10 |
| excess slow inserts/s | 28,602 | 66,124 | 2.31 |
| tsid miss ratio | 17.70% | 36.96% | 2.09 |
| tsid entries (avg) | 1,337,648 | 1,174,559 | 0.88 |
| tsid size MiB (avg) | 192 | 196 | 1.02 |
| tsid mode (max) | 2 | 2 | 1.00 |
| tsid mode (min) | 2 | 2 | 1.00 |
| CPU cores | 2.68 | 2.48 | 0.93 |
| RSS MiB (avg) | 1,570 | 1,539 | 0.98 |

Mode: 0 = split, 1 = switching, 2 = whole. The S3-FIFO build always reports 2.

## Timeline (5m windows)

| end | excess/s FIFO | excess/s S3-FIFO | tsid miss FIFO | tsid miss S3-FIFO | CPU FIFO | CPU S3-FIFO | mode FIFO |
|---|---|---|---|---|---|---|---|
| 07:14 | 45,493 | 83,614 | 21.86% | 37.71% | 2.00 | 1.82 | 2 |
| 07:19 | 31,728 | 75,096 | 16.98% | 36.38% | 2.83 | 2.57 | 2 |
| 07:24 | 20,249 | 59,464 | 14.60% | 36.96% | 2.94 | 2.83 | 2 |
| 07:29 | 17,000 | 46,120 | 15.46% | 36.62% | 2.94 | 2.69 | 2 |
