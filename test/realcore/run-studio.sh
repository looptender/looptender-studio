#!/bin/sh
set -eu

core=${1:?usage: test/realcore/run-studio.sh <core checkout> [ref]}
ref=${2:-HEAD}
port=${CORE_PORT:-8899}
here=$(cd "$(dirname "$0")" && pwd)
studio=$(cd "$here/../.." && pwd)
work=$(mktemp -d)
pid=
finish() {
  if [ -n "$pid" ]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  chmod -R u+w "$work"
  rm -rf "$work"
}
trap finish EXIT INT TERM

if curl -s -o /dev/null "http://127.0.0.1:$port/"; then
  echo "Port $port is in use. Set CORE_PORT." >&2
  exit 1
fi
mkdir "$work/core" "$work/home" "$work/bin"
for name in bb claude codex; do
  printf '#!/bin/sh\nexit 1\n' > "$work/bin/$name"
  chmod +x "$work/bin/$name"
done
echo "Core $(git -C "$core" rev-parse "$ref"), serving Studio $(git -C "$studio" rev-parse HEAD)"
git -C "$core" archive "$ref" | tar -x -C "$work/core"
cp "$here/testdata/serve_studio_test.go" "$work/core/cmd/looptender/zz_serve_studio_test.go"
(cd "$work/core" && go mod edit -replace "github.com/looptender/looptender-studio=$studio" && go test -mod=mod -c -o "$work/core.test" ./cmd/looptender)
cd "$work/core/cmd/looptender"
env -i PATH="$work/bin:/usr/bin:/bin" HOME="$work/home" TMPDIR="$work/home" SERVE_STUDIO="127.0.0.1:$port" \
  "$work/core.test" -test.run '^TestServeStudioForStudio$' -test.timeout 30m > "$work/core.log" 2>&1 &
pid=$!
tries=0
until curl -s -o /dev/null "http://127.0.0.1:$port/"; do
  tries=$((tries + 1))
  if [ "$tries" -gt 150 ] || ! kill -0 "$pid" 2>/dev/null; then
    cat "$work/core.log" >&2
    exit 1
  fi
  sleep 0.2
done
cd "$studio/e2e"
CORE_URL="http://127.0.0.1:$port" npx playwright test --config playwright.real-studio.config.mjs --workers=1
