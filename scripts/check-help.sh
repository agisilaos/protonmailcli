#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
EXPECTED_DIR="${ROOT_DIR}/docs/help"
TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/proton-help-check.XXXXXX")"
trap 'rm -rf "${TMP_DIR}"' EXIT

"${ROOT_DIR}/scripts/update-help.sh" --out-dir "${TMP_DIR}" >/dev/null

if ! diff -ru "${EXPECTED_DIR}" "${TMP_DIR}"; then
  echo "help output drift detected. Remove obsolete pages and run: scripts/update-help.sh" >&2
  exit 1
fi

echo "help snapshots are up to date"
