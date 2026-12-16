-- Every accepted form submission. The UNIQUE constraint is what guarantees
-- that one idempotency_key can never produce two rows, even under concurrency.
CREATE TABLE submissions (
    id              BIGSERIAL PRIMARY KEY,
    form_id         TEXT        NOT NULL,
    idempotency_key TEXT        NOT NULL UNIQUE,
    email           TEXT        NOT NULL,
    data            JSONB       NOT NULL DEFAULT '{}',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Serves GET /forms/{form_id}/submissions (filter by form, newest first).
CREATE INDEX submissions_form_id_idx ON submissions (form_id, id DESC);

-- Flink needs the full old row if a submission is ever updated or deleted.
ALTER TABLE submissions REPLICA IDENTITY FULL;

-- The change feed that Flink reads. Limited to this one table.
CREATE PUBLICATION flink_submissions FOR TABLE submissions;

-- Written only by Flink: one row per form per hour.
CREATE TABLE form_hourly_counts (
    form_id          TEXT      NOT NULL,
    hour_utc         TIMESTAMP NOT NULL,
    submission_count BIGINT    NOT NULL,
    PRIMARY KEY (form_id, hour_utc)
);
