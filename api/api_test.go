package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// These tests use a real Postgres, because the duplicate protection lives
// there. Run them with scripts/test.sh.
func newTestRouter(t *testing.T) http.Handler {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(context.Background(), "TRUNCATE submissions"); err != nil {
		t.Fatal(err)
	}
	return newRouter(&Store{pool: pool})
}

func send(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body, err)
	}
	return v
}

func submission(form, key string) string {
	return fmt.Sprintf(`{"form_id":%q,"idempotency_key":%q,"email":"user@example.com","data":{"name":"John"}}`, form, key)
}

func TestInvalidSubmissionsReturn400(t *testing.T) {
	h := newTestRouter(t)
	cases := map[string]string{
		"not JSON":            `{`,
		"missing form_id":     `{"idempotency_key":"k","email":"a@b.com"}`,
		"blank form_id":       `{"form_id":"  ","idempotency_key":"k","email":"a@b.com"}`,
		"missing key":         `{"form_id":"f","email":"a@b.com"}`,
		"missing email":       `{"form_id":"f","idempotency_key":"k"}`,
		"email without @":     `{"form_id":"f","idempotency_key":"k","email":"nope"}`,
		"email without dot":   `{"form_id":"f","idempotency_key":"k","email":"a@b"}`,
		"email with name":     `{"form_id":"f","idempotency_key":"k","email":"A <a@b.com>"}`,
		"data not an object":  `{"form_id":"f","idempotency_key":"k","email":"a@b.com","data":[1]}`,
		"unstorable NUL char": `{"form_id":"f","idempotency_key":"k","email":"a@b.com","data":{"x":"\u0000"}}`,
		"form_id too long":    submission(strings.Repeat("f", 256), "k"),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if rec := send(h, "POST", "/submissions", body); rec.Code != http.StatusBadRequest {
				t.Errorf("got %d %s, want 400", rec.Code, rec.Body)
			}
		})
	}
	if page := decode[submissionPage](t, send(h, "GET", "/forms/f/submissions", "")); page.Total != 0 {
		t.Errorf("invalid input stored %d rows, want 0", page.Total)
	}
}

func TestDuplicateReturnsExistingSubmission(t *testing.T) {
	h := newTestRouter(t)
	first := send(h, "POST", "/submissions", submission("contact", "abc"))
	second := send(h, "POST", "/submissions", submission("contact", "abc"))
	if first.Code != http.StatusCreated || second.Code != http.StatusOK {
		t.Fatalf("got %d then %d, want 201 then 200", first.Code, second.Code)
	}
	if first.Body.String() != second.Body.String() {
		t.Errorf("duplicate returned a different record:\n%s%s", first.Body, second.Body)
	}
}

func TestSimultaneousDuplicatesStoreOneRow(t *testing.T) {
	h := newTestRouter(t)
	const requests = 50
	codes := make([]int, requests)
	var wg sync.WaitGroup
	for i := range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = send(h, "POST", "/submissions", submission("race", "same-key")).Code
		}()
	}
	wg.Wait()

	count := map[int]int{}
	for _, code := range codes {
		count[code]++
	}
	if count[http.StatusCreated] != 1 || count[http.StatusOK] != requests-1 {
		t.Errorf("got status counts %v, want one 201 and the rest 200", count)
	}
	if page := decode[submissionPage](t, send(h, "GET", "/forms/race/submissions", "")); page.Total != 1 {
		t.Errorf("stored %d rows, want 1", page.Total)
	}
}

func TestPagination(t *testing.T) {
	h := newTestRouter(t)
	for i := range 25 {
		send(h, "POST", "/submissions", submission("contact", fmt.Sprint("key-", i)))
	}
	send(h, "POST", "/submissions", submission("other", "other-key"))

	seen := map[int64]bool{}
	for page, want := range map[int]int{1: 10, 2: 10, 3: 5, 4: 0} {
		got := decode[submissionPage](t, send(h, "GET", fmt.Sprintf("/forms/contact/submissions?page=%d", page), ""))
		if len(got.Submissions) != want || got.Total != 25 || got.TotalPages != 3 {
			t.Errorf("page %d: got %d items, total %d, pages %d", page, len(got.Submissions), got.Total, got.TotalPages)
		}
		for _, sub := range got.Submissions {
			seen[sub.ID] = true
		}
	}
	if len(seen) != 25 {
		t.Errorf("pages covered %d distinct submissions, want 25", len(seen))
	}
	if rec := send(h, "GET", "/forms/contact/submissions?page=0", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("page=0: got %d, want 400", rec.Code)
	}
}
