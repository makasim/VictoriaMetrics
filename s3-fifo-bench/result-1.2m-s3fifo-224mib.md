# Ingestion test: 1.2M active series, churn 30%/1m, S3-FIFO 224MiB (main 192MiB + small 32MiB), ghost 4x

Window: 2026-12-03T10:52:56Z .. 2026-12-03T11:12:56Z (1200s).

| metric | FIFO (stock) | S3-FIFO | S3-FIFO / FIFO |
|---|---|---|---|
| rows/s | 223,753 | 224,564 | 1.00 |
| new series/s | 6,070 | 6,102 | 1.01 |
| slow inserts/s | 33,267 | 11,481 | 0.35 |
| excess slow inserts/s | 27,197 | 5,379 | 0.20 |
| tsid miss ratio | 14.87% | 5.11% | 0.34 |
| tsid entries (avg) | 1,366,862 | 1,304,278 | 0.95 |
| tsid size MiB (avg) | 192 | 243 | 1.27 |
| tsid mode (max) | 2 | 2 | 1.00 |
| tsid mode (min) | 2 | 2 | 1.00 |
| CPU cores | 2.38 | 1.12 | 0.47 |
| RSS MiB (avg) | 1,563 | 1,613 | 1.03 |

Mode: 0 = split, 1 = switching, 2 = whole. The S3-FIFO build always reports 2.

## Timeline (5m windows)

| end | excess/s FIFO | excess/s S3-FIFO | tsid miss FIFO | tsid miss S3-FIFO | CPU FIFO | CPU S3-FIFO | mode FIFO |
|---|---|---|---|---|---|---|---|
| 10:57 | 23,038 | 5,151 | 12.27% | 4.88% | 1.30 | 0.85 | 2 |
| 11:02 | 40,731 | 6,981 | 19.64% | 5.64% | 2.38 | 1.15 | 2 |
| 11:07 | 27,615 | 5,294 | 15.52% | 5.19% | 2.90 | 1.24 | 2 |
| 11:12 | 17,403 | 4,089 | 11.47% | 4.66% | 2.95 | 1.23 | 2 |
