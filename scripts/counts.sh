#!/usr/bin/env bash
# Show Flink's live results. Live view: watch -n1 scripts/counts.sh
source "$(dirname "$0")/common.sh"
db -c "SELECT * FROM form_hourly_counts ORDER BY hour_utc DESC, form_id"
