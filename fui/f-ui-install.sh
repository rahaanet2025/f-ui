#!/usr/bin/env bash
# F-UI installer
#
#   bash f-ui-install.sh                 install or upgrade F-UI; takes over S-UI if it is installed
#   bash f-ui-install.sh --yes           the same, without questions
#   bash f-ui-install.sh --masterdns-behind
#                                        move a standalone MasterDnsVPN from port 53 to
#                                        127.0.0.1:5300, so F-UI's DNS tunnels own port 53 and
#                                        pass the zones it serves through to it
#   bash f-ui-install.sh --rollback      stop F-UI and bring S-UI (and MasterDnsVPN's port) back
#   bash f-ui-install.sh --uninstall     remove F-UI (S-UI and its database are left alone)
#
# A release archive (f-ui-linux-amd64.tar.gz / f-ui-linux-arm64.tar.gz) placed next to this
# script is used instead of downloading one, for a private repository or a server that cannot
# reach GitHub.
set -euo pipefail

# The repository this build came from; filled in when F-UI is assembled.
REPO="__FUI_REPO__"
DIR=/usr/local/f-ui
UNIT=f-ui.service
SUI_DIR=/usr/local/s-ui
STATE=/etc/f-ui
MDNS_PORT=5300

YES=0; ACTION=install; TAG=latest; FORCE=0
for a in "$@"; do
  case "$a" in
    --yes|-y) YES=1 ;;
    --masterdns-behind) ACTION=mdns ;;
    --rollback) ACTION=rollback ;;
    --uninstall) ACTION=uninstall ;;
    --force) FORCE=1 ;;
    --version=*) TAG="${a#--version=}" ;;
    --help|-h) sed -n '2,17p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "unknown option: $a (see --help)"; exit 2 ;;
  esac
done

c_ok=$'\e[32m'; c_warn=$'\e[33m'; c_bad=$'\e[31m'; c_dim=$'\e[2m'; c_b=$'\e[1m'; c_0=$'\e[0m'
step() { echo; echo "${c_b}>>> $*${c_0}"; }
ok()   { echo "  ${c_ok}✔${c_0} $*"; }
warn() { echo "  ${c_warn}!${c_0} $*"; }
die()  { echo "  ${c_bad}✘ $*${c_0}" >&2; exit 1; }
ask()  { [[ $YES == 1 ]] && return 0; local r; read -r -p "  $1 [Y/n] " r; [[ -z "$r" || "$r" =~ ^[Yy] ]]; }

[[ $EUID -eq 0 ]] || die "run as root"
command -v systemctl >/dev/null || die "systemd is required"
mkdir -p "$STATE"
HERE=$(cd "$(dirname "$0")" && pwd)

arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo amd64 ;;
    aarch64|arm64) echo arm64 ;;
    *) die "no F-UI build for $(uname -m)" ;;
  esac
}

listener_on_53() { ss -H -lunp 'sport = :53' 2>/dev/null; ss -H -ltnp 'sport = :53' 2>/dev/null; }

# ------------------------------------------------------------------ MasterDnsVPN
mdns_config() {
  # The config the service runs with: its WorkingDirectory, else the installer's default.
  local wd
  wd=$(systemctl show -p WorkingDirectory --value masterdnsvpn 2>/dev/null || true)
  for f in "${wd:+$wd/server_config.toml}" /root/server_config.toml /opt/masterdnsvpn/server_config.toml; do
    if [[ -n "$f" && -f "$f" ]]; then echo "$f"; return 0; fi
  done
  return 1
}

mdns_behind() {
  step "Moving MasterDnsVPN behind F-UI"
  systemctl list-unit-files masterdnsvpn.service >/dev/null 2>&1 || die "masterdnsvpn.service not found"
  local cfg; cfg=$(mdns_config) || true
  [[ -n "$cfg" ]] || die "cannot find MasterDnsVPN's server_config.toml"
  ok "config: $cfg"
  if grep -Eq "^UDP_PORT *= *$MDNS_PORT" "$cfg"; then ok "already on 127.0.0.1:$MDNS_PORT"; return; fi
  cp -a "$cfg" "$STATE/masterdns-server_config.toml.bak"
  echo "$cfg" > "$STATE/masterdns-config-path"
  sed -i -E "s/^UDP_HOST *=.*/UDP_HOST = \"127.0.0.1\"/; s/^UDP_PORT *=.*/UDP_PORT = $MDNS_PORT/" "$cfg"
  grep -Eq '^UDP_HOST' "$cfg" || echo 'UDP_HOST = "127.0.0.1"' >> "$cfg"
  grep -Eq '^UDP_PORT' "$cfg" || echo "UDP_PORT = $MDNS_PORT" >> "$cfg"
  systemctl restart masterdnsvpn
  sleep 1
  systemctl is-active --quiet masterdnsvpn && ok "MasterDnsVPN now listens on 127.0.0.1:$MDNS_PORT (backup in $STATE)" \
    || warn "MasterDnsVPN did not restart; check: journalctl -u masterdnsvpn -n 50"
  echo
  echo "  Now, in the F-UI panel, add a ${c_b}CottenDNS${c_0} or ${c_b}Soar${c_0} inbound on port 53 and set"
  echo "  ${c_b}Other zones go to${c_0} = ${c_b}127.0.0.1:$MDNS_PORT${c_0}. Until that inbound exists, nothing answers"
  echo "  on port 53, so do it right away. Your existing MasterDNS links keep working unchanged."
}

mdns_restore() {
  [[ -f "$STATE/masterdns-server_config.toml.bak" && -f "$STATE/masterdns-config-path" ]] || return 0
  local cfg; cfg=$(cat "$STATE/masterdns-config-path")
  cp -a "$STATE/masterdns-server_config.toml.bak" "$cfg"
  rm -f "$STATE/masterdns-server_config.toml.bak" "$STATE/masterdns-config-path"
  systemctl restart masterdnsvpn || true
  ok "MasterDnsVPN is back on its original port"
}

# ------------------------------------------------------------------ port 53
free_port_53() {
  # systemd-resolved's stub listener holds 127.0.0.53:53, which blocks a wildcard bind.
  if listener_on_53 | grep -q systemd-resolve; then
    step "Freeing port 53 from systemd-resolved's stub listener"
    mkdir -p /etc/systemd/resolved.conf.d
    printf '[Resolve]\nDNSStubListener=no\n' > /etc/systemd/resolved.conf.d/f-ui.conf
    if [[ "$(readlink -f /etc/resolv.conf)" == /run/systemd/resolve/stub-resolv.conf ]]; then
      ln -sf /run/systemd/resolve/resolv.conf /etc/resolv.conf
    fi
    systemctl restart systemd-resolved
    ok "the server still resolves names through systemd-resolved; the stub on 127.0.0.53 is off"
  fi
}

# ------------------------------------------------------------------ install
fetch_release() {
  local a=$1 out=$2 local_tar="$HERE/f-ui-linux-$a.tar.gz"
  if [[ -f "$local_tar" ]]; then
    cp "$local_tar" "$out"; ok "using $local_tar"; return
  fi
  local base="https://github.com/$REPO/releases/latest/download"
  [[ "$TAG" != latest ]] && base="https://github.com/$REPO/releases/download/$TAG"
  curl -fsSL --retry 3 -o "$out" "$base/f-ui-linux-$a.tar.gz" \
    || die "cannot download the release. Put f-ui-linux-$a.tar.gz next to this script and run it again."
  if curl -fsSL --retry 3 -o "$out.sums" "$base/SHA256SUMS"; then
    local want got
    want=$(awk -v n="f-ui-linux-$a.tar.gz" '$2==n || $2=="*"n {print $1}' "$out.sums")
    got=$(sha256sum "$out" | awk '{print $1}')
    [[ -n "$want" && "$want" == "$got" ]] || die "checksum mismatch for f-ui-linux-$a.tar.gz"
    ok "downloaded and verified ${TAG}"
  else
    warn "no SHA256SUMS published; the archive was not verified"
  fi
}

version_of() { "$1" -v 2>/dev/null | grep -Eo '[0-9]+(\.[0-9]+)+' | head -1; }

newer_than() { [[ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | tail -1)" == "$1" && "$1" != "$2" ]]; }

install_fui() {
  local a; a=$(arch)
  TMP=$(mktemp -d); trap 'rm -rf "$TMP"' EXIT
  local tmp=$TMP

  step "Getting F-UI ($a)"
  fetch_release "$a" "$tmp/f-ui.tar.gz"
  tar -xzf "$tmp/f-ui.tar.gz" -C "$tmp"
  [[ -x "$tmp/f-ui/sui" ]] || die "the archive has no f-ui/sui"
  local newver; newver=$(version_of "$tmp/f-ui/sui") || true
  [[ -n "$newver" ]] || die "the new binary does not run on this server"
  ok "F-UI $newver runs here"

  local takeover=0
  if [[ ! -f "$DIR/db/f-ui.db" && -f "$SUI_DIR/db/s-ui.db" ]]; then
    takeover=1
    local suiver; suiver=$(version_of "$SUI_DIR/sui" || true)
    step "S-UI ${suiver:-?} found: F-UI will take it over"
    echo "  Its database is copied, so the panel address, login, inbounds, clients and"
    echo "  subscription links stay the same. S-UI is stopped and disabled, not deleted:"
    echo "  ${c_b}bash f-ui-install.sh --rollback${c_0} brings it back."
    if [[ -n "$suiver" ]] && newer_than "$suiver" "1.6.10" && [[ $FORCE == 0 ]]; then
      die "S-UI $suiver is newer than F-UI's base (1.6.10); its database may not match. Re-run with --force to go ahead anyway."
    fi
    ask "Take over S-UI now?" || die "stopped"
  fi

  step "Installing"
  systemctl stop "$UNIT" 2>/dev/null || true
  if [[ $takeover == 1 ]]; then
    systemctl stop s-ui 2>/dev/null || true
    systemctl disable s-ui 2>/dev/null || true
    echo 1 > "$STATE/took-over-s-ui"
  fi
  mkdir -p "$DIR/db"
  if [[ $takeover == 1 ]]; then
    for ext in "" -wal -shm; do
      if [[ -f "$SUI_DIR/db/s-ui.db$ext" ]]; then cp -a "$SUI_DIR/db/s-ui.db$ext" "$DIR/db/f-ui.db$ext"; fi
    done
    ok "copied the S-UI database"
  elif [[ -f "$DIR/db/f-ui.db" ]]; then
    cp -a "$DIR/db/f-ui.db" "$DIR/db/f-ui.db.before-$newver" && ok "backed up the database"
  fi
  install -m 755 "$tmp/f-ui/sui" "$DIR/sui"
  install -m 755 "$tmp/f-ui/f-ui.sh" /usr/bin/f-ui
  install -m 644 "$tmp/f-ui/f-ui.service" "/etc/systemd/system/$UNIT"
  systemctl daemon-reload
  systemctl enable "$UNIT" >/dev/null 2>&1
  # Bring the database up to date: S-UI's schema steps, then F-UI's additions
  # (every client gets a mieru login). F-UI also does this on each start.
  "$DIR/sui" migrate >/dev/null || die "updating the database failed: $DIR/sui migrate"
  ok "database up to date"

  free_port_53
  local mcfg; mcfg=$(mdns_config || true)
  if systemctl is-active --quiet masterdnsvpn 2>/dev/null && [[ -n "$mcfg" ]] && grep -Eq '^UDP_PORT *= *53\b' "$mcfg"; then
    warn "MasterDnsVPN holds port 53, so F-UI's DNS tunnels cannot start yet."
    echo "    When you are ready: ${c_b}bash f-ui-install.sh --masterdns-behind${c_0}"
  fi

  systemctl start "$UNIT"
  sleep 3
  if systemctl is-active --quiet "$UNIT"; then
    ok "F-UI is running"
  else
    journalctl -u "$UNIT" -n 30 --no-pager || true
    die "F-UI did not start. Nothing was deleted: bash f-ui-install.sh --rollback"
  fi

  step "Done"
  "$DIR/sui" uri 2>/dev/null | sed 's/^/  /' || true
  echo
  echo "  ${c_dim}Logs: journalctl -u f-ui -f    Menu: f-ui${c_0}"
}

rollback() {
  step "Rolling back to S-UI"
  systemctl stop "$UNIT" 2>/dev/null || true
  systemctl disable "$UNIT" 2>/dev/null || true
  mdns_restore
  if [[ -x "$SUI_DIR/sui" ]]; then
    systemctl enable s-ui >/dev/null 2>&1 || true
    systemctl start s-ui && ok "S-UI is running again (with its own, untouched database)"
  else
    warn "S-UI is not installed here"
  fi
  rm -f "$STATE/took-over-s-ui"
  echo "  F-UI's files are kept in $DIR."
}

uninstall() {
  step "Removing F-UI"
  ask "Remove F-UI and its database in $DIR?" || die "stopped"
  systemctl stop "$UNIT" 2>/dev/null || true
  systemctl disable "$UNIT" 2>/dev/null || true
  rm -f "/etc/systemd/system/$UNIT" /usr/bin/f-ui
  systemctl daemon-reload
  mdns_restore
  rm -rf "$DIR" /etc/systemd/resolved.conf.d/f-ui.conf
  ok "removed"
  if [[ -f "$STATE/took-over-s-ui" && -x "$SUI_DIR/sui" ]]; then
    systemctl enable s-ui >/dev/null 2>&1 || true
    systemctl start s-ui && ok "S-UI is running again"
  fi
  rm -rf "$STATE"
}

case "$ACTION" in
  install) install_fui ;;
  mdns) mdns_behind ;;
  rollback) rollback ;;
  uninstall) uninstall ;;
esac
