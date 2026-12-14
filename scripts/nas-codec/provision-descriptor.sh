#!/usr/bin/env bash
# Provision the pinned CA NAS FileDescriptorSet for the Phase B engine tests.
#
# The ProtoBuf NAS schema lives in ca-schemas PR #39 / PR #40. Those PRs are
# OPEN / Draft, unregistered and unpublished with rights_status=review-required.
# The descriptor set is therefore NOT committed to this repository and is NOT a
# released Schema Package. This script fetches the descriptor artifact from the
# exact commit the Phase B engine was validated against and verifies its SHA-256
# against the pinned identity record. A digest mismatch is a hard failure: the
# engine must never run against an unverified schema.
#
# Usage:
#   scripts/nas-codec/provision-descriptor.sh <output-file>
#
# Environment overrides (the defaults are the pinned Phase B identity):
#   NAS_SCHEMA_COMMIT       ca-schemas commit (default: PR #40 head ca77838e...)
#   NAS_DESCRIPTOR_SHA256   expected descriptor SHA-256 (default: 3de8e1eb...)
#   NAS_SCHEMA_RAW_BASE     raw content base URL
set -euo pipefail

output="${1:?usage: provision-descriptor.sh <output-file>}"
commit="${NAS_SCHEMA_COMMIT:-ca77838eec86ca7e130afec888aa9285a4ed7be6}"
expected_sha="${NAS_DESCRIPTOR_SHA256:-3de8e1eb0182d4294b7fdf9ada8fd2c2cb21e61b70ad15642f11901975d58658}"
raw_base="${NAS_SCHEMA_RAW_BASE:-https://raw.githubusercontent.com/odango-chan/ca-schemas}"

url="${raw_base}/${commit}/packages/ca/protocol/nas/v1/evidence/nas_schema.descriptor.pb"
mkdir -p "$(dirname "$output")"
echo "fetching pinned NAS schema descriptor: ${url}"
curl -fsSL --retry 3 --retry-delay 2 --max-time 120 -o "$output" "$url"

if command -v sha256sum >/dev/null 2>&1; then
  actual_sha="$(sha256sum "$output" | cut -d' ' -f1)"
else
  actual_sha="$(shasum -a 256 "$output" | cut -d' ' -f1)"
fi

if [ "$actual_sha" != "$expected_sha" ]; then
  echo "FAIL: descriptor SHA-256 mismatch" >&2
  echo "  expected: $expected_sha" >&2
  echo "  actual:   $actual_sha" >&2
  echo "  source:   $url" >&2
  exit 1
fi

echo "OK: pinned NAS descriptor verified"
echo "  path:   $output"
echo "  commit: $commit"
echo "  sha256: $actual_sha"
echo "  note:   development-only artifact; ca-schemas PR #39/#40 remain unpublished"
