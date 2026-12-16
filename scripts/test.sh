#!/usr/bin/env bash
# Run the Go tests against a separate test database.
source "$(dirname "$0")/common.sh"
docker compose up -d --wait postgres
docker run --rm --network submissions-demo_default \
  -v "$PWD/api:/src:ro" -v submissions-demo-go-cache:/go -w /src \
  -e TEST_DATABASE_URL=postgres://app:app@postgres:5432/submissions_test \
  golang:1.25-alpine sh -c 'go vet ./... && go test -count=1 -v ./...'
