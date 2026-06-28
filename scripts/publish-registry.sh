#!/usr/bin/env bash
# Publish a terraform-provider-firefly-iii release to the self-hosted
# Terraform Provider Registry at gs://${GCS_BUCKET}, served as
# https://terraform.quanianitis.com via Cloudflare.
#
# Inputs (env vars; all required):
#   GCS_BUCKET           e.g. quanianitis-terraform-provider
#   REGISTRY_HOSTNAME    e.g. terraform.quanianitis.com
#   NAMESPACE            e.g. ian-cq
#   PROVIDER_TYPE        e.g. firefly-iii
#   VERSION              semver without the leading "v", e.g. 0.1.0
#   GPG_KEY_ID           short or long key id used by goreleaser to sign
#   GPG_ASCII_ARMOR_PATH path to an ASCII-armored public key file
#
# Inputs (positional):
#   $1  dist/ directory produced by goreleaser (default: ./dist)
#
# Outputs to GCS:
#   gs://${GCS_BUCKET}/downloads/v${VERSION}/<all artifacts>
#   gs://${GCS_BUCKET}/v1/providers/${NAMESPACE}/${PROVIDER_TYPE}/versions
#   gs://${GCS_BUCKET}/v1/providers/${NAMESPACE}/${PROVIDER_TYPE}/${VERSION}/download/${os}/${arch}
#
# Each "JSON-like" object (versions, download/*) is uploaded with
# Content-Type: application/json so the Terraform CLI accepts it.
#
# The versions index is read-modify-written: we fetch the current copy
# from GCS, merge in this release's entry (replacing if the version
# already exists), and push it back. First release just creates it.
#
# Requires: gsutil, jq, sha256sum (from coreutils).

set -euo pipefail

DIST="${1:-./dist}"

: "${GCS_BUCKET:?GCS_BUCKET is required}"
: "${REGISTRY_HOSTNAME:?REGISTRY_HOSTNAME is required}"
: "${NAMESPACE:?NAMESPACE is required}"
: "${PROVIDER_TYPE:?PROVIDER_TYPE is required}"
: "${VERSION:?VERSION is required (no leading v)}"
: "${GPG_KEY_ID:?GPG_KEY_ID is required}"
: "${GPG_ASCII_ARMOR_PATH:?GPG_ASCII_ARMOR_PATH is required}"

if [[ ! -d "$DIST" ]]; then
  echo "dist directory not found: $DIST" >&2
  exit 1
fi

if [[ ! -f "$GPG_ASCII_ARMOR_PATH" ]]; then
  echo "GPG public key not found: $GPG_ASCII_ARMOR_PATH" >&2
  exit 1
fi

PROJECT_NAME="terraform-provider-${PROVIDER_TYPE}"
SHA_FILE="${DIST}/${PROJECT_NAME}_${VERSION}_SHA256SUMS"
SIG_FILE="${SHA_FILE}.sig"

for f in "$SHA_FILE" "$SIG_FILE"; do
  if [[ ! -f "$f" ]]; then
    echo "missing expected artifact: $f" >&2
    exit 1
  fi
done

# Cache the ASCII-armored public key into a JSON-safe string once.
ASCII_ARMOR_JSON=$(jq -Rs . < "$GPG_ASCII_ARMOR_PATH")

# Base URL for download_url / shasums_url. Note: GCS website hosting
# serves objects under the same path layout we upload to.
BASE_URL="https://${REGISTRY_HOSTNAME}"
DOWNLOAD_PREFIX="${BASE_URL}/downloads/v${VERSION}"

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

# --- 1. Upload every release artifact under /downloads/v${VERSION}/. ---
#
# We upload everything in dist/ that is a real release artifact: the
# zips, the checksums, the signature. Skip goreleaser's metadata.json
# and per-build directories.
echo "==> Uploading release artifacts to gs://${GCS_BUCKET}/downloads/v${VERSION}/"
shopt -s nullglob
ARTIFACTS=(
  "${DIST}/${PROJECT_NAME}_${VERSION}"_*.zip
  "$SHA_FILE"
  "$SIG_FILE"
)
shopt -u nullglob

for art in "${ARTIFACTS[@]}"; do
  fname=$(basename "$art")
  echo "    + $fname"
  gsutil -h "Cache-Control:public, max-age=300" \
    cp "$art" "gs://${GCS_BUCKET}/downloads/v${VERSION}/${fname}"
done

# --- 2. Build per-platform download JSONs from SHA256SUMS. ---
#
# SHA256SUMS lines are "<sha256>  <filename>". For each platform zip,
# emit the registry's download response.
echo "==> Generating per-platform download JSONs"

PLATFORMS_JSON='[]'
while read -r sha fname; do
  # Only consider the platform zips, not the manifest or any side files.
  if [[ ! "$fname" =~ ^${PROJECT_NAME}_${VERSION}_([a-z0-9]+)_([a-z0-9]+)\.zip$ ]]; then
    continue
  fi
  os="${BASH_REMATCH[1]}"
  arch="${BASH_REMATCH[2]}"

  download_json=$(jq -n \
    --arg os "$os" \
    --arg arch "$arch" \
    --arg filename "$fname" \
    --arg download_url "${DOWNLOAD_PREFIX}/${fname}" \
    --arg shasums_url "${DOWNLOAD_PREFIX}/$(basename "$SHA_FILE")" \
    --arg shasums_signature_url "${DOWNLOAD_PREFIX}/$(basename "$SIG_FILE")" \
    --arg shasum "$sha" \
    --arg key_id "$GPG_KEY_ID" \
    --argjson ascii_armor "$ASCII_ARMOR_JSON" \
    '{
      protocols: ["6.0"],
      os: $os,
      arch: $arch,
      filename: $filename,
      download_url: $download_url,
      shasums_url: $shasums_url,
      shasums_signature_url: $shasums_signature_url,
      shasum: $shasum,
      signing_keys: {
        gpg_public_keys: [
          {
            key_id: $key_id,
            ascii_armor: $ascii_armor
          }
        ]
      }
    }')

  dest_path="v1/providers/${NAMESPACE}/${PROVIDER_TYPE}/${VERSION}/download/${os}/${arch}"
  local_dest="${WORK}/${dest_path}"
  mkdir -p "$(dirname "$local_dest")"
  echo "$download_json" > "$local_dest"

  PLATFORMS_JSON=$(jq --arg os "$os" --arg arch "$arch" \
    '. + [{os: $os, arch: $arch}]' <<<"$PLATFORMS_JSON")
done < "$SHA_FILE"

if [[ "$(jq 'length' <<<"$PLATFORMS_JSON")" == "0" ]]; then
  echo "ERROR: no platform zips matched in $SHA_FILE" >&2
  exit 1
fi

echo "==> Uploading per-platform download JSONs"
find "${WORK}/v1" -type f | while read -r f; do
  rel="${f#$WORK/}"
  echo "    + $rel"
  gsutil -h "Content-Type:application/json" \
    -h "Cache-Control:public, max-age=300" \
    cp "$f" "gs://${GCS_BUCKET}/${rel}"
done

# --- 3. Merge new release into the versions index. ---
#
# Schema (Terraform Provider Registry Protocol):
#   { "versions": [ { "version", "protocols", "platforms": [...] } ] }
echo "==> Updating versions index"
VERSIONS_PATH="v1/providers/${NAMESPACE}/${PROVIDER_TYPE}/versions"
CURRENT_INDEX="${WORK}/versions.current.json"

if gsutil -q stat "gs://${GCS_BUCKET}/${VERSIONS_PATH}"; then
  gsutil cp "gs://${GCS_BUCKET}/${VERSIONS_PATH}" "$CURRENT_INDEX"
else
  echo '{"versions":[]}' > "$CURRENT_INDEX"
fi

NEW_ENTRY=$(jq -n \
  --arg version "$VERSION" \
  --argjson platforms "$PLATFORMS_JSON" \
  '{version: $version, protocols: ["6.0"], platforms: $platforms}')

UPDATED_INDEX="${WORK}/versions.updated.json"
jq --argjson new "$NEW_ENTRY" --arg version "$VERSION" '
  .versions = (
    (.versions // []) | map(select(.version != $version)) + [$new]
    | sort_by(.version)
  )
' "$CURRENT_INDEX" > "$UPDATED_INDEX"

echo "    new index has $(jq '.versions | length' "$UPDATED_INDEX") version(s)"
gsutil -h "Content-Type:application/json" \
  -h "Cache-Control:public, max-age=60" \
  cp "$UPDATED_INDEX" "gs://${GCS_BUCKET}/${VERSIONS_PATH}"

# --- 4. Ensure .well-known/terraform.json exists. ---
#
# Idempotent: this file's content doesn't change between releases, but
# uploading it on every release means a fresh bucket is self-bootstrapping.
echo "==> Ensuring service discovery doc is present"
WELL_KNOWN="${WORK}/.well-known/terraform.json"
mkdir -p "$(dirname "$WELL_KNOWN")"
echo '{"providers.v1":"/v1/providers/"}' > "$WELL_KNOWN"
gsutil -h "Content-Type:application/json" \
  -h "Cache-Control:public, max-age=3600" \
  cp "$WELL_KNOWN" "gs://${GCS_BUCKET}/.well-known/terraform.json"

echo
echo "Release v${VERSION} published."
echo "Service discovery: ${BASE_URL}/.well-known/terraform.json"
echo "Versions index:    ${BASE_URL}/${VERSIONS_PATH}"
echo "Sample provider source:"
echo "    ${REGISTRY_HOSTNAME}/${NAMESPACE}/${PROVIDER_TYPE}"
