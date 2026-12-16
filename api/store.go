package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Submission is one stored form submission.
type Submission struct {
	ID             int64           `json:"id"`
	FormID         string          `json:"form_id"`
	IdempotencyKey string          `json:"idempotency_key"`
	Email          string          `json:"email"`
	Data           json.RawMessage `json:"data"`
	CreatedAt      time.Time       `json:"created_at"`
}

const submissionColumns = "id, form_id, idempotency_key, email, data, created_at"

// Store reads and writes submissions in Postgres.
type Store struct {
	pool *pgxpool.Pool
}

// Create saves a submission. If the idempotency key was used before, it
// returns the existing submission and created=false.
func (s *Store) Create(ctx context.Context, req SubmissionRequest) (sub Submission, created bool, err error) {
	// The database decides who wins, in one atomic statement. Checking with a
	// SELECT first would leave a gap where two requests could both insert.
	rows, _ := s.pool.Query(ctx, `
		INSERT INTO submissions (form_id, idempotency_key, email, data)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING `+submissionColumns,
		req.FormID, req.IdempotencyKey, req.Email, req.Data)
	sub, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Submission])
	if err == nil {
		return sub, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Submission{}, false, err
	}

	// Nothing was inserted, so the key already exists: return that row.
	rows, _ = s.pool.Query(ctx,
		`SELECT `+submissionColumns+` FROM submissions WHERE idempotency_key = $1`,
		req.IdempotencyKey)
	sub, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Submission])
	return sub, false, err
}

// List returns one page of a form's submissions, newest first, and the total.
func (s *Store) List(ctx context.Context, formID string, page int) ([]Submission, int, error) {
	var total int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM submissions WHERE form_id = $1`, formID).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	rows, _ := s.pool.Query(ctx, `
		SELECT `+submissionColumns+` FROM submissions
		WHERE form_id = $1
		ORDER BY id DESC
		LIMIT $2 OFFSET $3`,
		formID, pageSize, (page-1)*pageSize)
	subs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Submission])
	return subs, total, err
}
