#!/usr/bin/env bash
set -euo pipefail

ALLOW_V2="${ALLOW_V2:-false}"

echo "==> 1. Checking Go formatting (gofmt)"
unformatted="$(gofmt -l .)"
if [ -n "$unformatted" ]; then
  echo "ERROR: Unformatted Go files detected. Run 'gofmt -w .':"
  echo "$unformatted"
  exit 1
fi

echo "==> 2. Checking V1-only scope / V2 freeze"
if [ "$ALLOW_V2" != "true" ]; then
  if [ -n "$(git ls-files v2.md)" ]; then
    echo "ERROR: v2.md is frozen and excluded from the public repository during V1 (requires maintainer 'allow-v2' label)."
    exit 1
  fi
  if grep -nE '(gorm\.io/|github\.com/jackc/pgx|github\.com/lib/pq|modernc\.org/sqlite|github\.com/mattn/go-sqlite3|entgo\.io/ent)' go.mod >/dev/null 2>&1; then
    echo "ERROR: Server-side DB/ORM dependencies are blocked during V1 local-first phase (requires maintainer 'allow-v2' label)."
    exit 1
  fi
fi

echo "==> 3. Checking for committed .env files"
env_files="$(git ls-files | grep -E '(^|/)\.env($|\.)' | grep -vE '(^|/)\.env\.example$' || true)"
if [ -n "$env_files" ]; then
  echo "ERROR: Tracked .env file detected:"
  echo "$env_files"
  exit 1
fi

echo "==> 4. Checking Web UI templates for banned external CDNs"
if grep -rnE 'cdn\.tailwindcss\.com|fonts\.googleapis\.com|fonts\.gstatic\.com' web/templates/*.templ web/templates/handler.go >/dev/null 2>&1; then
  echo "ERROR: External CDN scripts or fonts are forbidden in web/templates/ (assets must be self-hosted)."
  exit 1
fi

echo "==> 5. Checking GitHub Actions workflow hardening"
if grep -rnE 'pull_request_target' .github/workflows/*.yml >/dev/null 2>&1; then
  echo "ERROR: pull_request_target is forbidden in .github/workflows/."
  exit 1
fi
while IFS= read -r line; do
  file_line="${line%%:*}"
  rest="${line#*:}"
  if printf '%s' "$rest" | grep -qE 'uses:[[:space:]]*\./'; then
    continue
  fi
  if ! printf '%s' "$rest" | grep -qE '@[0-9a-f]{40}([[:space:]]|$|#)'; then
    echo "ERROR: GitHub Action in $file_line is not pinned to a full 40-char commit SHA:"
    echo "  $line"
    exit 1
  fi
done < <(grep -rnE '^[[:space:]]*-?[[:space:]]*uses:[[:space:]]*' .github/workflows/*.yml || true)

echo "==> 6. Checking tracked files for leaked secrets or live webhooks"
secret_pattern='discord\.com/api/webhooks/[0-9]{15,}/[A-Za-z0-9_-]{30,}|hooks\.slack\.com/services/T[A-Z0-9]{8,}/B[A-Z0-9]{8,}/[A-Za-z0-9]{20,}|sk-proj-[A-Za-z0-9_-]{20,}|-----BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY-----'
leaks=""
while IFS= read -r f; do
  [ "$f" = ".github/scripts/policy_check.sh" ] && continue
  [ -f "$f" ] || continue
  if grep -nE "$secret_pattern" "$f" >/dev/null 2>&1; then
    leaks="${leaks}"$'\n'"$f"
  fi
done < <(git ls-files)

if [ -n "$leaks" ]; then
  echo "ERROR: Potential credential or live webhook detected in tracked files:$leaks"
  exit 1
fi

echo "All repository policy checks passed."
