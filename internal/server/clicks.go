package server

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

func (s *Server) handleRecordHit(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if slug == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	referrer := r.Header.Get("Referer")
	if referrer == "" {
		referrer = r.URL.Query().Get("ref")
	}
	if referrer != "" {
		referrer = truncateStr(referrer, 500)
	}

	country := r.Header.Get("CDN-CountryCode")
	if country == "" {
		country = r.Header.Get("CF-IPCountry")
	}
	if country == "" {
		country = r.URL.Query().Get("cc")
	}

	ua := truncateStr(r.Header.Get("User-Agent"), 300)
	if ua == "" {
		ua = r.URL.Query().Get("ua")
	}

	ip := r.RemoteAddr
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		ip = strings.Split(fwd, ",")[0]
	}
	ip = strings.TrimSpace(ip)
	if idx := strings.LastIndex(ip, ":"); idx != -1 {
		ip = ip[:idx]
	}
	ipHash := fmt.Sprintf("%x", sha256.Sum256([]byte(ip+slug)))[:16]

	if err := s.db.RecordClick(slug, referrer, country, ua, ipHash); err != nil {
		s.log.Error("record click", "slug", slug, "err", err)
	}

	if s.events != nil {
		data := map[string]any{
			"slug": slug, "referrer": referrer, "country": country,
		}
		if link, err := s.db.GetLink(slug); err == nil && link != nil {
			data["target"] = link.Target
		}
		s.events.broadcast(event{Type: "click", Data: data})
	}

	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleClickStats(w http.ResponseWriter, r *http.Request, _ identity) {
	slug := r.PathValue("slug")
	summary, err := s.db.ClickSummaryForSlug(slug)
	if err != nil {
		s.log.Error("click stats", "slug", slug, "err", err)
		writeErr(w, http.StatusInternalServerError, "could not load click stats")
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleAllClickStats(w http.ResponseWriter, r *http.Request, _ identity) {
	summary, err := s.db.ClickSummaryForSlug("")
	if err != nil {
		s.log.Error("all click stats", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not load click stats")
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleRecentClicks(w http.ResponseWriter, r *http.Request, _ identity) {
	slug := r.URL.Query().Get("slug")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 50
	}
	clicks, err := s.db.RecentClicks(slug, limit)
	if err != nil {
		s.log.Error("recent clicks", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not load clicks")
		return
	}
	writeJSON(w, http.StatusOK, clicks)
}

func truncateStr(s string, max int) string {
	if len(s) > max {
		return s[:max]
	}
	return s
}
