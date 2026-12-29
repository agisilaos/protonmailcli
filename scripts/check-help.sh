#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
EXPECTED_DIR="${ROOT_DIR}/docs/help"
TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/proton-help-check.XXXXXX")"
trap 'rm -rf "${TMP_DIR}"' EXIT

"${ROOT_DIR}/scripts/update-help.sh" --out-dir "${TMP_DIR}" >/dev/null

drift=0
for actual in "${TMP_DIR}"/*.txt; do
  expected="${EXPECTED_DIR}/${actual##*/}"
  if [[ -L "$expected" ]]; then
    echo "expected a regular snapshot file: $expected" >&2
    drift=1
  elif [[ ! -f "$expected" ]]; then
    echo "missing help page: $expected" >&2
    drift=1
  elif ! diff -u "$expected" "$actual"; then
    drift=1
  fi
done
for expected in "${EXPECTED_DIR}"/*.txt; do
  if [[ ( -L "$expected" || -f "$expected" ) && ! -f "${TMP_DIR}/${expected##*/}" ]]; then
    echo "obsolete help page: $expected" >&2
    drift=1
  fi
done
if [[ "$drift" != 0 ]]; then
  echo "help output drift detected. Remove obsolete pages and run: scripts/update-help.sh" >&2
  exit 1
fi

echo "help snapshots are up to date"
