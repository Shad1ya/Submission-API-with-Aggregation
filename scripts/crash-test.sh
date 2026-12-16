#!/usr/bin/env bash
# Kill Flink's worker while submissions are arriving, bring it back, and check
# that nothing was lost or counted twice.
source "$(dirname "$0")/common.sh"
job=$(running_job)
[ -n "$job" ] || { echo "Flink job is not running. Run scripts/start.sh first." >&2; exit 1; }
docker compose build -q loadtest

echo "1. Sending 100,000 requests in the background"
docker compose run --rm -T loadtest > /dev/null &
load=$!
sleep 3

echo "2. Killing the Flink worker (SIGKILL, no clean shutdown)"
docker compose kill -s SIGKILL taskmanager
echo "   Flink has counted $(db -Atc 'SELECT coalesce(sum(submission_count), 0) FROM form_hourly_counts') of $(db -Atc 'SELECT count(*) FROM submissions') submissions so far"
wait $load
echo "   Load finished with Flink down: $(db -Atc 'SELECT coalesce(sum(submission_count), 0) FROM form_hourly_counts') of $(db -Atc 'SELECT count(*) FROM submissions') counted"

echo "3. Starting the worker again"
docker compose up -d --no-deps taskmanager
wait_for_match

restored=$(curl -sf "$FLINK_URL/jobs/$job/checkpoints" | grep -oE '"restored":\{"id":[0-9]+' | grep -oE '[0-9]+$' || true)
echo "Restored from checkpoint: ${restored:-none}"
[ -n "$restored" ]
