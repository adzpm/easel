#!/usr/bin/env bash
# Scans each platform of the image archive with Trivy and fails on a fixable
# HIGH or CRITICAL vulnerability. Checks that what Trivy scanned for a
# platform is the image of that platform.
#
#   docker/scan.sh <image archive (OCI)>
#
# The release runs it on the archive it pushes; CI on the same build.
set -euo pipefail

archive=${1:?usage: docker/scan.sh <image archive>}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/layout"
tar -xf "$archive" -C "$work/layout"

# The archive's index.json names one image index, which lists a manifest per
# platform. Trivy scans the first image of a layout whatever --platform says,
# so each platform gets a layout of its own: the same blobs, an index.json
# that names only that platform's manifest.
index=$(jq -r '.manifests | if length == 1 and .[0].mediaType == "application/vnd.oci.image.index.v1+json"
  then .[0].digest else error("index.json does not name one image index") end' "$work/layout/index.json")

for platform in linux/amd64 linux/arm64; do
  echo "== $platform"
  dir="$work/${platform//\//-}"
  mkdir "$dir"
  ln -s "$work/layout/blobs" "$dir/blobs"
  cp "$work/layout/oci-layout" "$dir/"
  jq --arg os "${platform%/*}" --arg arch "${platform#*/}" '
    [.manifests[] | select(.platform.os == $os and .platform.architecture == $arch)]
    | if length == 1 then {schemaVersion: 2, manifests: .} else error("\(length) manifests for \($os)/\($arch)") end
  ' "$work/layout/blobs/${index/://}" > "$dir/index.json"

  trivy image --scanners vuln --ignore-unfixed --severity HIGH,CRITICAL --exit-code 1 --input "$dir"
  trivy image --quiet --scanners vuln --input "$dir" --format json --output "$work/report.json"
  scanned=$(jq -r '.Metadata.ImageConfig | "\(.os)/\(.architecture)"' "$work/report.json")
  if [ "$scanned" != "$platform" ]; then
    echo "asked Trivy for $platform, it scanned $scanned" >&2
    exit 1
  fi
  echo "$platform: scanned the $scanned image"
done
