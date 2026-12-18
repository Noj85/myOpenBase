#!/bin/sh
set -eu

DOMAIN=""
BINARY=""
PREFIX=""
VERSION="dev"
REPO="${MYOPENBASE_GITHUB_REPO:-}"
DATA_DIR="/var/lib/myopenbase"
ACME_EMAIL=""
UPGRADE=0

usage() {
  echo "Usage: sudo ./install.sh --domain example.com --binary ./myopenbase [--acme-email you@example.com]" >&2
  echo "       sudo ./install.sh --upgrade --binary ./myopenbase" >&2
  exit 2
}

while [ $# -gt 0 ]; do
  case "$1" in
    --domain) DOMAIN="$2"; shift 2 ;;
    --binary) BINARY="$2"; shift 2 ;;
    --prefix) PREFIX="$2"; shift 2 ;;
    --version) VERSION="$2"; shift 2 ;;
    --repo) REPO="$2"; shift 2 ;;
    --data-dir) DATA_DIR="$2"; shift 2 ;;
    --acme-email) ACME_EMAIL="$2"; shift 2 ;;
    --upgrade) UPGRADE=1; shift ;;
    *) echo "Unknown argument: $1" >&2; usage ;;
  esac
done

if [ "$UPGRADE" -eq 0 ] && [ -z "$DOMAIN" ]; then
  usage
fi

ARCH="$(uname -m)"
case "$ARCH" in
  x86_64) GOARCH=amd64 ;;
  aarch64|arm64) GOARCH=arm64 ;;
  *) echo "Unsupported architecture: $ARCH" >&2; exit 1 ;;
esac

if [ -n "$PREFIX" ]; then
  BIN_DIR="$PREFIX/bin"
  ENV_DIR="$PREFIX/etc"
  UNIT_DIR=""
  DATA_DIR="$PREFIX/var/lib/myopenbase"
else
  if [ "$(id -u)" -ne 0 ]; then
    echo "Run as root, or pass --prefix for a local install." >&2
    exit 1
  fi
  BIN_DIR="/usr/local/bin"
  ENV_DIR="/etc/myopenbase"
  UNIT_DIR="/etc/systemd/system"
fi

mkdir -p "$BIN_DIR" "$ENV_DIR" "$DATA_DIR"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

if [ -n "$BINARY" ]; then
  cp "$BINARY" "$BIN_DIR/myopenbase"
else
  if [ -z "$REPO" ]; then
    echo "Pass --binary, or set --repo owner/name to download a GitHub release." >&2
    exit 1
  fi
  FILE="myopenbase_${VERSION}_linux_${GOARCH}.tar.gz"
  URL="https://github.com/${REPO}/releases/download/v${VERSION}/${FILE}"
  echo "Downloading $URL"
  curl -fsSL "$URL" -o "$TMP/$FILE"
  curl -fsSL "https://github.com/${REPO}/releases/download/v${VERSION}/checksums.txt" -o "$TMP/checksums.txt"
  WANT="$(awk -v f="$FILE" '$2 == f || $2 == "*" f { print $1 }' "$TMP/checksums.txt")"
  if [ -z "$WANT" ]; then
    echo "Checksum for $FILE was not found." >&2
    exit 1
  fi
  GOT="$(sha256sum "$TMP/$FILE" | awk '{print $1}')"
  if [ "$GOT" != "$WANT" ]; then
    echo "Checksum mismatch" >&2
    exit 1
  fi
  tar -xzf "$TMP/$FILE" -C "$TMP"
  install -m 0755 "$TMP/myopenbase" "$BIN_DIR/myopenbase"
fi
chmod 0755 "$BIN_DIR/myopenbase"

if [ -z "$PREFIX" ]; then
  if ! id myopenbase >/dev/null 2>&1; then
    useradd --system --home-dir "$DATA_DIR" --shell /usr/sbin/nologin myopenbase
  fi
  chown -R myopenbase:myopenbase "$DATA_DIR"
  if command -v setcap >/dev/null 2>&1; then
    setcap cap_net_bind_service=+ep "$BIN_DIR/myopenbase" || true
  fi
fi

ENV_FILE="$ENV_DIR/myopenbase.env"
if [ -f "$ENV_FILE" ]; then
  echo "Keeping the existing settings in $ENV_FILE"
else
  if [ -z "$DOMAIN" ]; then
    echo "The first install needs --domain." >&2
    exit 2
  fi
  {
    echo "MYOPENBASE_DEV=false"
    echo "MYOPENBASE_DOMAIN=$DOMAIN"
    echo "MYOPENBASE_DATA_DIR=$DATA_DIR"
    if [ -n "$ACME_EMAIL" ]; then
      echo "MYOPENBASE_ACME_EMAIL=$ACME_EMAIL"
    fi
  } > "$ENV_FILE"
  chmod 0640 "$ENV_FILE"
fi

if [ -z "$DOMAIN" ]; then
  DOMAIN="$(sed -n 's/^MYOPENBASE_DOMAIN=//p' "$ENV_FILE" | head -n 1)"
fi

if [ -n "$UNIT_DIR" ]; then
  SCRIPT_DIR="$(CDPATH= cd -- "$(dirname "$0")" && pwd)"
  if [ -f "$SCRIPT_DIR/myopenbase.service" ]; then
    cp "$SCRIPT_DIR/myopenbase.service" "$UNIT_DIR/myopenbase.service"
  elif [ -f "$SCRIPT_DIR/../deploy/myopenbase.service" ]; then
    cp "$SCRIPT_DIR/../deploy/myopenbase.service" "$UNIT_DIR/myopenbase.service"
  else
    echo "Could not find myopenbase.service next to this script." >&2
    exit 1
  fi
  start_unit() {
    systemctl daemon-reload
    if [ "$UPGRADE" -eq 1 ]; then
      systemctl restart myopenbase || true
    else
      systemctl enable --now myopenbase || true
    fi
  }
  start_unit
  status="$(systemctl show -p ExecMainStatus --value myopenbase 2>/dev/null || true)"
  if [ "$status" = "226" ]; then
    echo "systemd refused the file protections (status 226). Relaxing them for this container."
    mkdir -p "$UNIT_DIR/myopenbase.service.d"
    cat > "$UNIT_DIR/myopenbase.service.d/lxc.conf" <<'EOF'
[Service]
ProtectSystem=false
ProtectHome=false
PrivateTmp=false
EOF
    start_unit
  fi
  i=0
  while [ "$i" -lt 20 ]; do
    if [ -f "$DATA_DIR/setup.token" ]; then
      TOKEN="$(cat "$DATA_DIR/setup.token")"
      echo "Open https://studio.${DOMAIN}/setup?token=${TOKEN}"
      exit 0
    fi
    if systemctl is-active --quiet myopenbase && [ -f "$DATA_DIR/meta.db" ]; then
      echo "myOpenBase is running and already has an admin."
      echo "Open https://studio.${DOMAIN}"
      exit 0
    fi
    i=$((i + 1))
    sleep 1
  done
  echo "myOpenBase did not come up. Check: journalctl -u myopenbase -n 50" >&2
  exit 1
else
  echo "Installed into $PREFIX"
  echo "Binary: $BIN_DIR/myopenbase"
  echo "Config: $ENV_FILE"
fi
