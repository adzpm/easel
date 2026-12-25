#!/usr/bin/env bash
# Runs the image as the cluster does (read-only, no capabilities, no new
# privileges, its own user) and checks it: the liveness listener, the file
# modes, every file of the site with docker/check.sh, then, if given, a
# command against the running site (the smoke test), and last that SIGTERM
# stops it with exit code 0. The container is removed in the end.
#
#   docker/run-check.sh <image> [command ...]
#
# The site is on http://127.0.0.1:8080/ while the command runs.
set -euo pipefail

image=${1:?usage: docker/run-check.sh <image> [command ...]}
shift
here=$(cd "$(dirname "$0")" && pwd)
name=parfait-check-$$
work=$(mktemp -d)

cleanup() {
  echo "--- the container's log" >&2
  docker logs "$name" >&2 || true
  docker rm -f "$name" >/dev/null 2>&1 || true
  chmod -R u+w "$work" 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT

docker run -d --name "$name" --read-only --cap-drop ALL --security-opt no-new-privileges \
  -p 127.0.0.1:8080:8080 -p 127.0.0.1:8081:8081 "$image" >/dev/null
for _ in $(seq 30); do curl -sf http://127.0.0.1:8080/healthz >/dev/null && break; sleep 1; done
docker exec "$name" parfait-web healthcheck
docker inspect -f 'user {{.Config.User}}, read-only {{.HostConfig.ReadonlyRootfs}}' "$name"

# The liveness listener answers /healthz and nothing else.
curl -sSf http://127.0.0.1:8081/healthz >/dev/null
test "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8081/)" = 404

# Owned by root and writable by no one else: the site's files 0444, its
# directories 0555 (app/web itself 0755, made by COPY), the server 0555.
docker export "$name" > "$work/rootfs.tar"
tar -tvf "$work/rootfs.tar" app/web usr/local/bin/parfait-web | sort -u -k6 > "$work/modes"
awk '
  $6 == "app/web/" { ok = $1 == "drwxr-xr-x" }
  $6 ~ /^app\/web\/.+\/$/ { ok = $1 == "dr-xr-xr-x" }
  $6 ~ /^app\/web\/.*[^\/]$/ { ok = $1 == "-r--r--r--" }
  $6 == "usr/local/bin/parfait-web" { ok = $1 == "-r-xr-xr-x" }
  !ok || $2 != "0/0" { print "unexpected: " $0; bad = 1 }
  END { exit bad }
' "$work/modes"
echo "modes and owners of $(wc -l < "$work/modes" | tr -d ' ') entries: as expected"

tar -xf "$work/rootfs.tar" -C "$work" app/web
"$here/check.sh" http://127.0.0.1:8080/ "$work/app/web"

if [ $# -gt 0 ]; then
  "$@"
fi

# docker stop sends SIGTERM, as Kubernetes does: the server must shut down by
# itself and exit 0.
docker stop -t 15 "$name" >/dev/null
code=$(docker inspect -f '{{.State.ExitCode}}' "$name")
echo "stopped with SIGTERM: exit code $code"
test "$code" = 0
