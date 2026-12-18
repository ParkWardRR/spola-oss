package server

import (
	"net/http"
	"os"
	"runtime"
	"strconv"
	"time"
)

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request, _ identity) {
	stats, err := s.db.Stats()
	if err != nil {
		s.log.Error("stats", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not compute stats")
		return
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	hostname, _ := os.Hostname()

	writeJSON(w, http.StatusOK, map[string]any{
		"links":        stats.Links,
		"files":        stats.Files,
		"totalHits":    stats.TotalHits,
		"storageUsed":  stats.StorageUsed,
		"liveFiles":    stats.LiveFiles,
		"revokedFiles": stats.RevokedFiles,
		"dbSizeBytes":  stats.DBSizeBytes,
		"uptime":       int64(time.Since(s.startedAt).Seconds()),
		"startedAt":    s.startedAt.UTC().Format(time.RFC3339),
		"goVersion":    runtime.Version(),
		"goOS":         runtime.GOOS,
		"goArch":       runtime.GOARCH,
		"goroutines":   runtime.NumGoroutine(),
		"memAlloc":     mem.Alloc,
		"memSys":       mem.Sys,
		"hostname":     hostname,
		"version":      s.version,
		"bunny":        s.publisher != nil,
		"s3":           s.s3 != nil,
		"tailnet":      s.tailnet != nil,
		"numCPU":       runtime.NumCPU(),
		"gcPauses":     mem.PauseTotalNs / 1e6,
		"gcRuns":       mem.NumGC,
		"heapObjects":  mem.HeapObjects,
		"stackInUse":   mem.StackInuse,
		"sseClients":   s.events.clientCount(),
	})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request, _ identity) {
	limit := 50
	if q := r.URL.Query().Get("limit"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 {
			limit = n
		}
	}
	entries, err := s.db.ListAudit(limit)
	if err != nil {
		s.log.Error("audit", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not list audit entries")
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

func (s *Server) handleTimingStats(w http.ResponseWriter, r *http.Request, _ identity) {
	writeJSON(w, http.StatusOK, s.timing.stats())
}

func (s *Server) handleLinkHealthAll(w http.ResponseWriter, r *http.Request, _ identity) {
	writeJSON(w, http.StatusOK, s.health.all())
}

func (s *Server) handleLinkHealthOne(w http.ResponseWriter, r *http.Request, _ identity) {
	slug := r.PathValue("slug")
	result := s.health.get(slug)
	if result == nil {
		writeErr(w, http.StatusNotFound, "no health check for that slug")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleTopLinks(w http.ResponseWriter, r *http.Request, _ identity) {
	limit := 10
	if q := r.URL.Query().Get("limit"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 {
			limit = n
		}
	}
	top, err := s.db.TopLinks(limit)
	if err != nil {
		s.log.Error("top links", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not list top links")
		return
	}
	writeJSON(w, http.StatusOK, top)
}
