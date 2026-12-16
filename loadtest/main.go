// Command loadtest sends a mix of unique and duplicate submissions to the API
// and reports what the API said about each one.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"slices"
	"sync"
	"time"
)

type result struct {
	key     int
	id      int64
	status  int
	latency time.Duration
	err     error
}

func main() {
	url := flag.String("url", "http://api:8090/submissions", "endpoint to test")
	unique := flag.Int("unique", 80_000, "number of unique submissions")
	duplicates := flag.Int("duplicates", 20_000, "number of repeated submissions (at most -unique)")
	workers := flag.Int("workers", 100, "number of simultaneous connections")
	forms := flag.Int("forms", 5, "number of forms to spread submissions over")
	runID := flag.String("run-id", fmt.Sprint("run-", time.Now().Unix()), "prefix for the idempotency keys")
	flag.Parse()
	if *unique < 1 || *duplicates < 0 || *duplicates > *unique || *workers < 1 || *forms < 1 {
		log.Fatal("invalid flags: need unique >= duplicates >= 0, and at least one worker and form")
	}

	// Each number is an idempotency key. The first `duplicates` keys appear
	// twice. Shuffling mixes repeats among the originals.
	total := *unique + *duplicates
	keys := make([]int, total)
	for i := range keys {
		keys[i] = i % *unique
	}
	rand.Shuffle(total, func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })

	client := &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{MaxIdleConnsPerHost: *workers},
	}
	jobs := make(chan int)
	results := make([]result, total)

	start := time.Now()
	var wg sync.WaitGroup
	for range *workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i] = submit(client, *url, *runID, keys[i], *forms)
			}
		}()
	}
	for i := range total {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	if !report(results, *unique, *duplicates, time.Since(start)) {
		os.Exit(1)
	}
}

func submit(client *http.Client, url, runID string, key, forms int) result {
	body, err := json.Marshal(map[string]any{
		"form_id":         fmt.Sprintf("form-%d", key%forms+1),
		"idempotency_key": fmt.Sprintf("%s-%d", runID, key),
		"email":           fmt.Sprintf("user%d@example.com", key),
		"data":            map[string]string{"name": "John", "message": "Hello"},
	})
	if err != nil {
		return result{key: key, err: err}
	}

	start := time.Now()
	resp, err := client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return result{key: key, err: err}
	}
	defer resp.Body.Close()
	reply, err := io.ReadAll(resp.Body)
	if err != nil {
		return result{key: key, err: err}
	}
	var stored struct{ ID int64 }
	if err := json.Unmarshal(reply, &stored); err != nil {
		return result{key: key, err: err}
	}
	return result{key: key, id: stored.ID, status: resp.StatusCode, latency: time.Since(start)}
}

// report prints the summary and returns whether the run matched expectations.
func report(results []result, unique, duplicates int, elapsed time.Duration) bool {
	var created, rejected, failed, mismatched int
	idForKey := map[int]int64{}
	var latencies []time.Duration
	for _, r := range results {
		switch {
		case r.err == nil && r.status == http.StatusCreated:
			created++
		case r.err == nil && r.status == http.StatusOK:
			rejected++
		default:
			if failed++; failed <= 3 {
				log.Printf("sample error: status=%d err=%v", r.status, r.err)
			}
			continue
		}
		latencies = append(latencies, r.latency)
		// Both replies for one key must point to the same stored record.
		if id, seen := idForKey[r.key]; seen && id != r.id {
			mismatched++
		}
		idForKey[r.key] = r.id
	}
	slices.Sort(latencies)
	percentile := func(p int) time.Duration {
		if len(latencies) == 0 {
			return 0
		}
		return latencies[(len(latencies)-1)*p/100].Round(10 * time.Microsecond)
	}

	fmt.Printf("Requests sent:                 %d\n", len(results))
	fmt.Printf("Stored (201):                  %d (expected %d)\n", created, unique)
	fmt.Printf("Duplicates rejected (200):     %d (expected %d)\n", rejected, duplicates)
	fmt.Printf("Duplicates with wrong record:  %d\n", mismatched)
	fmt.Printf("Errors:                        %d\n", failed)
	fmt.Printf("Duration:                      %s\n", elapsed.Round(time.Millisecond))
	fmt.Printf("Throughput:                    %.0f requests/sec\n", float64(len(results))/elapsed.Seconds())
	fmt.Printf("Latency p50 / p95 / p99:       %s / %s / %s\n", percentile(50), percentile(95), percentile(99))
	return created == unique && rejected == duplicates && failed == 0 && mismatched == 0
}
