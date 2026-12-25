#!/usr/bin/env bash
# Checks a running parfait image from outside, as a browser sees it: the
# status, the type and the cache rule of one file of each kind and of every
# file of the site, the security headers on every answer, /healthz, a 404 and
# a 405. docker/run-check.sh runs it against a container (CI, and the release
# before it pushes).
#
#   docker/check.sh <base URL> <copy of the image's /app/web>
#
# Prints a Markdown table of what it saw (and appends it to the job summary
# on GitHub Actions); exits 1 if anything differs from what it expects.
set -euo pipefail

base=${1:?usage: docker/check.sh <base URL> <site directory>}
base=${base%/}
site=${2:?usage: docker/check.sh <base URL> <site directory>}

immutable='public, max-age=31536000, immutable'
html='text/html; charset=utf-8'
js='text/javascript; charset=utf-8'

security=(
  "Strict-Transport-Security: max-age=31536000"
  "X-Content-Type-Options: nosniff"
  "X-Frame-Options: DENY"
  "Referrer-Policy: strict-origin-when-cross-origin"
  "Cross-Origin-Opener-Policy: same-origin"
  "Cross-Origin-Resource-Policy: same-origin"
  "Permissions-Policy: usb=(), camera=(), microphone=(), geolocation=()"
  "Content-Security-Policy: frame-ancestors 'none'; object-src 'none'; base-uri 'self'"
)

failed=0
fail() {
  echo "FAIL: $*" >&2
  failed=1
}

# one VAR GLOB: sets VAR to the path of a file of the site that matches GLOB
one() {
  local f
  for f in "$site"/$2; do
    if [ -f "$f" ]; then
      printf -v "$1" '%s' "/${f#"$site"/}"
      return
    fi
  done
  fail "no file of the site matches $2"
  printf -v "$1" '%s' "/missing/$2"
}

# header NAME: the value of a header of the last answer, or nothing
header() {
  printf '%s\n' "$headers" | tr -d '\r' | grep -i "^$1:" | head -n1 | cut -d: -f2- | sed 's/^ *//' || true
}

# request METHOD PATH [curl arguments...]: sets status and headers
request() {
  local method=$1 path=$2
  shift 2
  if [ "$method" = HEAD ]; then
    headers=$(curl -sS -I "$@" "$base$path")
  else
    headers=$(curl -sS -o /dev/null -D - -X "$method" "$@" "$base$path")
  fi
  status=$(printf '%s\n' "$headers" | head -n1 | awk '{print $2}')
}

# expect METHOD PATH STATUS CONTENT-TYPE CACHE-CONTROL [curl arguments...]:
# "" for a header that must be absent, "*" for one that is not checked.
rows=()
expect() {
  local method=$1 path=$2 want_status=$3 want_type=$4 want_cache=$5 line
  shift 5
  request "$method" "$path" "$@"
  local what="$method $path${1:+ ($*)}"
  local got_type got_cache
  got_type=$(header Content-Type)
  got_cache=$(header Cache-Control)
  [ "$status" = "$want_status" ] || fail "$what: status $status, want $want_status"
  [ "$want_type" = '*' ] || [ "$got_type" = "$want_type" ] || fail "$what: Content-Type '$got_type', want '$want_type'"
  [ "$want_cache" = '*' ] || [ "$got_cache" = "$want_cache" ] || fail "$what: Cache-Control '$got_cache', want '$want_cache'"
  [ -z "$(header Content-Encoding)" ] || fail "$what: Content-Encoding '$(header Content-Encoding)', want none"
  for line in "${security[@]}"; do
    [ "$(header "${line%%: *}")" = "${line#*: }" ] || fail "$what: ${line%%: *} '$(header "${line%%: *}")', want '${line#*: }'"
  done
  rows+=("| \`$what\` | $status | ${got_type:-none} | ${got_cache:-none} |")
}

script='' style='' font='' core='' glamour='' exec_js=''
one script 'assets/index-*.js'
one style 'assets/index-*.css'
one font 'assets/*.woff2'
one core 'core/parfait.*.wasm.gz'
one glamour 'core/glamour.*.wasm.gz'
one exec_js 'core/wasm_exec.*.js'

expect GET / 200 "$html" no-cache
expect HEAD / 200 "$html" no-cache
expect GET /index.html 200 "$html" no-cache
expect GET "$script" 200 "$js" "$immutable"
expect GET "$style" 200 'text/css; charset=utf-8' "$immutable"
expect GET "$font" 200 font/woff2 "$immutable"
expect GET "$core" 200 application/gzip "$immutable"
expect GET "$glamour" 200 application/gzip "$immutable"
expect GET "$exec_js" 200 "$js" "$immutable"
expect GET /fonts/OFL.txt 200 'text/plain; charset=utf-8' no-cache

request GET /
etag=$(header ETag)
[ -n "$etag" ] || fail "GET /: no ETag"
expect GET / 304 '' no-cache -H "If-None-Match: $etag"
request GET "$script"
expect GET "$script" 304 '' "$immutable" -H "If-None-Match: $(header ETag)"

expect GET /healthz 200 'text/plain; charset=utf-8' no-store
expect GET /nope 404 'text/plain; charset=utf-8' ''
expect GET /assets/index-AAAAAAAA.js 404 'text/plain; charset=utf-8' ''
expect GET /assets/ 404 'text/plain; charset=utf-8' ''
expect POST / 405 'text/plain; charset=utf-8' ''
[ "$(header Allow)" = 'GET, HEAD' ] || fail "POST /: Allow '$(header Allow)', want 'GET, HEAD'"

# The page at / asks for the script and the style above, relative to itself.
page=$(curl -sS "$base/")
for f in "$script" "$style"; do
  case "$page" in
    *"\".$f\""*) ;;
    *) fail "/ does not load .$f" ;;
  esac
done

# The files whose names carry a hash of their content, worked out here on
# their own as the server should: the files and styles of Vite's manifest,
# and the core's files whose name holds the start of their SHA-256. They are
# immutable; everything else is revalidated.
hashed=$(
  {
    jq -r '.[] | .file, (.css // [])[]' "$site/.vite/manifest.json"
    for f in "$site"/core/*; do
      n=${f##*/}
      if [[ $n =~ ^[a-z_]+\.([0-9a-f]{16})\.(wasm\.gz|js)$ ]] &&
        [ "$(shasum -a 256 < "$f" | cut -c1-16)" = "${BASH_REMATCH[1]}" ]; then
        echo "core/$n"
      fi
    done
  } | sed 's|^|/|' | sort -u
)

# Every file of the site (the manifest is not served): 200, its type (never
# application/octet-stream), and the cache rule above.
expect GET /.vite/manifest.json 404 'text/plain; charset=utf-8' ''
files=0
immutables=0
while IFS= read -r f; do
  path="/${f#"$site"/}"
  want=no-cache
  if grep -qxF "$path" <<<"$hashed"; then
    want=$immutable
    immutables=$((immutables + 1))
  fi
  request HEAD "$path"
  files=$((files + 1))
  [ "$status" = 200 ] || fail "HEAD $path: status $status"
  [ "$(header Cache-Control)" = "$want" ] || fail "HEAD $path: Cache-Control '$(header Cache-Control)', want '$want'"
  case "$(header Content-Type)" in
    '' | application/octet-stream) fail "HEAD $path: Content-Type '$(header Content-Type)'" ;;
  esac
done < <(find "$site" -type f ! -path "$site/.vite/*" | sort)

{
  echo "### The running image"
  echo
  echo "| request | status | Content-Type | Cache-Control |"
  echo "|---|---|---|---|"
  printf '%s\n' "${rows[@]}"
  echo
  echo "Every answer above carries:"
  echo
  echo '```'
  printf '%s\n' "${security[@]}"
  echo '```'
  echo
  echo "All $files files of the site answer 200 with their type; the $immutables whose names carry a hash of their content are immutable, the rest no-cache."
} | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"

if [ "$failed" != 0 ]; then
  echo "the image does not answer as expected (see FAIL above)" >&2
  exit 1
fi
