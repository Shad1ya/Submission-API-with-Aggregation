-- Live count of submissions per form, per UTC hour.

SET 'pipeline.name' = 'form-hourly-counts';
SET 'table.local-time-zone' = 'UTC';

-- Crash safety: every 5s Flink saves the counts AND its position in the
-- Postgres change log as one consistent snapshot.
SET 'execution.checkpointing.interval' = '5s';
SET 'execution.checkpointing.mode' = 'EXACTLY_ONCE';
SET 'execution.checkpointing.dir' = 'file:///checkpoints';
SET 'execution.checkpointing.externalized-checkpoint-retention' = 'RETAIN_ON_CANCELLATION';
SET 'restart-strategy.type' = 'fixed-delay';
SET 'restart-strategy.fixed-delay.attempts' = '1000';
SET 'restart-strategy.fixed-delay.delay' = '3s';

-- Source: existing rows first, then every new change from the log.
CREATE TABLE submissions (
    id         BIGINT,
    form_id    STRING,
    created_at TIMESTAMP_LTZ(6),
    PRIMARY KEY (id) NOT ENFORCED
) WITH (
    'connector' = 'postgres-cdc',
    'hostname' = 'postgres',
    'port' = '5432',
    'username' = 'app',
    'password' = 'app',
    'database-name' = 'submissions',
    'schema-name' = 'public',
    'table-name' = 'submissions',
    'slot.name' = 'flink_submissions',
    'decoding.plugin.name' = 'pgoutput',
    'debezium.publication.name' = 'flink_submissions',
    -- Keep this off. With it on, connector 3.6.0 can tell Postgres to discard
    -- log entries newer than the last checkpoint, shortly after a first start.
    -- A crash at that moment lost submissions (see README, "A bug we found").
    'scan.incremental.snapshot.enabled' = 'false'
);

-- Sink: the primary key makes this an upsert. Flink writes the full total
-- ("count is 42"), never "add 1", so repeating a write is harmless.
CREATE TABLE form_hourly_counts (
    form_id          STRING,
    hour_utc         TIMESTAMP(3),
    submission_count BIGINT,
    PRIMARY KEY (form_id, hour_utc) NOT ENFORCED
) WITH (
    'connector' = 'jdbc',
    'url' = 'jdbc:postgresql://postgres:5432/submissions',
    'table-name' = 'form_hourly_counts',
    'username' = 'app',
    'password' = 'app',
    'sink.buffer-flush.interval' = '1s'
);

INSERT INTO form_hourly_counts
SELECT form_id, hour_utc, COUNT(*)
FROM (
    SELECT form_id, FLOOR(CAST(created_at AS TIMESTAMP(3)) TO HOUR) AS hour_utc
    FROM submissions
)
GROUP BY form_id, hour_utc;
