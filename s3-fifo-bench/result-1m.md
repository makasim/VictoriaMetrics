# Ingestion test: 1M active series, churn 30%/1m, baseline -cacheExpireDuration=2m

Window: 2026-12-03T08:05:47Z .. 2026-12-03T08:25:47Z (1200s).

| metric | FIFO (stock) | S3-FIFO | S3-FIFO / FIFO |
|---|---|---|---|
| rows/s | 199,671 | 199,676 | 1.00 |
| new series/s | 5,508 | 5,510 | 1.00 |
| slow inserts/s | 12,641 | 10,428 | 0.82 |
| excess slow inserts/s | 7,133 | 4,918 | 0.69 |
| tsid miss ratio | 6.33% | 5.22% | 0.82 |
| tsid entries (avg) | 1,413,880 | 1,097,316 | 0.78 |
| tsid size MiB (avg) | 192 | 196 | 1.02 |
| tsid mode (max) | 2 | 2 | 1.00 |
| tsid mode (min) | 2 | 2 | 1.00 |
| CPU cores | 1.49 | 1.24 | 0.83 |
| RSS MiB (avg) | 1,574 | 1,498 | 0.95 |

Mode: 0 = split, 1 = switching, 2 = whole. The S3-FIFO build always reports 2.

## Timeline (5m windows)

| end | excess/s FIFO | excess/s S3-FIFO | tsid miss FIFO | tsid miss S3-FIFO | CPU FIFO | CPU S3-FIFO | mode FIFO |
|---|---|---|---|---|---|---|---|
| 08:10 | 6,204 | 4,787 | 5.87% | 5.14% | 0.98 | 0.83 | 2 |
| 08:15 | 7,137 | 4,920 | 6.30% | 5.21% | 1.25 | 1.01 | 2 |
| 08:20 | 7,151 | 5,137 | 6.30% | 5.30% | 1.61 | 1.40 | 2 |
| 08:25 | 8,050 | 4,829 | 6.85% | 5.24% | 2.13 | 1.75 | 2 |
