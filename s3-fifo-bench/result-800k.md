# Ingestion test: 800k active series, churn 30%/1m, baseline -cacheExpireDuration=2m

Window: 2026-12-03T06:24:24Z .. 2026-12-03T06:44:24Z (1200s).

| metric | FIFO (stock) | S3-FIFO | S3-FIFO / FIFO |
|---|---|---|---|
| rows/s | 159,883 | 159,859 | 1.00 |
| new series/s | 4,217 | 4,193 | 0.99 |
| slow inserts/s | 6,002 | 4,797 | 0.80 |
| excess slow inserts/s | 1,784 | 605 | 0.34 |
| tsid miss ratio | 3.75% | 3.00% | 0.80 |
| tsid entries (avg) | 1,608,926 | 1,052,064 | 0.65 |
| tsid size MiB (avg) | 192 | 196 | 1.02 |
| tsid mode (max) | 2 | 2 | 1.00 |
| tsid mode (min) | 2 | 2 | 1.00 |
| CPU cores | 0.54 | 0.45 | 0.84 |
| RSS MiB (avg) | 1,467 | 1,414 | 0.96 |

Mode: 0 = split, 1 = switching, 2 = whole. The S3-FIFO build always reports 2.

## Timeline (5m windows)

| end | excess/s FIFO | excess/s S3-FIFO | tsid miss FIFO | tsid miss S3-FIFO | CPU FIFO | CPU S3-FIFO | mode FIFO |
|---|---|---|---|---|---|---|---|
| 06:29 | 1,608 | 634 | 3.55% | 2.95% | 0.48 | 0.43 | 2 |
| 06:34 | 1,857 | 544 | 3.74% | 2.91% | 0.51 | 0.44 | 2 |
| 06:39 | 1,833 | 693 | 3.85% | 3.14% | 0.55 | 0.47 | 2 |
| 06:44 | 1,838 | 547 | 3.87% | 3.01% | 0.63 | 0.48 | 2 |
