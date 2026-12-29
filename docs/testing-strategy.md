# Testing and verification

Run the standard checks from a checkout on macOS with the
[project Go toolchain](../RELEASING.md#go-toolchain) and Python 3.9 or newer.
Unix terminal tests use `python3` on `PATH`.

| Command | What it checks |
| --- | --- |
| `make verify` | Full local gate, including session fixtures and isolated smoke |
| `go test ./...` | Package tests and loopback mail workflows |
| `go test -race ./internal/app` | Detect races during overlapping CLI calls and other app tests |
| `make docs-check` | README contract, local references, release commands and generated help |
| `make help-script-test` | Help generation, cleanup, failure cases and executable documentation examples |
| `make session-script-test` | Worktree, review, landing and recovery tooling |
| `make examples-check` | Workbook runner tests and all 80 local exercises |
| `scripts/smoke-agent.sh` | Isolated setup, JSON and plain draft reads, and a send preview |

## Executable examples

[Run the workbook](../examples/README.md) to trace a single local scenario.
The workbook and the setup, draft and preview steps in the smoke check
use the [same sandbox](../examples/sandbox.py). Both build the current source
with the usual Go environment. Each CLI call inside the sandbox has a
30-second timeout, a private home and working directory, explicit configuration
and state, and `PMAIL_USE_LOCAL_STATE=1`. No live mail or Keychain is needed.

The smoke check uses the ID returned by draft creation, verifies JSON and
plain output, and compares state bytes across a simulated send preview.
It then runs a separate help snapshot check outside the sandbox. Help capture
inherits the caller’s environment, selects local or Bridge help for each
page and has no per-command timeout.

## What the tests protect

Go tests live beside the code they exercise. The Python suites in `tests/`
cover documentation and session tooling. JSON fixtures live in `tests/contracts/`.

- `cmd/protonmailcli/` checks process behavior, pipes and terminal prompts.
- `internal/app/` checks argument validation, account selection, confirmations,
  receipt compatibility, pending recovery and batch outcomes.
- `internal/bridge/` uses synthetic messages and loopback peers for IMAP, MIME,
  STARTTLS and implicit SMTP TLS. Tests cover invalid trust, hostname mismatch,
  explicit rejection and lost delivery acknowledgements.
- `internal/store/` exercises permissions, writer locks and checkpoint durability.
- `internal/config/` and `internal/output/` cover TOML precedence and output contracts.

For MIME changes, run `go test ./internal/bridge -run 'TestMIME'` and
`go test ./internal/bridge -run '^$' -bench '^BenchmarkMIMEStream$' -benchmem`.
The benchmark measures decoding and in-memory UID FETCH separately. The
latter includes draining the entire literal, even for an attachment-only
message. Both exclude network and process startup.

When changing command I/O, run the app tests with the race detector.
The concurrency tests give overlapping `Run` calls separate streams and check
that help, batch input, confirmation decisions and warnings stay with the
invocation that owns them.

For changes to command routing or state access, check that a competing writer
blocks a keyed mutation while a preview can still report pending recovery.
`TestPendingSendBatchStateOrdering` checks both paths and verifies that the
account check precedes replay. `TestStateLockReleasedBeforeWritingResult`
checks that rendering starts after the writer releases the lock.

When changing delivery code, verify that a missing acknowledgement cannot
cause a keyed retry to dispatch again. Only an explicit IMAP APPEND rejection
permits SMTP fallback. See [recovery rules](imap-workflows.md).

## Shared fixtures

Choose the fixture closest to the behavior under test.

| Behavior | Fixture |
| --- | --- |
| Local CLI configuration, state and JSON output | [CLI helpers](../internal/app/cli_fixture_test.go) |
| Bridge connection settings for loopback tests | [IMAP endpoint](../internal/app/imap_endpoint_fixture_test.go) |
| Mailbox selection, message reads and draft writes | [IMAP workflow server](../internal/app/imap_workflow_fixture_test.go) |
| Failed or uncertain draft creation | [APPEND fixtures](../internal/app/imap_append_fixture_test.go) |
| SMTP delivery and recovery through the CLI | [SMTP capture](../internal/app/smtp_workflow_fixture_test.go) |
| Individual IMAP commands and synthetic messages | [IMAP exchanges](../internal/bridge/imap_fixture_test.go) |
| SMTP replies, certificates and TLS modes | [SMTP server](../internal/bridge/smtp_fixture_test.go) |

For tests that intercept SMTP or the IMAP reconnect after draft fallback,
give each command its own `mailTransport` and call its `runWorkflow` helper.
An unset operation uses the real Bridge implementation. Use loopback endpoints
and synthetic credentials for those operations. Set up environment variables
before starting concurrent commands. `TestConcurrentDraftFallbackTransports`
checks that overlapping commands keep their own recipients, certificate
policies and destination UIDs.

The [session test runner](../tests/session-script-test.py) sets up the local
repositories for the [list and prune](../tests/session_cleanup_cases.py),
[end](../tests/session_end_cases.py),
[rebase](../tests/session_rebase_cases.py) and [push](../tests/session_push_cases.py)
cases. Run an individual case by its original name.

```bash
python3 tests/session-script-test.py SessionTests.test_end_refuses_a_matching_worktree_created_manually
```

For Keychain workflows, `newKeychainApp` returns an application and its own
in-memory credential store. Use that application for every command in a
scenario, including retries. Set up environment variables before starting
concurrent commands. [Keychain isolation tests](../internal/app/keychain_isolation_test.go)
cover overlapping status reads and loss of credential access after SMTP
accepts a fallback draft.

[Login](../internal/app/keychain_login.go) and [logout](../internal/app/keychain_logout.go)
share [account and configuration checks](../internal/app/keychain_auth.go).
When changing either handler, run the [command tests](../internal/app/keychain_auth_test.go)
and the existing terminal and recovery tests. Verify that previews avoid credential
access, both locks survive through the final state check and failed publication
preserves the reported Keychain outcome. [Status](../internal/app/keychain_status.go)
must never request authorization. [Migration](../internal/app/keychain_migration.go)
checks both source files and retains its own lock order.

[Authentication publication](../internal/app/auth_publication.go) checks the selected
account and the command’s credential outcome before saving state. Run the
[publication tests](../internal/app/auth_publication_test.go) when changing lock
ownership. They verify that configuration contention prevents deletion and
that a conflict after deletion reports the completed credential change while
leaving the previous session state intact.

## Contract fixtures

Run `go test ./internal/app -run TestContractFixtures -v`. The matcher checks
expected object fields, exact array lengths and ordering, and JSON numbers
without converting them to floating point. Each fixture needs a `name` matching
its filename without the extension, an `argv` array without the executable,
and an `expected` object with `exitCode` and a nonempty `stdoutJson` object.
Unknown fixture fields fail the test.

The runner supplies temporary config and state paths and rejects global path
overrides. It preserves argument order, spaces and empty values. Put global flags before the resource, except
when testing invalid placement. Use `stdin` for batch or body input. Set
`expected.stderrEmpty` to require silence or use `stderrContains` and
`stderrNotContains` for diagnostics. Set `expected.stateUnchanged` to compare
the state file byte for byte before and after the command.

Add a fixture for new machine-readable behavior. Keep the
[CLI specification](cli-spec.md) aligned with the implementation and review
fixture changes for compatibility. Separate preview tests check that unsaved
objects omit IDs and timestamps and that previews leave state unchanged.

## Continuous integration

The [release check workflow](../.github/workflows/release-check.yml) runs
`make release-check-ci` on macOS for pull requests, pushes to `main` or
`master`, and manual runs. This includes the local verification gate.
See [development sessions](development-sessions.md) for hooks and landing
and [Releasing](../RELEASING.md) for versioned checks.

## Optional live Bridge test

**This test creates a real draft even when delivery is disabled.** It uses a
temporary CLI configuration, signs in locally, creates a draft addressed to
the test account, searches for it and previews delivery. Use a dedicated test
account and clean up its mailbox manually. The standard verification and CI
gates exclude this test.

Set `PMAIL_E2E_USERNAME` and `PMAIL_E2E_PASSWORD` in a private environment.
The invocation below selects Bridge mode, clears any inherited SMTP password
override so the test uses its own password file, and disables delivery.

```bash
PMAIL_USE_LOCAL_STATE=0 PMAIL_SMTP_PASSWORD= \
PMAIL_E2E_BRIDGE=1 PMAIL_E2E_REAL_SEND=0 \
  go test -tags integration ./internal/app -run '^TestBridgeE2EDraftCreateSearchSend$' -count=1 -v
```

Override the defaults with `PMAIL_E2E_HOST`, `PMAIL_E2E_IMAP_PORT` and
`PMAIL_E2E_SMTP_PORT`. For certificates outside system trust, set
`PMAIL_E2E_TLS_CERT_FILE` to the public PEM path. The temporary configuration
expands `~/` and uses the same trust for IMAP and SMTP. It does not inherit
the regular CLI configuration or select implicit SMTP TLS.

Only `PMAIL_E2E_REAL_SEND=1` enables real SMTP delivery, including fallback
after an explicit APPEND rejection. Without that opt-in, a rejected draft
stops the test. The tagged tests for argument construction, certificate
configuration and fallback policy use isolated fixtures.

## Follow-up source reads

`TestFollowUpFetchesOnlySourceHeaders` checks the requested headers, a
malformed original body, preview, a single draft write, receipt replay and a
changed thread. `go test ./internal/bridge -run '^$' -bench '^BenchmarkFollowUpSource$' -benchmem`
compares full and header-only reads on prebuilt IMAP replies. It measures
the source lookup and decoding, excluding process startup, TLS and draft writes.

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

## Search and IMAP command benchmarks

Run `go test ./internal/app -run '^$' -bench '^BenchmarkSearchRoute$' -benchmem -cpu 1`
to measure help detection, argument validation and dispatch together. Local
search uses empty in-memory state. Bridge cases reject an invalid mailbox
option before credential lookup. These timings exclude network and message
fetching costs.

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

## Filter command benchmarks

Run `go test ./internal/app -run '^$' -bench '^BenchmarkFilter(Route|PreviewCLI)$' -benchmem -cpu 1`.
The route cases include help detection, validation and dispatch against an
in-memory filter with no messages. The CLI case previews filter creation
using a temporary configuration and includes state loading and JSON output.

## Draft command benchmarks

Run `go test ./internal/app -run '^$' -bench '^BenchmarkDraft(Route|PreviewCLI)$' -benchmem -cpu 1`.
The route benchmark includes help detection, validation and dispatch. Local
operations use in-memory drafts. Bridge cases stop at missing credentials,
a completed receipt or a pending batch key. The CLI benchmark previews a
local draft from stdin with temporary configuration and JSON output.

## Message command benchmarks

Run `go test ./internal/app -run '^$' -bench '^BenchmarkMessage(Route|PreviewCLI)$' -benchmem -cpu 1`.
The route benchmark measures help detection, validation and dispatch.
Local cases use synthetic messages, drafts and a one-row stdin manifest.
Bridge cases stop at UID validation or recovery of a pending receipt.
The CLI benchmark previews a confirmed local send with temporary config
and state files and includes JSON output. No case submits mail.

## Authentication and setup benchmarks

Run `go test ./internal/app -run '^$' -bench '^Benchmark(AccountRoute|Setup(Preview|InvalidPort)CLI)$' -benchmem`.
The account cases include help detection, validation and dispatch. File login
reads a temporary password file. Keychain login and migration use previews.
Logout resolves the configuration path and checks confirmation against an
in-memory store. It stops before deleting a credential. File status
provides a flagless comparison. Setup measures the full in-process CLI with
JSON output for a valid preview and a port error before configuration access.
