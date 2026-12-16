#!/bin/sh
# Separate database for the Go tests, so they never affect the live counts.
set -e
createdb -U "$POSTGRES_USER" submissions_test
psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d submissions_test -f /docker-entrypoint-initdb.d/1-init.sql
