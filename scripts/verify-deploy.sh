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

# TLS, HSTS, redirect.
curl -fsS --max-time 10 -o /dev/null "$BASE/" ||
	fail "https://${HOST}/ does not answer with a verified certificate"

curl -fsSI --max-time 10 "$BASE/" | grep -qi '^strict-transport-security:' ||
	fail "no Strict-Transport-Security header"

code=$(curl -sS --max-time 10 -o /dev/null -w '%{http_code}' "http://${HOST}/" || true)
case "$code" in
301 | 302 | 307 | 308) ;;
*) fail "http://${HOST}/ returned ${code}, not a redirect" ;;
esac
location=$(curl -sSI --max-time 10 "http://${HOST}/" | awk 'tolower($1) == "location:" {print $2}' | tr -d '\r')
case "$location" in
https://*) ;;
*) fail "http://${HOST}/ redirects to '${location}'" ;;
esac

# Health: version and Slack auth configured. Retried because the first
# request can wait on certificate issuance.
health=""
for _ in $(seq 1 30); do
	if health=$(curl -fsS --max-time 5 "$BASE/health" 2>/dev/null); then break; fi
	sleep 2
done
[ -n "$health" ] || fail "/health never returned 200"

case "$health" in
*'"say":"enabled"'*) ;;
*) fail "/health reports ${health} -- SLACK_SIGNING_SECRET is missing or empty" ;;
esac
case "$health" in
*"\"version\":\"${VERSION}\""*) ;;
*) fail "/health reports ${health}, expected version ${VERSION}" ;;
esac

# The page and its canonical.
page=$(curl -fsS --max-time 10 "$BASE/") || fail "/ did not return 200"
printf '%s' "$page" | grep -qF "rel=\"canonical\" href=\"${BASE}/\"" ||
	fail "page canonical is not ${BASE}/"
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
	actual=$(curl -fsSI --max-time 10 "$url" | awk -F': *' 'tolower($1) == "content-type" {print tolower($2); exit}' | tr -d '\r')
	[ -n "$actual" ] || fail "asset ${url} has no Content-Type"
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

manifest=$(curl -fsS --max-time 10 "$BASE/site.webmanifest") ||
	fail "site.webmanifest did not return 200"
for icon in $(printf '%s' "$manifest" | grep -oE '"src":"[^"]+"' | sed -E 's/^"src":"//; s/"$//'); do
	check_asset "$icon"
done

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
