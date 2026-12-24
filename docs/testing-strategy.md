# Testing Strategy

This document describes the current test strategy and release gates.

## Goals

- Guarantee stable machine contracts (`--json`, `--plain`).
- Prevent unsafe send behavior in automation.
- Verify deterministic exit codes and stderr/stdout separation.
- Ensure config/env/flag precedence remains predictable.

## Test layers

### 1) Unit tests

Scope:

- argument parsing and validation
- config loading and precedence
- output renderer (human/json/plain)
- confirmation policy evaluator
- idempotency key handling logic

On Unix, a named-pipe fixture checks that `auth login` and `doctor` reject a
nonregular password file without blocking.

### 2) Contract tests

Scope:

- exact JSON shapes for representative commands
- exact exit codes for core error classes
- deterministic error taxonomy fields (`error.category`, `error.retryable`)
- exact non-interactive safety behavior

Method:

- golden fixtures in `tests/contracts/*.json`
- compare normalized JSON output to fixture snapshots
- executed by `TestContractFixtures` in `internal/app/contracts_test.go`
- fixture command strings are normalized for CLI global flag placement
- fixtures may provide `stdin` payloads for `--stdin` command coverage

### 3) Integration tests (Bridge mocked)

Scope:

- draft create/update/list/get/delete flows
- message send flow with confirm token
- tag/filter/search flows

Method:

- local fake Bridge adapter with deterministic responses
- verify generated adapter requests and returned state changes

`TestDialIMAPRejectsInvalidServerCertificateBeforeLogin` exercises the real IMAP
STARTTLS handshake against local certificates with an untrusted issuer or wrong
hostname. It supplies no credentials and requires a certificate verification
error before any LOGIN command. Trusted local workflow fixtures cover the
successful path.

### 4) End-to-end tests (real Bridge, optional CI stage)

Scope:

- auth/login status
- draft create/send in a dedicated test account

Constraints:

- isolated mailbox/account
- replay-safe idempotency keys
- cleanup job after each run

Current gated E2E entrypoint:

- `go test -tags integration ./internal/app -run TestBridgeE2EDraftCreateSearchSend -v`
- requires: `PMAIL_E2E_BRIDGE=1`, `PMAIL_E2E_USERNAME`, `PMAIL_E2E_PASSWORD`
- optional: `PMAIL_E2E_HOST`, `PMAIL_E2E_IMAP_PORT`, `PMAIL_E2E_SMTP_PORT`, `PMAIL_E2E_TLS_CERT_FILE`, `PMAIL_E2E_REAL_SEND=1`

Set `PMAIL_E2E_TLS_CERT_FILE` to the trusted public CA/certificate PEM when Bridge
uses a certificate outside system trust. The E2E setup saves this path (expanding
`~/`) in its temporary config for IMAP and SMTP; it does not copy the normal CLI
config or disable TLS verification. The local
`TestBridgeE2EExplicitCertificateConfiguration` test covers this setup without
connecting to Bridge. Without `PMAIL_E2E_REAL_SEND=1`, the test creates its
draft through IMAP and previews the send. If IMAP rejects the draft, the test
stops before SMTP fallback. The tagged `TestBridgeE2EFallbackRequiresExplicitRealSend`
test exercises both opt-in settings against a loopback IMAP peer and fake SMTP.

## Required invariants

- stdout contains only result payload.
- stderr contains only diagnostics/errors/progress.
- `--json` emits exactly one JSON object.
- non-TTY `message send` without confirm token exits `7`.
- `--dry-run` never mutates remote or local persistent state.

## Critical test matrix

1. `draft create --json` returns valid envelope and `ok=true`.
2. `message send --no-input` without `--confirm-send` exits `7`.
3. `message send --no-input --confirm-send <id>` succeeds.
4. `message send --dry-run` does not send and returns planned action.
5. missing required fields in batch manifests exit `2` with `validation_error`.
6. unknown draft id exits `5`.
7. idempotency payload mismatch exits `6`.
8. bridge timeout exits `4`.
9. `search messages --plain` is parseable and stable field order.
10. `tag add` on existing tag is idempotent (`changed=false`, exit `0`).
11. IMAP draft create falls back correctly when APPEND fails.
12. Invalid `--after/--before` or `--since-id` values fail with exit `2`.
13. local batch parity contracts (`draft create-many`, `message send-many`) stay aligned with machine output expectations.
14. path telemetry fields (`createPath`, `sendPath`) remain present in contract fixtures.
15. `mailbox resolve --name <id>` returns canonical mailbox metadata and deterministic match strategy.

## Directory layout

Go tests live beside the code they exercise, one package at a time. Only the
declarative contract fixtures sit under `tests/`.

```text
internal/app/          command dispatch, batch, recovery and contract tests
internal/bridge/        IMAP, SMTP and TLS tests against in-process peers
internal/store/         state persistence, locking and durability tests
internal/config/        TOML precedence and validation tests
internal/output/        envelope, stream and exit-code tests
cmd/protonmailcli/      process-boundary tests (pipes, prompts, terminals)
tests/contracts/        executable JSON fixtures run by TestContractFixtures
```

Integration and end-to-end coverage is selected by environment opt-in rather
than by directory. Bridge end-to-end tests live in
`internal/app/bridge_e2e_test.go` and skip unless `PMAIL_E2E_BRIDGE=1`;
a real send additionally requires `PMAIL_E2E_REAL_SEND=1`, and trusting a
Bridge certificate requires `PMAIL_E2E_TLS_CERT_FILE`.

## CI gates

One required gate runs on pull requests and on pushes to `master`:
`.github/workflows/release-check.yml` executes `make release-check-ci` on
`macos-latest` with the Go toolchain pinned to match `go.mod`. That target
reaches the same `make verify` path as a local run, so formatting, vet, unit
and mocked-integration tests, the executable contract fixtures, help and
session script fixtures, the docs contract, the docs-reality check,
help-snapshot drift and the isolated local-state agent smoke run are all
enforced by the single gate.

Two hooks run earlier, per commit rather than per push: `pre-commit` checks
staged whitespace, Go formatting and the docs-reality check, and `commit-msg`
requires a blank line after the subject. Install them with
`python3 -B scripts/install-hooks.py`.

Bridge end-to-end tests against a real Bridge are not part of CI. They run
locally on request, with credentials and certificate trust supplied by the
operator.

## Release criteria for v1

- all required gates green
- no breaking change to JSON contract fixtures
- exit code table matches `docs/cli-spec.md`

## Running contract tests locally

```bash
go test ./internal/app -run TestContractFixtures -v
```

The local draft, tag, and filter creation-preview fixtures check the nested
proposed properties and plan metadata in the JSON envelope, including a resolved
stdin draft body. The fixture matcher checks expected fields; the app preview
tests separately check that previews omit unsaved IDs and timestamps and leave
state unchanged.

## Receipt benchmarks

Create state inside each subbenchmark with `newReceiptBenchmarkState`. It
starts with 100 unrelated receipts. Seed only the replay or conflict records
the case needs. Keep fixture writes outside `b.Loop`. Full local previews
time the CLI reading the files, including every receipt in the state file.

`TestReceiptLookupMissDoesNotAllocate` covers empty and fresh keys. Keep
the lookup itself allocation-free with inputs prepared before measurement.
Replay and recovery tests also check that a stored failure survives a retry
and that only a payload mismatch can trigger legacy mailbox matching.

`BenchmarkReceiptCheckpoint` measures draft and send receipts with in-memory
checkpoints. The complete cases reserve and finish a key with an 8 KiB body.
The pending cases read an unfinished receipt and check its recovery error.
These measurements exclude disk writes and remote dispatch.

Compare a suite run with a single case in a separate process to catch
state leaking between cases. Check bytes and allocations per operation
alongside timing, which can vary with machine load.

```sh
go test ./internal/app -run '^$' -bench '^Benchmark(BatchReceipt|DraftLookup|BridgeReceipt|LocalSend|FollowReceipt|ReceiptCheckpoint)$' -benchmem -cpu 1
go test ./internal/app -run '^$' -bench '^BenchmarkFollowReceipt$/^full512$' -benchmem -cpu 1
```

## IMAP command benchmarks

Run `go test ./internal/app -run '^$' -bench '^BenchmarkIMAPCommand$' -benchmem -cpu 1`
to measure command dispatch and flag parsing through the first offline
outcome. The fixtures use an invalid message ID, pending send and follow-up
receipts, and a completed draft receipt. They bypass disk state loading
and stop before any Bridge connection. Use the mock-server tests to check
connection handling and protocol behavior.

Run `go test ./internal/app -run '^$' -bench '^BenchmarkIMAPDraft(Batch|Fallback)$' -benchmem -cpu 1`
to measure replay from a ten-item manifest and draft creation with fake
IMAP and SMTP clients. The fallback cases check that an explicit APPEND
rejection triggers one send and a move. A successful or uncertain APPEND
must trigger neither. Timings exclude network latency.

## Agent contract workflow

For agent-safe releases:

1. Add/update fixture(s) in `tests/contracts/*.json` for the scenario.
2. Run `go test ./internal/app -run TestContractFixtures -v`.
3. Treat fixture failures as contract breaks unless intentionally migrated.
4. Run `scripts/release-check.sh` before tagging a release.
