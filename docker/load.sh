#!/usr/bin/env bash
# Loads the linux/amd64 image of an image archive (the OCI archive the
# release builds, scans and pushes) into Docker as TAG, and checks that the
# loaded image is made of that archive's layers.
#
#   docker/load.sh <image archive (OCI)> <tag>
set -euo pipefail

archive=${1:?usage: docker/load.sh <image archive> <tag>}
tag=${2:?usage: docker/load.sh <image archive> <tag>}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

skopeo copy --override-os linux --override-arch amd64 \
  "oci-archive:$archive" "docker-archive:$work/amd64.tar:$tag" >&2
docker load -i "$work/amd64.tar" >&2

# The layers of the archive's linux/amd64 image, from its config...
mkdir "$work/layout"
tar -xf "$archive" -C "$work/layout"
blob() { echo "$work/layout/blobs/${1/://}"; }
index=$(jq -r '.manifests[0].digest' "$work/layout/index.json")
manifest=$(jq -r '.manifests[] | select(.platform.os == "linux" and .platform.architecture == "amd64") | .digest' "$(blob "$index")")
config=$(jq -r '.config.digest' "$(blob "$manifest")")
want=$(jq -c '.rootfs.diff_ids' "$(blob "$config")")

# ...must be those of the loaded image.
got=$(docker image inspect -f '{{json .RootFS.Layers}}' "$tag")
if [ "$got" != "$want" ]; then
  echo "loaded $tag has layers $got, the archive's linux/amd64 image $want" >&2
  exit 1
fi
echo "loaded the archive's linux/amd64 image ($manifest) as $tag"
