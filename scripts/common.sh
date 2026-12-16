# Shared by the other scripts.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

FLINK_URL=http://localhost:8091

db() { docker compose exec -T postgres psql -U app -d submissions -v ON_ERROR_STOP=1 "$@"; }

running_job() {
  curl -sf "$FLINK_URL/jobs/overview" |
    grep -oE '"jid":"[0-9a-f]+","name":"form-hourly-counts"[^}]*"state":"(RUNNING|RESTARTING|CREATED|INITIALIZING|FAILING)"' |
    head -1 | cut -d'"' -f4 || true
}

# Rows where Flink's count differs from counting the submissions directly.
DIFF_SQL="
  SELECT coalesce(a.form_id, f.form_id) AS form_id, coalesce(a.hour_utc, f.hour_utc) AS hour_utc,
         a.n AS actual, f.submission_count AS flink
  FROM (SELECT form_id, date_trunc('hour', created_at AT TIME ZONE 'UTC') AS hour_utc, count(*) AS n
        FROM submissions GROUP BY 1, 2) a
  FULL JOIN form_hourly_counts f USING (form_id, hour_utc)
  WHERE a.n IS DISTINCT FROM f.submission_count"

wait_for_match() {
  for _ in $(seq 120); do
    if [ "$(db -Atc "SELECT count(*) FROM ($DIFF_SQL) d")" = 0 ]; then
      echo "MATCH: Flink's counts equal the submissions table for every form and hour."
      return
    fi
    sleep 1
  done
  echo "MISMATCH after 2 minutes:"; db -c "$DIFF_SQL"; return 1
}
