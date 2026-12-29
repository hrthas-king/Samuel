#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
version="${1:-1.1.4}"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+([.+_-][A-Za-z0-9]+)*$ ]] || { echo "Expected a version such as 1.1.4." >&2; exit 1; }

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p dist

for arch in amd64 arm64; do
  if [[ ! -f "cmd/pulsebar/rsrc_windows_${arch}.syso" ]]; then
    echo "Missing cmd/pulsebar/rsrc_windows_${arch}.syso" >&2
    exit 1
  fi
  stage="$work/Samuel-Finance-${version}-windows-${arch}"
  mkdir -p "$stage"
  GOOS=windows GOARCH="$arch" CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -H=windowsgui -X main.version=${version}" \
    -o "$stage/Samuel Finance.exe" ./cmd/pulsebar
  cp README.md LICENSE .env.example assets/Samuel.ico "$stage/"
  cp -R docs "$stage/docs"
  archive="Samuel-Finance-${version}-windows-${arch}.zip"
  (cd "$stage" && zip -q -r "$work/$archive" .)
  cp "$work/$archive" "dist/$archive"
  printf 'Built dist/%s (%s)\n' "$archive" "$(ls -lh "dist/$archive" | awk '{print $5}')"
done
