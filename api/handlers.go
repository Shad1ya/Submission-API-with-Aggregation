package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	pageSize     = 10
	maxPage      = 1_000_000
	maxBodyBytes = 1 << 20 // 1 MiB
)

type submissionPage struct {
	Submissions []Submission `json:"submissions"`
	Page        int          `json:"page"`
	PerPage     int          `json:"per_page"`
	Total       int          `json:"total"`
	TotalPages  int          `json:"total_pages"`
}

func newRouter(store *Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /submissions", createSubmission(store))
	mux.HandleFunc("GET /forms/{form_id}/submissions", listSubmissions(store))
	return mux
}

// createSubmission answers 201 for a new submission, 200 for a duplicate.
func createSubmission(store *Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req SubmissionRequest
		body := http.MaxBytesReader(w, r.Body, maxBodyBytes)
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "request body must be valid JSON, up to 1 MiB")
			return
		}
		if err := req.Validate(); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		sub, created, err := store.Create(r.Context(), req)
		if isBadInput(err) {
			writeError(w, http.StatusBadRequest, "submission contains characters that cannot be stored")
			return
		}
		if err != nil {
			internalError(w, err)
			return
		}
		if created {
			writeJSON(w, http.StatusCreated, sub)
			return
		}
		writeJSON(w, http.StatusOK, sub)
	}
}

func listSubmissions(store *Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page := 1
		if value := r.URL.Query().Get("page"); value != "" {
			var err error
			page, err = strconv.Atoi(value)
			if err != nil || page < 1 || page > maxPage {
				writeError(w, http.StatusBadRequest, "page must be a whole number, starting at 1")
				return
			}
		}

		subs, total, err := store.List(r.Context(), r.PathValue("form_id"), page)
		if err != nil {
			internalError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, submissionPage{
			Submissions: subs,
			Page:        page,
			PerPage:     pageSize,
			Total:       total,
			TotalPages:  (total + pageSize - 1) / pageSize,
		})
	}
}

// isBadInput reports whether Postgres rejected the values themselves (error
// class 22), for example text containing a \u0000 character.
func isBadInput(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && strings.HasPrefix(pgErr.Code, "22")
}

func internalError(w http.ResponseWriter, err error) {
	log.Printf("internal error: %v", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("write response: %v", err)
	}
}
