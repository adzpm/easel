#!/usr/bin/env bash
# Pushes an image archive as it is: the OCI archive of the image index that
# the release workflow built and scanned, copied with every platform to REF
# without a rebuild. Prints the digest of what it pushed, and fails unless it
# is the digest the archive holds.
#
#   docker/push.sh <archive> <registry/repository:tag> [skopeo copy options...]
#
# The release runs it against registry.adz.pm; CI runs it against a registry
# on the runner (.github/workflows/ci.yml, release.yml).
set -euo pipefail

archive=${1:?usage: docker/push.sh <archive> <ref> [skopeo copy options...]}
ref=${2:?usage: docker/push.sh <archive> <ref> [skopeo copy options...]}
shift 2

want=$(tar -xOf "$archive" index.json | jq -r '
  if (.manifests | length) == 1 then .manifests[0].digest
  else error("index.json holds \(.manifests | length) manifests, not one") end')

digestfile=$(mktemp)
trap 'rm -f "$digestfile"' EXIT

# --preserve-digests fails rather than push a converted manifest.
skopeo copy --all --preserve-digests --digestfile "$digestfile" "$@" \
  "oci-archive:$archive" "docker://$ref" >&2

got=$(cat "$digestfile")
if [ "$got" != "$want" ]; then
  echo "pushed $got, but the archive holds $want" >&2
  exit 1
fi

echo "$got"
