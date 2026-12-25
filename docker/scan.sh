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

# Trivy reads an OCI layout from a directory, not from the archive.
layout=$(mktemp -d)
report=$(mktemp)
trap 'rm -rf "$layout" "$report"' EXIT
tar -xf "$archive" -C "$layout"

for platform in linux/amd64 linux/arm64; do
  echo "== $platform"
  trivy image --scanners vuln --ignore-unfixed --severity HIGH,CRITICAL --exit-code 1 \
    --platform "$platform" --input "$layout"
  trivy image --quiet --scanners vuln --platform "$platform" --input "$layout" \
    --format json --output "$report"
  scanned=$(jq -r '.Metadata.ImageConfig | "\(.os)/\(.architecture)"' "$report")
  if [ "$scanned" != "$platform" ]; then
    echo "asked Trivy for $platform, it scanned $scanned" >&2
    exit 1
  fi
  echo "$platform: scanned the $scanned image"
done
