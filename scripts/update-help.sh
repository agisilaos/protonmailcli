#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
OUT_DIR="${ROOT_DIR}/docs/help"
SNAPSHOT_LIST="${ROOT_DIR}/scripts/help-snapshots.txt"

usage() {
  printf 'Usage: scripts/update-help.sh [--out-dir <path>]\n'
}
while [[ $# -gt 0 ]]; do
  case "$1" in
    --out-dir)
      [[ -n "${2:-}" ]] || { usage >&2; exit 2; }
      OUT_DIR="$2"
      shift 2
      ;;
    -h|--help) usage; exit 0 ;;
    *) printf 'error: unknown argument: %s\n' "$1" >&2; usage >&2; exit 2 ;;
  esac
done

cd "${ROOT_DIR}"
[[ -d cmd/protonmailcli ]] || { echo "error: expected command package at cmd/protonmailcli" >&2; exit 1; }
WORK_DIR="$(mktemp -d "${TMPDIR:-/tmp}/proton-help.XXXXXX")"
trap 'rm -rf "${WORK_DIR}"' EXIT
BIN_PATH="${WORK_DIR}/protonmailcli-help"
export GOCACHE="${WORK_DIR}/gocache"
mkdir -p "${OUT_DIR}"
go build -o "${BIN_PATH}" ./cmd/protonmailcli

python3 "${ROOT_DIR}/scripts/capture-help.py" "${BIN_PATH}" "${SNAPSHOT_LIST}" "${OUT_DIR}"

echo "Updated help snapshots in ${OUT_DIR}"
