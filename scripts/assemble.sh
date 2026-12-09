#!/usr/bin/env bash
# Assemble the F-UI source tree: S-UI and its frontend at pinned commits,
# Hiddify's Sudoku transport, TrustTunnel, CottenDNS, then F-UI's files and
# patches.
#
#   scripts/assemble.sh [out-dir]      (default: ./src)
#
# F-UI keeps only its own work in this repository; everything else comes
# from upstream at the commits in UPSTREAM, so following S-UI is a matter of
# moving SUI_COMMIT and refreshing patches/*.patch (applied in name order).
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT=${1:-$ROOT/src}
# shellcheck source=/dev/null
. "$ROOT/UPSTREAM"
# The GitHub repository releases and updates come from: the one being built
# on GitHub Actions, or FUI_REPO=owner/name for a build elsewhere.
FUI_REPO=${FUI_REPO:-${GITHUB_REPOSITORY:-OWNER/f-ui}}

fetch() { # repo commit dir
  rm -rf "$3"; mkdir -p "$3"
  git -C "$3" init -q
  git -C "$3" fetch -q --depth 1 "$1" "$2"
  git -C "$3" -c advice.detachedHead=false checkout -q FETCH_HEAD
  rm -rf "$3/.git"
}

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
fetch "$SUI_REPO" "$SUI_COMMIT" "$WORK/s-ui"
fetch "$FRONTEND_REPO" "$FRONTEND_COMMIT" "$WORK/frontend"
fetch "$HSB_REPO" "$HSB_COMMIT" "$WORK/hsb"
fetch "$COTTEN_REPO" "$COTTEN_COMMIT" "$WORK/cotten"
fetch "$TT_REPO" "$TT_COMMIT" "$WORK/tt"

rm -rf "$OUT"
mv "$WORK/s-ui" "$OUT"
cd "$OUT"
rm -rf frontend .gitmodules .github/workflows/docker.yml .github/workflows/release.yml .github/workflows/test.yml
mv "$WORK/frontend" frontend

# --- Sudoku: Hiddify's transport and inbound fallback (GPL-3.0)
mkdir -p core/protocol/sudoku
cp -r "$WORK/hsb/transport/sudoku" core/protocol/sudoku/transport
find core/protocol/sudoku/transport -name '*_test.go' -delete
grep -rl 'github.com/sagernet/sing-box/transport/sudoku' core/protocol/sudoku/transport \
  | xargs sed -i 's#github.com/sagernet/sing-box/transport/sudoku#github.com/alireza0/s-ui/core/protocol/sudoku/transport#g'
cp "$WORK/hsb/protocol/sudoku/h_fallback.go" core/protocol/sudoku/fallback.go

# --- TrustTunnel: Hiddify's sing-trusttunnel (GPL-3.0), built in as a package
# like Sudoku's transport, so it uses the QUIC and HTTP/2 code F-UI already
# carries and adds no modules. Its go.mod (newer QUIC) is not used: the two
# QUIC calls it makes are written back to the API of the sing-box F-UI follows.
TT=core/protocol/trusttunnel/tt
mkdir -p "$TT/tturl"
for f in "$WORK"/tt/*.go; do case "$f" in *_test.go) ;; *) cp "$f" "$TT/" ;; esac; done
for f in "$WORK"/tt/tturl/*.go; do case "$f" in *_test.go) ;; *) cp "$f" "$TT/tturl/" ;; esac; done
cp "$WORK/tt/LICENSE" "$TT/LICENSE"
echo "$TT_COMMIT" > "$TT/UPSTREAM_COMMIT"
{ grep -rl 'github.com/xchacha20-poly1305/sing-trusttunnel' "$TT" || true; } \
  | xargs -r sed -i 's#github.com/xchacha20-poly1305/sing-trusttunnel#github.com/alireza0/s-ui/core/protocol/trusttunnel/tt#g'
if ! grep -q 'qtls.DialEarly(ctx, conn, tlsConfig, cfg, nil)' "$TT/quic.go" || ! grep -q '}, qtls.ListenOptions{})' "$TT/quic.go"; then
  echo "TrustTunnel's quic.go changed upstream: check its QUIC calls against sing-quic" >&2
  exit 1
fi
sed -i 's#qtls.DialEarly(ctx, conn, tlsConfig, cfg, nil)#qtls.DialEarly(ctx, conn, tlsConfig, cfg)#; s#}, qtls.ListenOptions{})#})#' "$TT/quic.go"

# --- CottenDNS (MIT): only its server package is built
mkdir -p third_party
cp -a "$WORK/cotten" third_party/cottendns
rm -rf third_party/cottendns/assets third_party/cottendns/docs/*.png third_party/cottendns/go.sum
echo "$COTTEN_COMMIT" > third_party/cottendns/UPSTREAM_COMMIT
python3 - third_party/cottendns/go.mod <<'PY'
import sys
p = sys.argv[1]
keep = {'github.com/BurntSushi/toml', 'github.com/klauspost/compress', 'github.com/klauspost/reedsolomon',
        'github.com/pierrec/lz4/v4', 'golang.org/x/crypto', 'golang.org/x/net', 'golang.org/x/sys',
        'github.com/klauspost/cpuid/v2', 'golang.org/x/text'}
out = []
for line in open(p).read().splitlines():
    t = line.strip()
    if t and not t.startswith(('//', 'module', 'go ', 'require', '(', ')', 'toolchain')) and t.split()[0] not in keep:
        continue
    out.append(line)
open(p, 'w').write('\n'.join(out) + '\n')
PY

# --- Inter (SIL OFL 1.1): the panel's Latin typeface, bundled so text sits the
# same way on every system
curl -fsSL --retry 3 -o "$WORK/inter.tgz" "$INTER_URL"
echo "$INTER_SHA256  $WORK/inter.tgz" | sha256sum -c --quiet -
mkdir -p "$WORK/inter"
tar -xzf "$WORK/inter.tgz" -C "$WORK/inter"
for f in inter-latin-wght-normal.woff2 inter-latin-ext-wght-normal.woff2; do
  cp "$WORK/inter/package/files/$f" "frontend/src/assets/$f"
done
cp "$WORK/inter/package/LICENSE" frontend/src/assets/Inter-LICENSE.txt

# --- names: S-UI -> F-UI
printf 'f-ui' > config/name
printf '1.6.10.4' > config/version
sed -i 's#C:\\\\Program Files\\\\s-ui\\\\db#C:\\\\Program Files\\\\f-ui\\\\db#; s#/usr/local/s-ui/db#/usr/local/f-ui/db#' config/config.go
sed -i "s#https://api.github.com/repos/alireza0/s-ui/releases/latest#https://api.github.com/repos/$FUI_REPO/releases/latest#" service/update.go
sed -i "s#https://github.com/alireza0/s-ui/releases/download/#https://github.com/$FUI_REPO/releases/download/#" service/upgrade.go
sed -i 's#systemdUnit = "s-ui.service"#systemdUnit = "f-ui.service"#; s#archiveName := "s-ui-linux-" + arch + ".tar.gz"#archiveName := "f-ui-linux-" + arch + ".tar.gz"#; s#filepath.Join(stage, "s-ui.sh"), "/usr/bin/s-ui"#filepath.Join(stage, "f-ui.sh"), "/usr/bin/f-ui"#; s#unable to replace /usr/bin/s-ui#unable to replace /usr/bin/f-ui#; s#wanted := map\[string\]os.FileMode{"sui": 0755, "s-ui.sh": 0755#wanted := map[string]os.FileMode{"sui": 0755, "f-ui.sh": 0755#; s#if dir != "s-ui/" || !ok#if dir != "f-ui/" || !ok#; s#no s-ui/sui in the archive#no f-ui/sui in the archive#' service/upgrade.go
sed -i '50,90{s#"s-ui/sui"#"f-ui/sui"#; s#"s-ui/s-ui.sh"#"f-ui/f-ui.sh"#; s#"s-ui/../../x"#"f-ui/../../x"#; s#"other/s-ui.sh"#"other/f-ui.sh"#; s#"s-ui/s-ui.service"#"f-ui/f-ui.service"#; s#filepath.Join(out, "s-ui.sh")#filepath.Join(out, "f-ui.sh")#; s#s-ui.sh = %q#f-ui.sh = %q#}' service/update_test.go
for f in s-ui.sh s-ui.service install.sh; do
  sed -e "s#alireza0/s-ui#$FUI_REPO#g" -e 's#s-ui#f-ui#g' -e 's#S-UI#F-UI#g' -e 's#\bSUI\b#FUI#g' "$f" > "${f/s-ui/f-ui}.new"
done
rm s-ui.sh s-ui.service
mv f-ui.sh.new f-ui.sh; mv f-ui.service.new f-ui.service; mv install.sh.new install.sh
chmod 755 f-ui.sh install.sh
mv README.md README.s-ui.md
sed -i 's#"S-UI Panel\\t"#"F-UI Panel\\t"#' cmd/cmd.go
sed -i 's#^frontend/$#frontend/node_modules/\nfrontend/dist/\nf-ui/#; s#^s-ui-windows/#f-ui-windows/#' .gitignore
for f in frontend/src/App.vue frontend/src/components/Main.vue frontend/src/layouts/modals/Update.vue frontend/src/locales/*.ts \
         frontend/index.html frontend/src/layouts/default/Drawer.vue frontend/public/assets/manifest.webmanifest; do
  sed -i -e 's/S-UI/F-UI/g' -e 's/\bs-ui\b/f-ui/g' "$f"
done
sed -i 's#"theme_color": "[^"]*"#"theme_color": "\#4C7A8C"#; s#"background_color": "[^"]*"#"background_color": "\#F1F2EF"#' frontend/public/assets/manifest.webmanifest
for f in Inbounds Outbounds Endpoints Services Tls Admins Dns Rules; do
  sed -i 's/^\(\s*\)lg="2"$/\1lg="3"\n\1xl="2"/; s/rounded="xl"/rounded="lg"/' "frontend/src/views/$f.vue"
done
sed -i 's/:width="reloadItems.length>0 ? 100 : 200"/:width="reloadItems.length>0 ? 56 : 96"/' frontend/src/components/Main.vue

# --- F-UI's strings, appended to the English and Persian locales
for lang in en fa; do
  python3 - "frontend/src/locales/$lang.ts" "$ROOT/i18n/$lang.block" <<'PY'
import sys
path, block = sys.argv[1], open(sys.argv[2]).read()
s = open(path).read().rstrip()
assert s.endswith('}'), path
s = s[:-1].rstrip()
if not s.endswith(','):
    s += ','
open(path, 'w').write(s + '\n' + block.rstrip('\n') + '\n}\n')
PY
done

# --- F-UI's own files, then its edits to upstream files
cp -a "$ROOT/fui/." .
cp "$ROOT/README.md" "$ROOT/README.fa.md" .
for p in "$ROOT"/patches/*.patch; do
  patch -p1 -l --no-backup-if-mismatch -s < "$p"
done
cp "$ROOT/.github/workflows/build.yml" .github/workflows/build.yml 2>/dev/null || true
sed -i "s#__FUI_REPO__#$FUI_REPO#" f-ui-install.sh
chmod 755 f-ui-install.sh

# --- icons from the logo
if command -v rsvg-convert >/dev/null; then
  for s in 192 512; do rsvg-convert -w $s -h $s frontend/src/assets/logo.svg -o frontend/public/assets/icon-$s.png; done
  rsvg-convert -w 128 -h 128 frontend/src/assets/logo.svg -o frontend/src/assets/logo.png
  if command -v convert >/dev/null; then
    for s in 16 32 64; do rsvg-convert -w $s -h $s frontend/src/assets/logo.svg -o "$WORK/l$s.png"; done
    convert "$WORK/l16.png" "$WORK/l32.png" "$WORK/l64.png" frontend/public/assets/favicon.ico
  fi
fi

if command -v gofmt >/dev/null; then
  gofmt -w core/register.go core/protocol util cmd/migration service sub
fi
echo "assembled F-UI in $OUT"
