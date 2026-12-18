package server

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ParkWardRR/spola-oss/internal/bunny"
	"github.com/ParkWardRR/spola-oss/internal/config"
	"github.com/ParkWardRR/spola-oss/internal/db"
)

type Server struct {
	cfg       *config.Config
	db        *db.DB
	auth      *auth
	tailnet   *tailnetClient
	publisher *bunny.Publisher
	s3        *bunny.S3Signer
	assets    fs.FS
	log       *slog.Logger
	version   string
	startedAt time.Time
	events    *eventBus
	timing    *latencyTracker
	health    *linkHealth
}

type Options struct {
	Config  *config.Config
	DB      *db.DB
	Assets  fs.FS
	Version string
	Logger  *slog.Logger
}

func New(o Options) (*Server, error) {
	log := o.Logger
	if log == nil {
		log = slog.Default()
	}
	a, err := newAuth(AuthConfig{
		RPID:      o.Config.RPID,
		RPOrigins: o.Config.Origins,
		Admins:    o.Config.Admins,
		DataDir:   o.Config.StateDir,
		Logger:    log,
	})
	if err != nil {
		return nil, err
	}

	s := &Server{
		cfg:       o.Config,
		db:        o.DB,
		auth:      a,
		assets:    o.Assets,
		log:       log,
		version:   o.Version,
		startedAt: time.Now(),
		events:    newEventBus(),
		timing:    newLatencyTracker(),
		health:    newLinkHealth(),
	}
	if cfg := o.Config; cfg.BunnyStorageZone != "" && cfg.BunnyStoragePassword != "" {
		sc := bunny.NewStorageClient(cfg.BunnyStorageZone, cfg.BunnyStoragePassword, cfg.BunnyStorageRegion, log)
		var pc *bunny.PurgeClient
		if cfg.BunnyAPIKey != "" && cfg.BunnyPullZoneID > 0 {
			pc = bunny.NewPurgeClient(cfg.BunnyAPIKey, cfg.BunnyPullZoneID, log)
		}
		var linkDomain string
		if cfg.BunnyLinkURL != "" {
			if u, err := url.Parse(cfg.BunnyLinkURL); err == nil {
				linkDomain = u.Hostname()
			}
		}
		s.publisher = bunny.NewPublisher(sc, pc, cfg.BunnyLinkURL, linkDomain)
		log.Info("bunny publisher configured", "zone", cfg.BunnyStorageZone, "region", cfg.BunnyStorageRegion)
	}
	if cfg := o.Config; cfg.BunnyS3AccessKey != "" && cfg.BunnyS3SecretKey != "" && cfg.BunnyFilesStorageZone != "" {
		s.s3 = bunny.NewS3Signer(cfg.BunnyS3AccessKey, cfg.BunnyS3SecretKey, cfg.BunnyFilesStorageZone, cfg.BunnyStorageRegion)
		log.Info("S3 signer configured", "zone", cfg.BunnyFilesStorageZone, "region", cfg.BunnyStorageRegion)
	}
	if o.Config.TailnetPort != "" {
		s.tailnet = newTailnet(o.Config.TailscaleSocket, o.Config.TailnetPort, log)
	}
	return s, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintln(w, "ok")
	})

	if s.cfg.AppleTeamID != "" {
		aasa := fmt.Sprintf(`{"webcredentials":{"apps":["%s.%s"]}}`,
			s.cfg.AppleTeamID, s.cfg.AppleBundleID)
		mux.HandleFunc("GET /.well-known/apple-app-site-association", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "public, max-age=3600")
			fmt.Fprint(w, aasa)
		})
	}

	mux.HandleFunc("GET /api/v1/meta", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"version": s.version,
			"linkUrl": s.cfg.BunnyLinkURL,
		})
	})

	// Auth
	mux.HandleFunc("GET /api/v1/auth/me", func(w http.ResponseWriter, r *http.Request) {
		url := ""
		if s.tailnet != nil {
			url = s.tailnet.URL()
		}
		s.auth.handleMe(w, r, url)
	})
	mux.HandleFunc("POST /api/v1/auth/logout", s.auth.handleLogout)
	mux.HandleFunc("POST /api/v1/auth/passkey/register/begin", s.auth.handleRegisterBegin)
	mux.HandleFunc("POST /api/v1/auth/passkey/register/finish", s.auth.handleRegisterFinish)
	mux.HandleFunc("POST /api/v1/auth/passkey/login/begin", s.auth.handleLoginBegin)
	mux.HandleFunc("POST /api/v1/auth/passkey/login/finish", s.auth.handleLoginFinish)
	mux.HandleFunc("GET /api/v1/auth/passkeys", s.auth.require(s.auth.handlePasskeyList))
	mux.HandleFunc("POST /api/v1/auth/passkeys/delete", s.auth.require(s.auth.handlePasskeyDelete))

	// Links
	mux.HandleFunc("GET /api/v1/links", s.auth.require(s.handleListLinks))
	mux.HandleFunc("POST /api/v1/links", s.auth.require(s.handleCreateLink))
	mux.HandleFunc("GET /api/v1/links/{slug}", s.auth.require(s.handleGetLink))
	mux.HandleFunc("PUT /api/v1/links/{slug}", s.auth.require(s.handleUpdateLink))
	mux.HandleFunc("DELETE /api/v1/links/{slug}", s.auth.require(s.handleDeleteLink))
	mux.HandleFunc("GET /api/v1/links/{slug}/verify", s.auth.require(s.handleVerifyLink))

	// Monitoring
	mux.HandleFunc("GET /api/v1/stats", s.auth.require(s.handleStats))
	mux.HandleFunc("GET /api/v1/audit", s.auth.require(s.handleAudit))
	mux.HandleFunc("GET /api/v1/top-links", s.auth.require(s.handleTopLinks))

	// Click tracking (public — no auth, called by edge script)
	mux.HandleFunc("POST /api/v1/hit/{slug}", s.handleRecordHit)
	mux.HandleFunc("OPTIONS /api/v1/hit/{slug}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.WriteHeader(http.StatusNoContent)
	})

	// Click analytics (authenticated)
	mux.HandleFunc("GET /api/v1/clicks", s.auth.require(s.handleRecentClicks))
	mux.HandleFunc("GET /api/v1/clicks/summary", s.auth.require(s.handleAllClickStats))
	mux.HandleFunc("GET /api/v1/links/{slug}/clicks", s.auth.require(s.handleClickStats))

	// Live admin
	mux.HandleFunc("GET /api/v1/events", s.auth.require(s.events.handleSSE))
	mux.HandleFunc("GET /api/v1/timing", s.auth.require(s.handleTimingStats))
	mux.HandleFunc("GET /api/v1/health/links", s.auth.require(s.handleLinkHealthAll))
	mux.HandleFunc("GET /api/v1/health/links/{slug}", s.auth.require(s.handleLinkHealthOne))

	// Files
	mux.HandleFunc("GET /api/v1/files", s.auth.require(s.handleListFiles))
	mux.HandleFunc("GET /api/v1/files/{id}", s.auth.require(s.handleGetFile))
	mux.HandleFunc("POST /api/v1/uploads", s.auth.require(s.handleCreateUpload))
	mux.HandleFunc("POST /api/v1/uploads/{id}/complete", s.auth.require(s.handleCompleteUpload))
	mux.HandleFunc("POST /api/v1/files/{id}/revoke", s.auth.require(s.handleRevokeFile))
	mux.HandleFunc("DELETE /api/v1/files/{id}", s.auth.require(s.handleDeleteFile))

	s.registerTestRoutes(mux)

	// SPA
	mux.Handle("GET /", s.spa())

	return s.timing.wrap(mux)
}

func (s *Server) Run(ctx context.Context) {
	stop := make(chan struct{})
	go func() { <-ctx.Done(); close(stop) }()
	go s.auth.reap(stop)
	go s.health.run(ctx, s.db, s.events, s.log)

	if s.tailnet != nil {
		s.tailnet.Serve(ctx, s.Handler())
	} else {
		<-ctx.Done()
	}
}

func (s *Server) spa() http.Handler {
	fileServer := http.FileServer(http.FS(s.assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if f, err := s.assets.Open(p); err == nil {
			f.Close()
			if strings.HasPrefix(p, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(p, "api/") {
			writeErr(w, http.StatusNotFound, "no such endpoint")
			return
		}
		index, err := s.assets.Open("index.html")
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "the frontend is missing from this build")
			return
		}
		defer index.Close()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		if rs, ok := index.(io.ReadSeeker); ok {
			http.ServeContent(w, r, "index.html", time.Time{}, rs)
			return
		}
		if _, err := io.Copy(w, index); err != nil {
			s.log.Warn("serve index", "err", err)
		}
	})
}
