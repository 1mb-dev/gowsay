#!/usr/bin/env bash
# verify-deploy.sh -- post-deploy checks for gowsay.
#
# Usage: scripts/verify-deploy.sh [host] [version]
# Exits non-zero on the first failed check and names it.
#
# The cgroup check runs only where the unit exists, i.e. on the host.

set -euo pipefail

HOST="${1:-gowsay.1mb.dev}"
VERSION="${2:-v3.0.0}"
BASE="https://${HOST}"

fail() {
	printf 'FAIL: %s\n' "$1" >&2
	exit 1
}

# Readiness: the first request can wait on certificate issuance, so this
# gates every check below. Success also proves the TLS chain verifies.
page=""
last_code=""
for _ in $(seq 1 30); do
	if page=$(curl -fsS --max-time 5 "$BASE/" 2>/dev/null); then break; fi
	last_code=$(curl -sS --max-time 5 -o /dev/null -w '%{http_code}' "$BASE/" 2>/dev/null || true)
	sleep 2
done
[ -n "$page" ] || fail "https://${HOST}/ never returned 200 with a verified certificate (last answer: ${last_code:-no response}; check certificate issuance or the gowsay service)"

# HSTS and the HTTP redirect.
curl -fsSI --max-time 10 "$BASE/" | grep -qi '^strict-transport-security:' ||
	fail "no Strict-Transport-Security header"

code=$(curl -sS --max-time 10 -o /dev/null -w '%{http_code}' "http://${HOST}/" || true)
case "$code" in
301 | 302 | 307 | 308) ;;
*) fail "http://${HOST}/ returned ${code}, not a redirect" ;;
esac
location=$(curl -sSI --max-time 10 "http://${HOST}/" | awk 'tolower($1) == "location:" {print $2}' | tr -d '\r' || true)
case "$location" in
https://*) ;;
*) fail "http://${HOST}/ redirects to '${location}'" ;;
esac

# Health: version and Slack auth configured.
health=$(curl -fsS --max-time 5 "$BASE/health") || fail "/health did not return 200"
case "$health" in
*'"say":"enabled"'*) ;;
*) fail "/health reports ${health} -- SLACK_SIGNING_SECRET is missing or empty" ;;
esac
case "$health" in
*"\"version\":\"${VERSION}\""*) ;;
*) fail "/health reports ${health}, expected version ${VERSION}" ;;
esac

# The page and its canonical.
printf '%s' "$page" | grep -qF "rel=\"canonical\" href=\"${BASE}/\"" ||
	fail "page canonical is not ${BASE}/ (is GOWSAY_PUBLIC_URL set?)"
printf '%s' "$page" | grep -qF 'moo.' ||
	fail "page does not show the default balloon"

# Every asset the page references, typed by extension.
asset_type() {
	case "$1" in
	*.svg) printf 'image/svg+xml' ;;
	*.ico) printf 'image/vnd.microsoft.icon' ;;
	*.png) printf 'image/png' ;;
	*.webmanifest) printf 'application/manifest+json' ;;
	*) printf '' ;;
	esac
}

check_asset() {
	local url=$1 expected actual
	expected=$(asset_type "$url")
	[ -n "$expected" ] || return 0
	case "$url" in
	http*) ;;
	/*) url="${BASE}${url}" ;;
	*) url="${BASE}/${url}" ;;
	esac
	actual=$(curl -fsSI --max-time 10 "$url" 2>/dev/null | awk -F': *' 'tolower($1) == "content-type" {print tolower($2); exit}' | tr -d '\r' || true)
	[ -n "$actual" ] || fail "asset ${url} is missing or has no Content-Type"
	case "$actual" in
	"${expected}" | "${expected};"*) ;;
	*) fail "asset ${url} is ${actual}, expected ${expected}" ;;
	esac
}

urls=$(printf '%s' "$page" |
	grep -oE '(href|content)="[^"]+"' |
	sed -E 's/^[a-z]+="//; s/"$//' |
	sort -u)
[ -n "$urls" ] || fail "page references no assets"
while IFS= read -r url; do
	check_asset "$url"
done <<<"$urls"

# The PWA icons appear only in the manifest, so this is their only check.
manifest=$(curl -fsS --max-time 10 "$BASE/site.webmanifest") ||
	fail "site.webmanifest did not return 200"
icons=$(printf '%s' "$manifest" | grep -oE '"src":[[:space:]]*"[^"]+"' | sed -E 's/^"src":[[:space:]]*"//; s/"$//' || true)
[ -n "$icons" ] || fail "site.webmanifest lists no icons"
while IFS= read -r icon; do
	check_asset "$icon"
done <<<"$icons"

# API.
out=$(curl -fsS --max-time 10 -X POST -H 'Content-Type: application/json' \
	-d '{"text":"moo."}' "$BASE/api/moo") || fail "POST /api/moo did not return 200"
case "$out" in
*moo.*) ;;
*) fail "POST /api/moo did not render the text" ;;
esac

big=$(head -c 8193 /dev/zero | tr '\0' 'a')
code=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 --get \
	--data-urlencode "text=${big}" "$BASE/api/moo" || true)
[ "$code" = 413 ] || fail "GET /api/moo with 8 KiB+1 of text returned ${code}, expected 413"

# The balloon budget: one 500-wide line over 800 lines (403,704 cells). The
# newlines go in as JSON escapes; a command substitution would strip real ones.
amp="{\"text\":\"$(head -c 500 /dev/zero | tr '\0' x)$(printf '\\n%.0s' $(seq 800))\",\"columns\":500}"
out=$(curl -sS -w '\n%{http_code}' --max-time 10 -X POST \
	-H 'Content-Type: application/json' --data-binary "$amp" "$BASE/api/moo" || true)
case "$out" in
*"cells in all"*$'\n'400) ;;
*) fail "POST /api/moo with a 500-wide line over 800 lines returned ${out##*$'\n'}, expected 400 naming the cell limit" ;;
esac

# HTTP/1.1: over HTTP/2 curl refuses to send a header block this large.
long=$(head -c 131072 /dev/zero | tr '\0' x)
code=$(curl -sS --http1.1 -o /dev/null -w '%{http_code}' --max-time 10 "$BASE/api/moo?text=a&cow=${long}" || true)
[ "$code" = 431 ] || fail "GET /api/moo with a 128 KiB query returned ${code}, expected 431 (header cap)"

code=$(curl -sS -o /dev/null -w '%{http_code}' -X POST "$BASE/say" || true)
[ "$code" = 401 ] || fail "unsigned POST /say returned ${code}, expected 401"

code=$(curl -sS -o /dev/null -w '%{http_code}' "$BASE/no-such-path" || true)
[ "$code" = 404 ] || fail "unknown path returned ${code}, expected 404"

# The unit's memory cap is enforced (host only).
if command -v systemctl >/dev/null && systemctl cat gowsay.service >/dev/null 2>&1; then
	limit=$(systemctl show gowsay.service -p MemoryMax --value)
	[ "$limit" = 134217728 ] || fail "gowsay.service MemoryMax is '${limit}', expected 134217728"
fi

printf 'ok: %s serves %s with its assets, API and Slack auth configured\n' "$HOST" "$VERSION"
