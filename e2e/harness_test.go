//go:build testing

package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ParkWardRR/spola-oss/internal/config"
	"github.com/ParkWardRR/spola-oss/internal/db"
	"github.com/ParkWardRR/spola-oss/internal/server"
	pw "github.com/mxschmitt/playwright-go"
)

type testEnv struct {
	URL      string
	StateDir string
	cancel   context.CancelFunc
	pwInst   *pw.Playwright
	browser  pw.Browser
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dir := t.TempDir()

	database, err := db.New(dir)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { database.Close() })

	assetsDir := filepath.Join("..", "web", "dist")
	assets := os.DirFS(assetsDir)
	if _, err := fs.Stat(assets, "index.html"); err != nil {
		t.Skipf("frontend not built (run 'make web' first): %v", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()

	cfg := &config.Config{
		Listen:       addr,
		StateDir:     dir,
		RPID:         "localhost",
		Origins:      []string{fmt.Sprintf("http://%s", addr)},
		BunnyLinkURL: "https://ohto.nl",
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	srv, err := server.New(server.Options{
		Config:  cfg,
		DB:      database,
		Assets:  assets,
		Version: "test",
		Logger:  log,
	})
	if err != nil {
		t.Fatalf("create server: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	go srv.Run(ctx)

	httpSrv := &http.Server{Handler: srv.Handler()}
	go httpSrv.Serve(ln)
	t.Cleanup(func() {
		cancel()
		httpSrv.Close()
	})

	url := fmt.Sprintf("http://%s", addr)
	waitForReady(t, url)

	pwInst, err := pw.Run()
	if err != nil {
		t.Fatalf("start playwright: %v", err)
	}
	t.Cleanup(func() { pwInst.Stop() })

	browser, err := pwInst.Chromium.Launch(pw.BrowserTypeLaunchOptions{
		Headless: pw.Bool(true),
	})
	if err != nil {
		t.Fatalf("launch browser: %v", err)
	}
	t.Cleanup(func() { browser.Close() })

	return &testEnv{
		URL:      url,
		StateDir: dir,
		cancel:   cancel,
		pwInst:   pwInst,
		browser:  browser,
	}
}

func waitForReady(t *testing.T, url string) {
	t.Helper()
	client := &http.Client{Timeout: 2 * time.Second}
	for i := 0; i < 40; i++ {
		resp, err := client.Get(url + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("server did not become ready")
}

func (e *testEnv) readSetupCode(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(e.StateDir, "setup-code"))
	if err != nil {
		t.Fatalf("read setup code: %v", err)
	}
	return strings.TrimSpace(string(raw))
}

func (e *testEnv) authenticatedPage(t *testing.T) pw.Page {
	t.Helper()
	code := e.readSetupCode(t)

	body, _ := json.Marshal(map[string]string{"setupCode": code})
	resp, err := http.Post(e.URL+"/api/v1/auth/test-login", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("test-login request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("test-login status: %d", resp.StatusCode)
	}

	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "spola_session" {
			cookie = c
			break
		}
	}
	if cookie == nil {
		t.Fatal("no session cookie in test-login response")
	}

	ctx, err := e.browser.NewContext()
	if err != nil {
		t.Fatalf("new context: %v", err)
	}
	t.Cleanup(func() { ctx.Close() })

	if err := ctx.AddCookies([]pw.OptionalCookie{{
		Name:  cookie.Name,
		Value: cookie.Value,
		URL:   pw.String(e.URL),
	}}); err != nil {
		t.Fatalf("add cookie: %v", err)
	}

	page, err := ctx.NewPage()
	if err != nil {
		t.Fatalf("new page: %v", err)
	}
	return page
}
