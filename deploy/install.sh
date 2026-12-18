#!/usr/bin/env bash
set -euo pipefail

TARGET="${1:?usage: install.sh user@host}"
BIN="spola.linux-amd64"

if [[ ! -f "$BIN" ]]; then
  echo "error: $BIN not found — run 'make fucina-build' first" >&2
  exit 1
fi

echo "deploying to $TARGET"
scp -q "$BIN" "$TARGET":/tmp/spola
scp -q deploy/spola.service "$TARGET":/tmp/spola.service
ssh "$TARGET" '
  sudo install -o root -g root -m 0755 /tmp/spola /usr/local/bin/spola
  sudo install -o root -g root -m 0644 /tmp/spola.service /etc/systemd/system/spola.service
  sudo systemctl daemon-reload
  sudo systemctl enable --now spola
  sudo systemctl restart spola
  rm -f /tmp/spola /tmp/spola.service
  echo "spola deployed and restarted"
'
