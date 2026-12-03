# Ingestion test: 1.2M active series, churn 30%/1m, S3-FIFO ghost 4x (ghostBytesPerSlot=40)

Window: 2026-12-03T10:16:16Z .. 2026-12-03T10:36:16Z (1200s).

| metric | FIFO (stock) | S3-FIFO | S3-FIFO / FIFO |
|---|---|---|---|
| rows/s | 212,252 | 211,570 | 1.00 |
| new series/s | 5,815 | 5,941 | 1.02 |
| slow inserts/s | 30,658 | 71,530 | 2.33 |
| excess slow inserts/s | 24,843 | 65,589 | 2.64 |
| tsid miss ratio | 14.44% | 33.81% | 2.34 |
| tsid entries (avg) | 1,391,985 | 1,113,427 | 0.80 |
| tsid size MiB (avg) | 192 | 208 | 1.08 |
| tsid mode (max) | 2 | 2 | 1.00 |
| tsid mode (min) | 2 | 2 | 1.00 |
| CPU cores | 2.13 | 2.59 | 1.22 |
| RSS MiB (avg) | 1,559 | 1,574 | 1.01 |

Mode: 0 = split, 1 = switching, 2 = whole. The S3-FIFO build always reports 2.

## Timeline (5m windows)

| end | excess/s FIFO | excess/s S3-FIFO | tsid miss FIFO | tsid miss S3-FIFO | CPU FIFO | CPU S3-FIFO | mode FIFO |
|---|---|---|---|---|---|---|---|
| 10:21 | 39,673 | 78,894 | 19.42% | 35.86% | 1.88 | 1.93 | 2 |
| 10:26 | 36,356 | 74,349 | 18.65% | 35.17% | 2.65 | 2.63 | 2 |
| 10:31 | 12,691 | 58,451 | 8.93% | 31.02% | 2.01 | 2.90 | 2 |
| 10:36 | 10,651 | 50,664 | 8.43% | 32.47% | 1.96 | 2.92 | 2 |
