package server

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ParkWardRR/spola-oss/internal/bunny"
	"github.com/ParkWardRR/spola-oss/internal/slug"
)

func (s *Server) handleListLinks(w http.ResponseWriter, r *http.Request, _ identity) {
	links, err := s.db.ListLinks()
	if err != nil {
		s.log.Error("list links", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not list links")
		return
	}
	writeJSON(w, http.StatusOK, links)
}

func (s *Server) handleGetLink(w http.ResponseWriter, r *http.Request, _ identity) {
	link, err := s.db.GetLink(r.PathValue("slug"))
	if err != nil {
		s.log.Error("get link", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not read link")
		return
	}
	if link == nil {
		writeErr(w, http.StatusNotFound, "no link with that slug")
		return
	}
	writeJSON(w, http.StatusOK, link)
}

func (s *Server) handleCreateLink(w http.ResponseWriter, r *http.Request, who identity) {
	var body struct {
		Slug      string  `json:"slug"`
		Target    string  `json:"target"`
		Status    int     `json:"status"`
		ExpiresAt *string `json:"expiresAt"`
		SlugStyle string  `json:"slugStyle"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "could not read the request")
		return
	}
	body.Target = strings.TrimSpace(body.Target)
	if body.Target == "" {
		writeErr(w, http.StatusBadRequest, "target is required")
		return
	}
	if body.Status == 0 {
		body.Status = 302
	}
	if body.Status != 301 && body.Status != 302 {
		writeErr(w, http.StatusBadRequest, "status must be 301 or 302")
		return
	}

	if body.ExpiresAt != nil {
		exp := strings.TrimSpace(*body.ExpiresAt)
		if exp == "" {
			body.ExpiresAt = nil
		} else {
			if _, err := time.Parse(time.RFC3339, exp); err != nil {
				if _, err2 := time.Parse("2006-01-02T15:04", exp); err2 != nil {
					writeErr(w, http.StatusBadRequest, "expiresAt must be RFC3339 or datetime-local format")
					return
				}
				full := exp + ":00Z"
				body.ExpiresAt = &full
			}
		}
	}

	theSlug := strings.TrimSpace(body.Slug)
	if theSlug == "" {
		style := body.SlugStyle
		if style == "" {
			style = "words"
		}
		var candidates []string
		switch style {
		case "short":
			candidates = slug.GenerateShortN(5)
		case "nano":
			candidates = slug.GenerateNanoN(5)
		default:
			candidates = slug.GenerateN(5)
		}
		for _, c := range candidates {
			exists, err := s.db.SlugExists(c)
			if err != nil {
				s.log.Error("check slug", "err", err)
				writeErr(w, http.StatusInternalServerError, "could not check slug availability")
				return
			}
			if !exists {
				theSlug = c
				break
			}
		}
		if theSlug == "" {
			writeErr(w, http.StatusConflict, "could not generate a unique slug after 5 attempts")
			return
		}
	} else {
		exists, err := s.db.SlugExists(theSlug)
		if err != nil {
			s.log.Error("check slug", "err", err)
			writeErr(w, http.StatusInternalServerError, "could not check slug availability")
			return
		}
		if exists {
			writeErr(w, http.StatusConflict, "that slug is already taken")
			return
		}
	}

	link, err := s.db.CreateLink(theSlug, body.Target, body.Status, body.ExpiresAt)
	if err != nil {
		s.log.Error("create link", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not create link")
		return
	}

	s.db.Audit(who.User, "link.create", theSlug, map[string]string{"target": body.Target})
	s.publishLink(theSlug)

	writeJSON(w, http.StatusCreated, link)
}

func (s *Server) handleUpdateLink(w http.ResponseWriter, r *http.Request, who identity) {
	theSlug := r.PathValue("slug")
	var body struct {
		Target    string  `json:"target"`
		Status    int     `json:"status"`
		ExpiresAt *string `json:"expiresAt"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "could not read the request")
		return
	}
	body.Target = strings.TrimSpace(body.Target)
	if body.Target == "" {
		writeErr(w, http.StatusBadRequest, "target is required")
		return
	}
	if body.Status == 0 {
		body.Status = 302
	}
	if body.Status != 301 && body.Status != 302 {
		writeErr(w, http.StatusBadRequest, "status must be 301 or 302")
		return
	}

	if body.ExpiresAt != nil {
		exp := strings.TrimSpace(*body.ExpiresAt)
		if exp == "" {
			body.ExpiresAt = nil
		} else {
			if _, err := time.Parse(time.RFC3339, exp); err != nil {
				if _, err2 := time.Parse("2006-01-02T15:04", exp); err2 != nil {
					writeErr(w, http.StatusBadRequest, "expiresAt must be RFC3339 or datetime-local format")
					return
				}
				full := exp + ":00Z"
				body.ExpiresAt = &full
			}
		}
	}

	link, err := s.db.UpdateLink(theSlug, body.Target, body.Status, body.ExpiresAt)
	if err != nil {
		s.log.Error("update link", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not update link")
		return
	}
	if link == nil {
		writeErr(w, http.StatusNotFound, "no link with that slug")
		return
	}

	s.db.Audit(who.User, "link.update", theSlug, map[string]string{"target": body.Target})
	s.publishLink(theSlug)

	writeJSON(w, http.StatusOK, link)
}

func (s *Server) handleDeleteLink(w http.ResponseWriter, r *http.Request, who identity) {
	theSlug := r.PathValue("slug")
	deleted, err := s.db.DeleteLink(theSlug)
	if err != nil {
		s.log.Error("delete link", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not delete link")
		return
	}
	if !deleted {
		writeErr(w, http.StatusNotFound, "no link with that slug")
		return
	}

	s.db.Audit(who.User, "link.delete", theSlug, nil)
	s.unpublishLink(theSlug)

	writeJSON(w, http.StatusOK, map[string]string{"ok": "deleted"})
}

func (s *Server) publishLink(theSlug string) {
	if s.publisher == nil {
		return
	}
	link, err := s.db.GetLink(theSlug)
	if err != nil || link == nil {
		s.log.Warn("publish: could not read link back", "slug", theSlug, "err", err)
		return
	}
	var expiresAt string
	if link.ExpiresAt != nil {
		expiresAt = *link.ExpiresAt
	}
	rec := bunny.LinkRecord{
		Type:      "link",
		Target:    link.Target,
		Status:    link.Status,
		Slug:      link.Slug,
		CreatedAt: parseTime(link.CreatedAt),
		UpdatedAt: parseTime(link.UpdatedAt),
		ExpiresAt: expiresAt,
	}
	if err := s.publisher.PublishLink(rec); err != nil {
		s.log.Error("publish link to bunny", "slug", theSlug, "err", err)
	}
}

func (s *Server) unpublishLink(theSlug string) {
	if s.publisher == nil {
		return
	}
	if err := s.publisher.UnpublishLink(theSlug); err != nil {
		s.log.Error("unpublish link from bunny", "slug", theSlug, "err", err)
	}
}

func (s *Server) handleVerifyLink(w http.ResponseWriter, r *http.Request, _ identity) {
	theSlug := r.PathValue("slug")
	link, err := s.db.GetLink(theSlug)
	if err != nil || link == nil {
		writeErr(w, http.StatusNotFound, "no link with that slug")
		return
	}

	type check struct {
		Name    string `json:"name"`
		Status  string `json:"status"`
		Detail  string `json:"detail"`
		Elapsed int64  `json:"elapsed"`
	}
	var checks []check

	run := func(name string, fn func() (string, error)) {
		t0 := time.Now()
		detail, err := fn()
		ms := time.Since(t0).Milliseconds()
		if err != nil {
			checks = append(checks, check{Name: name, Status: "fail", Detail: err.Error(), Elapsed: ms})
		} else {
			checks = append(checks, check{Name: name, Status: "pass", Detail: detail, Elapsed: ms})
		}
	}

	// 1. Storage object exists
	if s.publisher != nil {
		run("Storage object written", func() (string, error) {
			size, _, err := s.publisher.Storage.HeadObject("_links/" + theSlug + ".json")
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d bytes", size), nil
		})
	} else {
		checks = append(checks, check{Name: "Storage object written", Status: "skip", Detail: "Bunny not configured"})
	}

	// 2-4. Edge checks (only if we have a link URL)
	linkURL := s.cfg.BunnyLinkURL
	if linkURL != "" {
		client := &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}

		// 2. Edge script responds
		run("Edge script responds", func() (string, error) {
			resp, err := client.Get(linkURL + "/" + theSlug)
			if err != nil {
				return "", err
			}
			resp.Body.Close()
			served := resp.Header.Get("X-Served-By")
			if served == "" {
				return "", fmt.Errorf("missing X-Served-By header (HTTP %d)", resp.StatusCode)
			}
			return served, nil
		})

		// 3. Redirect target matches
		run("Redirect target correct", func() (string, error) {
			resp, err := client.Get(linkURL + "/" + theSlug)
			if err != nil {
				return "", err
			}
			resp.Body.Close()
			loc := resp.Header.Get("Location")
			if loc == "" {
				return "", fmt.Errorf("no Location header (HTTP %d)", resp.StatusCode)
			}
			if loc != link.Target {
				return "", fmt.Errorf("got %s, expected %s", loc, link.Target)
			}
			return fmt.Sprintf("%d -> %s", resp.StatusCode, loc), nil
		})

		// 4. CDN cache status
		run("CDN cache populated", func() (string, error) {
			resp, err := client.Get(linkURL + "/" + theSlug)
			if err != nil {
				return "", err
			}
			resp.Body.Close()
			cs := resp.Header.Get("CDN-Cache")
			if cs == "" {
				cs = resp.Header.Get("cdn-cache")
			}
			if cs == "" {
				return "no cache header", nil
			}
			return cs, nil
		})
	} else {
		for _, name := range []string{"Edge script responds", "Redirect target correct", "CDN cache populated"} {
			checks = append(checks, check{Name: name, Status: "skip", Detail: "BUNNY_LINK_URL not set"})
		}
	}

	writeJSON(w, http.StatusOK, checks)
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}
