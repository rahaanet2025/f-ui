#!/usr/bin/env bash
# CI build: assemble, check and compile F-UI. Every step's output goes to
# ci-out/ci.log, which the workflow publishes on the ci-logs branch so the
# result can be read without access to the Actions UI.
set -uo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT=$ROOT/ci-out
mkdir -p "$OUT"
LOG=$OUT/ci.log
: > "$LOG"
STATUS=0

run() { # name, command...
  local name=$1; shift
  echo "::group::$name"
  echo "===== $name" >> "$LOG"
  local start=$SECONDS
  if "$@" >> "$LOG" 2>&1; then
    echo "----- ok: $name ($((SECONDS-start))s)" >> "$LOG"
    echo "::endgroup::"
    return 0
  fi
  echo "----- FAILED: $name ($((SECONDS-start))s)" >> "$LOG"
  echo "::endgroup::"
  echo "::error::$name failed"
  STATUS=1
  return 1
}

finish() {
  { echo; echo "===== result: $([[ $STATUS == 0 ]] && echo SUCCESS || echo FAILURE)"; } >> "$LOG"
  cat "$LOG"
  exit $STATUS
}

run assemble bash "$ROOT/scripts/assemble.sh" "$ROOT/src" || finish
cd "$ROOT/src"
. ./build-tags.sh
TAGS=$(tags_for fui)
LDF=$(ldflags_for fui)

# the module proxy and the checksum database fail now and then: try again
for try in 1 2 3; do
  run "go mod tidy" go mod tidy && break
  [[ $try == 3 ]] && finish
  STATUS=0; sleep 30
done
cp go.mod go.sum "$OUT/"

run "frontend npm ci" bash -c "cd frontend && npm ci --no-audit --no-fund" || finish
run "frontend build" bash -c "cd frontend && npm run build" || finish
run "frontend tests" bash -c "cd frontend && npx vitest run" || true
rm -rf web/html && cp -r frontend/dist web/html

run "go vet" go vet -tags "$TAGS" ./... || true
run "go test" go test -tags "$TAGS" -ldflags "$LDF" -count=1 ./... || true

for arch in amd64 arm64; do
  cc=gcc; [[ $arch == arm64 ]] && cc=aarch64-linux-gnu-gcc
  run "build $arch" env CGO_ENABLED=1 GOOS=linux GOARCH=$arch CC=$cc \
    go build -trimpath -ldflags "$LDF -linkmode external -extldflags '-static'" -tags "$TAGS" -o "build-$arch/sui" main.go || continue
  rm -rf "pkg-$arch/f-ui" && mkdir -p "pkg-$arch/f-ui"
  cp "build-$arch/sui" f-ui.sh f-ui.service "pkg-$arch/f-ui/"
  tar -C "pkg-$arch" -czf "$OUT/f-ui-linux-$arch.tar.gz" f-ui
done
[[ -x build-amd64/sui ]] && run "smoke test" ./build-amd64/sui -v
(cd "$OUT" && ls f-ui-linux-*.tar.gz >/dev/null 2>&1 && sha256sum f-ui-linux-*.tar.gz > SHA256SUMS && cat SHA256SUMS >> "$LOG")
finish
