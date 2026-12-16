#!/usr/bin/env bash
# Send 100,000 requests (20,000 duplicates), then check the database and Flink.
source "$(dirname "$0")/common.sh"
run_id="run-$(date +%s)"
docker compose build -q loadtest
docker compose run --rm -T loadtest -run-id "$run_id" "$@"
echo "Rows in the database:          $(db -Atc "SELECT count(*) FROM submissions WHERE idempotency_key LIKE '$run_id-%'")"
wait_for_match
