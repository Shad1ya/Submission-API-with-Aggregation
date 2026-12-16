#!/usr/bin/env bash
# The load test lands in the current hour. This adds rows dated over the last
# 4 hours, directly in the database, to show the per-hour breakdown.
source "$(dirname "$0")/common.sh"
db -c "
  INSERT INTO submissions (form_id, idempotency_key, email, created_at)
  SELECT 'contact-form', 'seed-' || gen_random_uuid(), 'seed@example.com', now() - h * interval '1 hour'
  FROM generate_series(1, 4) h, generate_series(1, h * 10)"
wait_for_match
scripts/counts.sh
