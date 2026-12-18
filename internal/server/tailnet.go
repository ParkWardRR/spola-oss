package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type ctxKey int

const (
	tailnetKey ctxKey = iota + 1
	tailnetUserKey
)

type tailnetClient struct {
	http *http.Client
	port string
	url  string
	log  *slog.Logger
}

func newTailnet(socket, port string, log *slog.Logger) *tailnetClient {
	return &tailnetClient{
		http: &http.Client{
			Timeout: 3 * time.Second,
			Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socket)
			}},
		},
		port: port,
		log:  log,
	}
}

func (t *tailnetClient) whois(remoteAddr string) (string, error) {
	resp, err := t.http.Get("http://local-tailscaled.sock/localapi/v0/whois?addr=" + url.QueryEscape(remoteAddr))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("whois returned HTTP %d", resp.StatusCode)
	}
	var out struct {
		UserProfile struct {
			LoginName string `json:"LoginName"`
		} `json:"UserProfile"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	return strings.ToLower(out.UserProfile.LoginName), nil
}

func (t *tailnetClient) selfIPv4() (string, error) {
	resp, err := t.http.Get("http://local-tailscaled.sock/localapi/v0/status?peers=false")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var st struct {
		TailscaleIPs []string `json:"TailscaleIPs"`
		Self         struct {
			DNSName string `json:"DNSName"`
		} `json:"Self"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return "", err
	}
	for _, ip := range st.TailscaleIPs {
		if net.ParseIP(ip).To4() != nil {
			if st.Self.DNSName != "" {
				t.url = "http://" + strings.TrimSuffix(st.Self.DNSName, ".") + ":" + t.port
			}
			return ip, nil
		}
	}
	return "", fmt.Errorf("tailscaled reported no IPv4 address for this host")
}

func (t *tailnetClient) Serve(ctx context.Context, h http.Handler) {
	for {
		ip, err := t.selfIPv4()
		if err == nil {
			addr := net.JoinHostPort(ip, t.port)
			t.log.Info("tailnet listener up", "addr", addr, "url", t.url)
			wrapped := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rctx := context.WithValue(r.Context(), tailnetKey, true)
				if login, werr := t.whois(r.RemoteAddr); werr == nil && login != "" {
					rctx = context.WithValue(rctx, tailnetUserKey, login)
				}
				h.ServeHTTP(w, r.WithContext(rctx))
			})
			srv := &http.Server{Addr: addr, Handler: wrapped, ReadHeaderTimeout: 10 * time.Second}
			go func() { <-ctx.Done(); _ = srv.Close() }()
			err = srv.ListenAndServe()
		}
		if ctx.Err() != nil {
			return
		}
		t.log.Warn("tailnet listener unavailable, retrying", "err", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
	}
}

func (t *tailnetClient) URL() string { return t.url }
