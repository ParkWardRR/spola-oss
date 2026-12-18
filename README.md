<p align="center">
  <img src="web/public/favicon.svg" width="80" alt="spola">
</p>

<h1 align="center">spola</h1>

<p align="center">
  Self-hosted link shortener &amp; file sharer powered by Bunny CDN
</p>

<p align="center">
  <a href="https://github.com/ParkWardRR/spola-oss/releases/latest"><img src="https://img.shields.io/github/v/release/ParkWardRR/spola-oss?style=flat-square&color=blue" alt="Release"></a>
  <a href="LICENSE.md"><img src="https://img.shields.io/badge/license-Blue_Oak_1.0.0-blue?style=flat-square" alt="License"></a>
  <a href="https://goreportcard.com/report/github.com/ParkWardRR/spola-oss"><img src="https://goreportcard.com/badge/github.com/ParkWardRR/spola-oss?style=flat-square" alt="Go Report"></a>
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go" alt="Go 1.26">
  <img src="https://img.shields.io/badge/Svelte-5-FF3E00?style=flat-square&logo=svelte" alt="Svelte 5">
  <img src="https://img.shields.io/badge/SQLite-003B57?style=flat-square&logo=sqlite" alt="SQLite">
  <img src="https://img.shields.io/badge/Bunny_CDN-FF6600?style=flat-square" alt="Bunny CDN">
  <img src="https://img.shields.io/badge/auth-passkey_%2B_tailnet-green?style=flat-square" alt="Auth: passkey + tailnet">
</p>

---

A single Go binary that creates short links and file shares from a private
admin dashboard. The data plane lives entirely on [bunny.net](https://bunny.net)
— your home server is never exposed to the internet, and links keep working
when the server is off.

## Screenshots

### Dashboard

![Dashboard](docs/screenshots/dashboard.png)

Real-time system health, recent links, audit log, and live click counter.

### Analytics

![Analytics](docs/screenshots/analytics.png)

Live click feed with SSE, per-link analytics, top referrers, geographic
breakdown, and API performance monitoring.

### Links

![Links](docs/screenshots/links.png)

Manage links with custom or generated slugs (organic `amber-cove-whisper`
style), 301/302 redirects, and expiring links.

### Mobile

![iOS](docs/screenshots/ios.png)

Responsive dark-mode interface optimized for mobile — dashboard, live feed,
and link creation.

## Features

- **Short links** — custom slugs, organic three-word slugs (`amber-cove-whisper`),
  random slugs, 301/302 redirects, expiring links, subdomain routing
- **File sharing** — browser-to-CDN uploads (bytes skip the home uplink),
  token-authenticated download URLs, automatic CDN purge
- **Live analytics** — real-time click feed via Server-Sent Events, per-link
  stats, referrer tracking, geographic breakdown, API latency monitoring
- **Edge redirects** — Bunny Edge Script handles all redirects at the CDN edge
  with zero origin traffic
- **Dual auth** — passkey (WebAuthn/FIDO2) and Tailscale identity, both active
  simultaneously
- **Single binary** — Go with embedded Svelte 5 SPA, SQLite database, no
  external runtime dependencies
- **Hardened** — `ProtectSystem=strict`, empty `CapabilityBoundingSet`, explicit
  `ReadWritePaths`, memory and CPU caps
- **Prometheus metrics** — via node_exporter textfile, no scrape endpoint needed

## Architecture

```
visitor → Bunny CDN edge script → redirect (never hits origin)
                ↓
         hit tracking POST → spola (tailnet) → SQLite
                                    ↓
admin browser → spola SPA ← go:embed
                    ↓
         Bunny API (link metadata, CDN purge, storage uploads)
```

The admin runs at home on your tailnet. Visitors interact only with Bunny's
CDN — your server stays private. When the server is down, links and files
continue working because the edge script reads link metadata from Bunny
Storage directly.

## Quick Start

Download the binary for your platform from
[Releases](https://github.com/ParkWardRR/spola-oss/releases/latest):

| Platform | Binary |
|---|---|
| macOS (Apple Silicon) | `spola-darwin-arm64` |
| Linux (x86-64) | `spola-linux-amd64` |
| Linux (ARM64) | `spola-linux-arm64` |
| Windows (ARM64) | `spola-windows-arm64.exe` |

```bash
chmod +x spola-*
./spola-linux-amd64 --listen 127.0.0.1:8090
```

See [docs/QUICKSTART.md](docs/QUICKSTART.md) for Bunny CDN setup, auth
configuration, systemd unit, and metrics.

## Building from source

```bash
# Frontend
cd web && npm install && npx vite build && cd ..

# Backend (static binary)
CGO_ENABLED=1 go build -tags sqlite_omit_load_extension \
  -ldflags '-s -w -extldflags "-static"' \
  -o spola ./cmd/spola
```

## License

[Blue Oak Model License 1.0.0](LICENSE.md) — a permissive license in plain
English.
