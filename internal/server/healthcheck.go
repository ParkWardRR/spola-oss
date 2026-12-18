package server

import (
	"context"
	"log/slog"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/ParkWardRR/spola-oss/internal/db"
)

type healthResult struct {
	Slug      string `json:"slug"`
	Target    string `json:"target"`
	Status    int    `json:"status"`
	Healthy   bool   `json:"healthy"`
	Latency   int64  `json:"latency"`
	CheckedAt string `json:"checkedAt"`
	Error     string `json:"error,omitempty"`
}

type linkHealth struct {
	mu      sync.RWMutex
	results map[string]*healthResult
}

func newLinkHealth() *linkHealth {
	return &linkHealth{results: make(map[string]*healthResult)}
}

func (lh *linkHealth) get(slug string) *healthResult {
	lh.mu.RLock()
	defer lh.mu.RUnlock()
	return lh.results[slug]
}

func (lh *linkHealth) all() []healthResult {
	lh.mu.RLock()
	defer lh.mu.RUnlock()
	out := make([]healthResult, 0, len(lh.results))
	for _, r := range lh.results {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out
}

func (lh *linkHealth) run(ctx context.Context, d *db.DB, bus *eventBus, log *slog.Logger) {
	lh.checkAll(ctx, d, bus, log)

	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			lh.checkAll(ctx, d, bus, log)
		}
	}
}

func (lh *linkHealth) checkAll(ctx context.Context, d *db.DB, bus *eventBus, log *slog.Logger) {
	links, err := d.ListLinks()
	if err != nil {
		log.Error("health check: list links", "err", err)
		return
	}

	sem := make(chan struct{}, 5)
	var wg sync.WaitGroup

	for _, link := range links {
		select {
		case <-ctx.Done():
			return
		default:
		}

		wg.Add(1)
		sem <- struct{}{}
		go func(slug, target string) {
			defer wg.Done()
			defer func() { <-sem }()

			result := lh.check(ctx, slug, target)

			lh.mu.Lock()
			lh.results[slug] = result
			lh.mu.Unlock()

			if bus != nil {
				bus.broadcast(event{Type: "health", Data: result})
			}
		}(link.Slug, link.Target)
	}

	wg.Wait()
	log.Info("health check complete", "links", len(links))
}

func (lh *linkHealth) check(ctx context.Context, slug, target string) *healthResult {
	result := &healthResult{
		Slug:      slug,
		Target:    target,
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
	}

	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodHead, target, nil)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	req.Header.Set("User-Agent", "spola-healthcheck/1.0")

	t0 := time.Now()
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	result.Latency = time.Since(t0).Milliseconds()

	if err != nil {
		result.Error = err.Error()
		return result
	}
	resp.Body.Close()

	result.Status = resp.StatusCode
	result.Healthy = resp.StatusCode >= 200 && resp.StatusCode < 400
	return result
}
