package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/mail"
	"strings"
)

// maxFieldLength keeps text fields within what a Postgres index can hold.
const maxFieldLength = 255

// SubmissionRequest is the JSON body of POST /submissions.
type SubmissionRequest struct {
	FormID         string          `json:"form_id"`
	IdempotencyKey string          `json:"idempotency_key"`
	Email          string          `json:"email"`
	Data           json.RawMessage `json:"data"`
}

// Validate returns the first problem found. Missing data becomes {}.
func (r *SubmissionRequest) Validate() error {
	if strings.TrimSpace(r.FormID) == "" {
		return errors.New("form_id is required")
	}
	if strings.TrimSpace(r.IdempotencyKey) == "" {
		return errors.New("idempotency_key is required")
	}
	if len(r.FormID) > maxFieldLength || len(r.IdempotencyKey) > maxFieldLength {
		return errors.New("form_id and idempotency_key must be at most 255 bytes")
	}
	if !validEmail(r.Email) {
		return errors.New("email is invalid")
	}
	if len(r.Data) == 0 || bytes.Equal(r.Data, []byte("null")) {
		r.Data = json.RawMessage("{}")
	}
	if r.Data[0] != '{' {
		return errors.New("data must be a JSON object")
	}
	return nil
}

// validEmail accepts a plain address with a dot in the domain. ParseAddress
// also accepts "John <john@example.com>", so the result must equal the input.
func validEmail(email string) bool {
	if len(email) > maxFieldLength {
		return false
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return false
	}
	domain := email[strings.LastIndex(email, "@")+1:]
	return strings.Contains(domain, ".")
}
