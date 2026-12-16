# Form submissions API with live hourly counts

A Go REST API that stores form submissions without duplicates, plus an Apache Flink job that keeps a live count per form, per hour.

```
client ──> Go API ──> Postgres (submissions)
                          │ change log
                          ▼
                        Flink ──> Postgres (form_hourly_counts)
```

## Run it

You only need Docker. The first start downloads several images.

```sh
scripts/start.sh        # database, API, Flink and the Flink job
scripts/test.sh         # Go tests
scripts/loadtest.sh     # 100,000 requests, 20,000 of them duplicates
scripts/seed-hours.sh   # add rows dated over the last 4 hours
scripts/counts.sh       # show the counts (live: watch -n1 scripts/counts.sh)
scripts/crash-test.sh   # kill Flink mid-load and verify the counts
docker compose down     # stop (add -v to also delete all data)
```

- API: http://localhost:8090
- Flink dashboard: http://localhost:8091

## API

**`POST /submissions`**

```sh
curl -i localhost:8090/submissions -d '{"form_id":"contact-form","idempotency_key":"abc-123",
  "email":"user@example.com","data":{"name":"John","message":"Hello"}}'
```

| Status | Meaning |
|---|---|
| 201 | Stored |
| 200 | This `idempotency_key` was used before; the existing submission is returned |
| 400 | Invalid JSON, invalid email, missing `form_id` or `idempotency_key`, or `data` is not an object |

**`GET /forms/{form_id}/submissions?page=1`** returns 10 per page, newest first, with `total` and `total_pages`.

## Load test results

Measured on a laptop (Intel i5-1235U) with the API, Postgres, Flink and the load generator all running on it, over 100 connections.

| | Result |
|---|---|
| Requests sent | 100,000 |
| Submissions stored | 80,000 (also confirmed by counting rows in the database) |
| Duplicates rejected | 20,000 |
| Errors | 0 |
| Throughput | 9,739 requests/sec |
| Latency p50 / p95 / p99 | 9.4 / 16.9 / 22.9 ms |

Other runs on the same laptop ranged from about 9,700 to 16,500 requests/sec. The fastest was without the Flink job running.

Duplicates are shuffled among the originals, so some arrive close together. The load test also checks that both replies for a key return the same record.

## Design choices

**Duplicates are blocked by the database.** `idempotency_key` has a `UNIQUE` constraint, and the API uses `INSERT ... ON CONFLICT DO NOTHING`. Checking with a `SELECT` first would leave a gap in which two simultaneous requests could both insert. This also works with several API instances. Keys are unique across all forms.

**Flink reads Postgres's change log (CDC).** If the API wrote to both Postgres and Kafka, a crash between the two writes would lose an event. Here there is one write, and Flink sees every committed row. Kafka would make sense with several independent consumers, or to keep stream traffic off the database.

**Plain `GROUP BY` instead of a Flink time window.** A normal window reports when the hour ends. The task asks for continuous updates, so each new submission updates its total. The trade-off is that Flink keeps one small counter per form per hour forever; a long-running system would expire old hours.

**Hours are UTC** and use the time the submission was stored.

## How a Flink crash is handled

1. Every 5 seconds Flink saves a **checkpoint**: the counts and its position in the Postgres change log, as one consistent snapshot.
2. Postgres keeps its log until Flink confirms a checkpoint, using a **replication slot**.
3. After a crash, Flink restores the last checkpoint and replays the log from that position. **Nothing is lost**, and the counts and position always agree.
4. Replayed rows may rewrite a result that was already written. Flink writes the total ("the count is 42"), not "add 1", so the row ends up correct. **Nothing is double-counted.** Until replay catches up, a count can briefly show an older total.

Flink's state is exactly-once. Writes to the results table are at-least-once, but repeating them is harmless.

- **Worker crash:** Flink restarts the job by itself.
- **Whole Flink cluster lost:** `scripts/submit-job.sh` resumes from the newest checkpoint on disk. In production, Flink's high-availability mode would do this automatically.

### A bug we found with the crash test

The first version lost 662 of 160,201 submissions after a crash. The checkpoint was at log position `0/4F9F028`, but Postgres had been told it could discard everything up to `0/5002E98`.

The cause is in the CDC connector (3.6.0) with incremental snapshots on. It confirms checkpoints three behind the latest. Checkpoints taken while it is still copying existing rows have no log position, and for those it confirms its *current* position instead. A crash before the next checkpoint then loses the gap.

Setting `scan.incremental.snapshot.enabled` to `false` fixed it: that mode confirms the position saved in the checkpoint. Crash tests then matched exactly in 4 of 4 runs, 3 of them from a fresh start in the risky window. The trade-off is a slower first copy of a very large existing table, because it runs in one thread.

## Known limits

- If Flink stays down for a long time, Postgres's log keeps growing. Production needs an alert on replication slot lag.
- Page numbers use `OFFSET`, so very deep pages get slower. Cursor pagination would fix that.
- There is no login or rate limiting, and the passwords are for local use only.

## Layout

| Folder | Contents |
|---|---|
| `api/` | Go API: `handlers.go` (HTTP), `validate.go`, `store.go` (SQL), `api_test.go` |
| `db/` | Tables and the change feed for Flink |
| `flink/` | Flink image and the job, `sql/job.sql` |
| `loadtest/` | Go load generator |
| `scripts/` | Everything you run |
