# Quick Start

## Download

Grab the binary for your platform from the
[latest release](https://github.com/ParkWardRR/spola-oss/releases/latest):

| Platform | Binary |
|---|---|
| macOS (Apple Silicon) | `spola-darwin-arm64` |
| Linux (x86-64) | `spola-linux-amd64` |
| Linux (ARM64) | `spola-linux-arm64` |
| Windows (ARM64) | `spola-windows-arm64.exe` |

## First run

```bash
chmod +x spola-*
./spola-linux-amd64 --listen 127.0.0.1:8090
```

spola creates its SQLite database at `/var/lib/spola/spola.sqlite` by default.
Override with `--db /path/to/spola.sqlite`.

## Bunny CDN setup

spola uses [bunny.net](https://bunny.net) as its data plane. You need:

1. **A storage zone** — holds link metadata (`/_links/<slug>.json`) and uploaded
   files (`/f/<id>/<name>`).
2. **A links pull zone** — serves short-link redirects via an Edge Script.
3. **A files pull zone** — serves uploaded files with token authentication.

Create a Bunny credentials file (mode 600):

```bash
sudo mkdir -p /etc/spola
sudo tee /etc/spola/env <<'EOF'
BUNNY_API_KEY=your-scoped-api-key
BUNNY_STORAGE_KEY=your-storage-zone-password
BUNNY_STORAGE_ZONE=your-zone-name
BUNNY_LINKS_PULL_ZONE_ID=12345
BUNNY_FILES_PULL_ZONE_ID=12346
EOF
sudo chmod 600 /etc/spola/env
```

## Edge Script

Deploy `edge/redirect.ts` as a standalone Bunny Edge Script attached to your
links pull zone. The script needs these environment variables (set as encrypted
secrets in the Bunny dashboard):

- `STORAGE_KEY` — read-only storage zone password
- `STORAGE_ZONE` — storage zone name
- `HIT_ENDPOINT` — URL that receives click-tracking POSTs
- `HIT_HMAC_KEY` — HMAC key for authenticating hit reports
- `TOKEN_AUTH_KEY` — files pull zone token auth key
- `FILES_HOSTNAME` — hostname of the files pull zone
- `LINK_DOMAIN` — the short-link domain

## Auth

spola supports two authentication methods, both active by default:

- **Passkeys (WebAuthn)** — passwordless FIDO2 authentication
- **Tailnet identity** — if the request arrives over your Tailscale network,
  spola verifies the caller's identity via the local Tailscale API

No header is ever trusted for identity. The first admin is enrolled
interactively at first login.

## systemd

A production unit file should use `ProtectSystem=strict`, an empty
`CapabilityBoundingSet`, explicit `ReadWritePaths` for the database directory,
and memory/CPU limits:

```ini
[Unit]
Description=spola link shortener
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/spola --listen 127.0.0.1:8090
EnvironmentFile=/etc/spola/env
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
NoNewPrivileges=true
CapabilityBoundingSet=
ReadWritePaths=/var/lib/spola
MemoryMax=128M
CPUQuota=50%

[Install]
WantedBy=multi-user.target
```

## Metrics

spola writes Prometheus metrics to a node_exporter textfile at
`/var/lib/node_exporter/textfile/spola.prom`. Point your node_exporter's
`--collector.textfile.directory` there to scrape them.
