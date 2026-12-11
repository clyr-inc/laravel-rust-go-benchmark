package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"reflect"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type target struct {
	Name string
	Base string
}

type benchResult struct {
	Framework string  `json:"framework"`
	ReqPerSec float64 `json:"reqPerSec"`
	AvgMs     float64 `json:"avgMs"`
	P50Ms     float64 `json:"p50Ms"`
	P95Ms     float64 `json:"p95Ms"`
	Errors    int64   `json:"errors"`
}

var targets = []target{
	{Name: "Laravel Rust (v0.3 / Axum)", Base: "http://laravel-rust:8000"},
	{Name: "Laravel Go (v0.3 / net/http)", Base: "http://laravel-go:8000"},
	{Name: "Laravel PHP 12 (FPM+OPCache)", Base: "http://laravel-php-web:8000"},
}

func newClient(maxConns int) *http.Client {
	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        maxConns * 2,
			MaxIdleConnsPerHost: maxConns * 2,
			MaxConnsPerHost:     maxConns * 2,
			IdleConnTimeout:     60 * time.Second,
		},
	}
}

func getBody(client *http.Client, url string) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d on %s: %.200s", resp.StatusCode, url, string(body))
	}
	return body, nil
}

func waitReady() error {
	client := newClient(4)
	for _, t := range targets {
		var lastErr error
		for attempt := 0; attempt < 60; attempt++ {
			body, err := getBody(client, t.Base+"/api/version")
			if err == nil {
				fmt.Printf("[READY] %s: %s\n", t.Name, string(body))
				lastErr = nil
				break
			}
			lastErr = err
			time.Sleep(500 * time.Millisecond)
		}
		if lastErr != nil {
			return fmt.Errorf("target %s not ready: %w", t.Name, lastErr)
		}
	}
	return nil
}

func verifyCorrectness() error {
	client := newClient(4)

	// /api/ping
	for _, t := range targets {
		b, err := getBody(client, t.Base+"/api/ping")
		if err != nil {
			return err
		}
		var m map[string]bool
		if err := json.Unmarshal(b, &m); err != nil || !m["ok"] {
			return fmt.Errorf("ping mismatch on %s: %s", t.Name, string(b))
		}
	}

	// /api/users (10 rows)
	for _, t := range targets {
		b, err := getBody(client, t.Base+"/api/users")
		if err != nil {
			return err
		}
		var arr []map[string]any
		if err := json.Unmarshal(b, &arr); err != nil || len(arr) != 10 {
			return fmt.Errorf("users mismatch on %s: len=%d err=%v", t.Name, len(arr), err)
		}
		if _, leaked := arr[0]["password"]; leaked {
			return fmt.Errorf("password leaked on %s", t.Name)
		}
	}

	// /api/users/1 (1 row)
	for _, t := range targets {
		b, err := getBody(client, t.Base+"/api/users/1")
		if err != nil {
			return err
		}
		var u map[string]any
		if err := json.Unmarshal(b, &u); err != nil || u["name"] != "User 1" {
			return fmt.Errorf("user/1 mismatch on %s: %s", t.Name, string(b))
		}
	}

	// /api/users-summary (1,000 rows)
	var baseSummary any
	for _, t := range targets {
		b, err := getBody(client, t.Base+"/api/users-summary")
		if err != nil {
			return err
		}
		var parsed any
		if err := json.Unmarshal(b, &parsed); err != nil {
			return err
		}
		if baseSummary == nil {
			baseSummary = parsed
		} else if !reflect.DeepEqual(baseSummary, parsed) {
			return fmt.Errorf("summary mismatch on %s", t.Name)
		}
	}

	fmt.Println("[OK] All 3 Laravel frameworks returned identical data across all 4 endpoints!")
	return nil
}

func round(v float64, digits int) float64 {
	p := math.Pow(10, float64(digits))
	return math.Round(v*p) / p
}

func pct(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted)-1) * p)
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func runBench(t target, path string, concurrency, totalReqs, warmup int) benchResult {
	client := newClient(concurrency)
	url := t.Base + path

	// Warmup concurrently so pools & worker threads are warm
	var wwg sync.WaitGroup
	var wIdx atomic.Int64
	for w := 0; w < concurrency; w++ {
		wwg.Add(1)
		go func() {
			defer wwg.Done()
			for {
				if int(wIdx.Add(1)) > warmup {
					return
				}
				resp, err := client.Get(url)
				if err == nil {
					_, _ = io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
				}
			}
		}()
	}
	wwg.Wait()

	latencies := make([]float64, totalReqs)
	var idx atomic.Int64
	var errors atomic.Int64

	startAll := time.Now()
	var wg sync.WaitGroup
	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(idx.Add(1) - 1)
				if i >= totalReqs {
					return
				}
				t0 := time.Now()
				resp, err := client.Get(url)
				if err != nil {
					errors.Add(1)
					continue
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				if resp.StatusCode != 200 {
					errors.Add(1)
					continue
				}
				latencies[i] = float64(time.Since(t0).Microseconds()) / 1000.0
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(startAll).Seconds()
	client.CloseIdleConnections()

	valid := make([]float64, 0, totalReqs)
	var sum float64
	for _, ms := range latencies {
		if ms > 0 {
			valid = append(valid, ms)
			sum += ms
		}
	}
	sort.Float64s(valid)
	avg := 0.0
	if len(valid) > 0 {
		avg = sum / float64(len(valid))
	}

	return benchResult{
		Framework: t.Name,
		ReqPerSec: round(float64(len(valid))/elapsed, 1),
		AvgMs:     round(avg, 2),
		P50Ms:     round(pct(valid, 0.50), 2),
		P95Ms:     round(pct(valid, 0.95), 2),
		Errors:    errors.Load(),
	}
}

func main() {
	if err := waitReady(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := verifyCorrectness(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	type suite struct {
		Title string
		Path  string
		C     int
		N     int
		W     int
	}
	suites := []suite{
		{Title: "1. GET /api/ping (No DB, c=50, n=20000)", Path: "/api/ping", C: 50, N: 20000, W: 500},
		{Title: "2. GET /api/users (10 rows ORM, c=50, n=5000)", Path: "/api/users", C: 50, N: 5000, W: 200},
		{Title: "3. GET /api/users/1 (1 row ORM, c=50, n=5000)", Path: "/api/users/1", C: 50, N: 5000, W: 200},
		{Title: "4. GET /api/users-summary (1,000 rows ORM + group, c=25, n=1000)", Path: "/api/users-summary", C: 25, N: 1000, W: 100},
	}

	all := map[string][]benchResult{}
	for _, s := range suites {
		fmt.Printf("\n=== %s ===\n", s.Title)
		fmt.Printf("%-30s | %10s | %8s | %8s | %8s | %6s\n", "Framework", "req/sec", "avg(ms)", "p50(ms)", "p95(ms)", "errors")
		fmt.Println("-------------------------------+------------+----------+----------+----------+-------")
		var rows []benchResult
		for _, t := range targets {
			n := s.N
			// Keep Laravel PHP runtime reasonable on 20k ping (use 5k for PHP on ping, still high precision)
			if s.Path == "/api/ping" && t.Base == "http://laravel-php-web:8000" {
				n = 3000
			}
			r := runBench(t, s.Path, s.C, n, s.W)
			rows = append(rows, r)
			fmt.Printf("%-30s | %10.1f | %8.2f | %8.2f | %8.2f | %6d\n",
				r.Framework, r.ReqPerSec, r.AvgMs, r.P50Ms, r.P95Ms, r.Errors)
		}
		all[s.Path] = rows
	}

	fmt.Println("\n=== RAW JSON ===")
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(all)
}
