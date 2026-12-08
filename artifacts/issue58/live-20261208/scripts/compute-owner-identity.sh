#!/usr/bin/env bash
# Recompute the env-openamsm build patch identity with the exact algorithm of
# scripts/build.sh (source tree hash + ordered patch names + patch bytes).
# Usage: compute-owner-identity.sh <env-root> [patch-file ...]
# With no patch arguments the committed patches/openamsm/*.patch set is used
# (sorted by filename).
set -euo pipefail

ENVROOT="${1:?env root required}"
shift || true

source "$ENVROOT/scripts/lib/paths.sh"
source "$ENVROOT/scripts/lib/host.sh"

source_identity="$(python3 "$ENVROOT/scripts/hash_upstream_tree.py" "$SOURCE_ROOT" \
  | awk '/^tree_sha256:/ {print $2}')"

patch_files=""
if (($#)); then
  patch_files="$(printf '%s\n' "$@")"
else
  patch_files="$(host_sorted_patch_files "$ENVROOT/patches/openamsm")"
fi

patch_identity="$(
  {
    printf '%s\n' "$source_identity"
    while IFS= read -r patch_file; do
      [[ -n "$patch_file" ]] || continue
      printf 'patch:%s\n' "$(basename "$patch_file")"
      cat "$patch_file"
    done <<< "$patch_files"
  } | host_sha256_stdin
)"

printf 'source.tree_sha256=%s\n' "$source_identity"
printf 'patch_identity=%s\n' "$patch_identity"
