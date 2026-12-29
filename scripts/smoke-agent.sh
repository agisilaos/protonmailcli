#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT
BIN_PATH="${TMP_DIR}/protonmailcli-smoke"

echo "[smoke] build binary"
go build -o "${BIN_PATH}" ./cmd/protonmailcli

echo "[smoke] check setup, draft round trip and simulated send preview"
python3 -B "${ROOT_DIR}/examples/smoke.py" "${BIN_PATH}"

echo "[smoke] verify help snapshots"
"${ROOT_DIR}/scripts/check-help.sh" >/dev/null

echo "agent smoke checks passed"
