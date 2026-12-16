#!/usr/bin/env bash
# Submit the Flink job. If an earlier checkpoint exists, continue from it.
source "$(dirname "$0")/common.sh"

echo "Waiting for Flink..."
for _ in $(seq 60); do
  curl -sf "$FLINK_URL/overview" | grep -q '"taskmanagers":[1-9]' && break
  sleep 1
done

if [ -n "$(running_job)" ]; then
  echo "Job is already running."
  exit
fi

docker compose exec -T jobmanager bash -ec '
  latest=$(ls -td /checkpoints/*/chk-*/_metadata 2>/dev/null | head -1 || true)
  : > /tmp/job.sql
  if [ -n "$latest" ]; then
    echo "Resuming from $(dirname "$latest")"
    echo "SET '\''execution.state-recovery.path'\'' = '\''file://$(dirname "$latest")'\'';" > /tmp/job.sql
  else
    echo "No earlier checkpoint: starting fresh"
  fi
  cat /opt/flink/sql/job.sql >> /tmp/job.sql
  bin/sql-client.sh -f /tmp/job.sql 2>/dev/null' | grep -E 'Resuming|starting fresh|Job ID|ERROR|Exception' || true

for _ in $(seq 60); do
  [ -n "$(running_job)" ] && { echo "Job is running."; exit; }
  sleep 1
done
echo "The job did not start. Check: docker compose logs jobmanager" >&2
exit 1
