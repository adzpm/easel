#!/usr/bin/env bash
# Pushes an image archive as it is: the OCI archive of the image index that
# the release workflow built and scanned, copied with every platform to REF
# without a rebuild. Refuses an archive whose index is not DIGEST, fails
# unless what it pushed is DIGEST, and prints it.
#
#   docker/push.sh <archive> <registry/repository:tag> <digest> [skopeo copy options...]
#
# The release runs it against registry.adz.pm, with the digest the scan job
# reported as a job output; CI runs it against a registry on the runner
# (.github/workflows/ci.yml, release.yml).
set -euo pipefail

usage='usage: docker/push.sh <archive> <ref> <digest> [skopeo copy options...]'
archive=${1:?$usage}
ref=${2:?$usage}
want=${3:?$usage}
shift 3

held=$(tar -xOf "$archive" index.json | jq -r '
  if (.manifests | length) == 1 then .manifests[0].digest
  else error("index.json holds \(.manifests | length) manifests, not one") end')
if [ "$held" != "$want" ]; then
  echo "the archive holds $held, not $want" >&2
  exit 1
fi

digestfile=$(mktemp)
trap 'rm -f "$digestfile"' EXIT

# --preserve-digests fails rather than push a converted manifest.
skopeo copy --all --preserve-digests --digestfile "$digestfile" "$@" \
  "oci-archive:$archive" "docker://$ref" >&2

got=$(cat "$digestfile")
if [ "$got" != "$want" ]; then
  echo "pushed $got, not $want" >&2
  exit 1
fi

echo "$got"
