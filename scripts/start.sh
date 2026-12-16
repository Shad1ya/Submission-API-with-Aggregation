#!/usr/bin/env bash
# Start everything: database, API, Flink and the Flink job.
source "$(dirname "$0")/common.sh"
docker compose build jobmanager api
docker compose up -d
scripts/submit-job.sh
echo "API:             http://localhost:8090"
echo "Flink dashboard: http://localhost:8091"
