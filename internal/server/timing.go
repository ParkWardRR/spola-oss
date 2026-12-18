package server

import (
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type routeStats struct {
	Count int64   `json:"count"`
	P50   float64 `json:"p50"`
	P95   float64 `json:"p95"`
	P99   float64 `json:"p99"`
}

type ringBuffer struct {
	data []time.Duration
	pos  int
	full bool
}

func newRingBuffer(size int) *ringBuffer {
	return &ringBuffer{data: make([]time.Duration, size)}
}

func (rb *ringBuffer) add(d time.Duration) {
	rb.data[rb.pos] = d
	rb.pos++
	if rb.pos >= len(rb.data) {
		rb.pos = 0
		rb.full = true
	}
}

func (rb *ringBuffer) count() int {
	if rb.full {
		return len(rb.data)
	}
	return rb.pos
}

func (rb *ringBuffer) sorted() []time.Duration {
	n := rb.count()
	if n == 0 {
		return nil
	}
	out := make([]time.Duration, n)
	if rb.full {
		copy(out, rb.data)
	} else {
		copy(out, rb.data[:rb.pos])
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

type latencyTracker struct {
	mu      sync.Mutex
	buckets map[string]*ringBuffer
}

func newLatencyTracker() *latencyTracker {
	return &latencyTracker{buckets: make(map[string]*ringBuffer)}
}

func (lt *latencyTracker) record(route string, d time.Duration) {
	lt.mu.Lock()
	rb, ok := lt.buckets[route]
	if !ok {
		rb = newRingBuffer(1000)
		lt.buckets[route] = rb
	}
	rb.add(d)
	lt.mu.Unlock()
}

func percentile(sorted []time.Duration, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	idx := int(float64(n-1) * p)
	if idx >= n {
		idx = n - 1
	}
	return float64(sorted[idx].Microseconds()) / 1000.0
}

func (lt *latencyTracker) stats() map[string]routeStats {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	out := make(map[string]routeStats, len(lt.buckets))
	for route, rb := range lt.buckets {
		s := rb.sorted()
		if len(s) == 0 {
			continue
		}
		out[route] = routeStats{
			Count: int64(len(s)),
			P50:   percentile(s, 0.50),
			P95:   percentile(s, 0.95),
			P99:   percentile(s, 0.99),
		}
	}
	return out
}

func (lt *latencyTracker) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v1/") || r.URL.Path == "/api/v1/events" {
			next.ServeHTTP(w, r)
			return
		}
		t0 := time.Now()
		next.ServeHTTP(w, r)
		route := r.Method + " " + r.URL.Path
		lt.record(route, time.Since(t0))
	})
}
