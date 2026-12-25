# protonmailcli

Search Proton Mail, manage drafts and send messages from the terminal through
Proton Mail Bridge. Use human-readable output for interactive work or JSON for
scripts. Filters operate on local state only.

## Install

On macOS, install with Homebrew.

```bash
brew tap agisilaos/tap
brew install protonmailcli
protonmailcli --version
```

To build from a checkout with [Go](RELEASING.md#go-toolchain), run `go build -o protonmailcli ./cmd/protonmailcli`.
Use `./protonmailcli` for that binary. The quick start uses the installed command.
The automation recipes use the checkout binary. If you installed via Homebrew,
replace `./protonmailcli` with `protonmailcli` in those recipes.

## Setup

Start Bridge and find the host, ports, username and Bridge password for your
account. Keep your Proton account password out of the CLI. On macOS builds
with cgo, a new interactive setup defaults to **macOS Keychain**. Enter the
Bridge password at the hidden prompt. For file mode, use
`--credential-store file` and supply a private password file outside the repository.

Setup writes a new configuration. For an existing installation, review
[configuration and credentials](docs/config-and-security.md) before rerunning it.

**SMTP security.** If Bridge uses SSL/TLS, look for `smtp-implicit-tls` in
`protonmailcli setup --help`. On a supported build, enter `1025 implicit` at the
SMTP port prompt, substituting your port. For non-interactive setup, add
`--smtp-implicit-tls`. For an existing config set `smtp_implicit_tls = true`
under `[bridge]`. The default remains STARTTLS.

```bash
protonmailcli setup --interactive
protonmailcli --json doctor
protonmailcli --json mailbox list
```

`doctor` checks local prerequisites. Builds with implicit TLS support also
verify IMAP and SMTP TLS without logging in. Use `mailbox list` to check authenticated access.
For certificate errors, see [Bridge trust and transport](docs/config-and-transport.md).

### Move a password file to Keychain

Check the selected username and Bridge ports in the preview. Substitute your
username in the next command. Migration keeps the original password file.

```bash
protonmailcli bridge account list
protonmailcli --dry-run auth migrate --to keychain
protonmailcli --expect-account user@example.invalid auth migrate --to keychain
protonmailcli auth status
```

Use `auth login` to rotate a password. In Keychain mode, `auth logout` asks
before removing the selected account's saved password. See
[Keychain setup and recovery](docs/config-and-security.md#macos-keychain).

## Usage

Place global flags before the command. Use `protonmailcli --help` for the
command list or `protonmailcli draft create --help` for individual flags.
Help works offline.

### Find mail

```bash
protonmailcli --json mailbox resolve --name "All Mail"
protonmailcli --json search messages --query invoice --limit 25
protonmailcli --json search drafts --query sync
protonmailcli --json draft list
```

Use the returned `data.nextCursor` with `--cursor` for the next page. Keep
the same search criteria. Stop when the cursor is empty or absent.

### IMAP draft identity and diagnostics

Pass the ID from `draft list` directly to `draft get`, `draft delete`, or `message send`.
If the CLI reports an ambiguous older receipt, use its `message get` command
for each candidate mailbox. Compare the recipients, subject, and body before
choosing the intended draft. The listing covers only the selected Drafts folder.

Keep the exact mailbox name and UID in each returned ID. Refresh IDs after
recreating a mailbox. If creation is uncertain, keep your state and keys,
inspect the original destination and check both INBOX and Drafts if SMTP fallback
was attempted. A failed move can leave the copy in INBOX. Confirm absence before
replacing any draft. See [draft recovery](docs/imap-workflows.md#draft-creation-and-recovery).

### Compose and preview

Preview a draft without saving it. Remove `--dry-run` to create it.

```bash
protonmailcli --json --dry-run draft create --to alice@example.com \
  --subject "Weekly sync" --body "Status update"
```

Create a threaded follow-up draft from an existing message. Replace the
example ID with one returned by search.

```bash
./protonmailcli --json --no-input message follow-up \
  --message-id imap:Sent:845 \
  --body "Quick follow-up on this thread."
```

Preview delivery with the same draft ID in both arguments. The default
non-interactive policy requires confirmation. Review the recipients, subject
and body before sending. A preview may read Bridge.

```bash
protonmailcli --json --no-input --dry-run message send \
  --draft-id imap-v2:Drafts:123 --confirm-send imap-v2:Drafts:123
```

### Automate safely

- Use `--json --no-input` and check both the exit status and the result.
  Exit 10 means partial success. Inspect each batch row before retrying.
- Pin the account with `--expect-account` and preserve the same state file.
  A preview reserves no keys. An unkeyed operation has no durable replay protection.
- If delivery is uncertain, reconcile the outcome before another attempt.
  A missing response does not prove that the server rejected the message.
- See the [CLI specification](docs/cli-spec.md) for output fields, errors,
  exit codes and shell completion.

**Recommended agent sequence for “find and send draft”**

Use Bash and Python 3. Replace `KAOS` with your search text. Set `BRIDGE_CONFIG` and `BRIDGE_STATE`
to the absolute paths for the intended Bridge instance, `BRIDGE_PROFILE` to
its profile, and `BRIDGE_ACCOUNT` to its exact username. Refine the search
until one draft matches, then review its recipients and body.

```bash
unset draft_id reviewed_context
reviewed_context=(--config "${BRIDGE_CONFIG:?Set the absolute config path}"
                 --state "${BRIDGE_STATE:?Set the absolute state path}"
                 --profile "${BRIDGE_PROFILE:?Set the Bridge profile}"
                 --expect-account "${BRIDGE_ACCOUNT:?Set the intended Bridge username}") &&
search_result=$(./protonmailcli --json --no-input "${reviewed_context[@]}" search drafts --query "KAOS") &&
candidate_id=$(python3 -c 'import json, sys
data = json.load(sys.stdin)["data"]
if len(data["drafts"]) != 1 or data.get("total", 1) != 1:
    sys.exit("Refine the search until exactly one draft matches")
print(data["drafts"][0]["id"])' <<< "$search_result") &&
  ./protonmailcli --json --no-input "${reviewed_context[@]}" draft get --draft-id "$candidate_id" &&
  ./protonmailcli --json --no-input "${reviewed_context[@]}" --dry-run message send --draft-id "$candidate_id" --confirm-send "$candidate_id" &&
  draft_id=$candidate_id
```

After reviewing the preview, send that same draft from the same shell. The send stops
if the effective Bridge username has changed. The saved options keep the same
config, state, and profile if the shell defaults change.

```bash
: "${draft_id:?Select and preview a draft first}" "${reviewed_context[0]:?Restore the reviewed context first}" &&
./protonmailcli --json --no-input "${reviewed_context[@]}" message send --draft-id "$draft_id" --confirm-send "$draft_id"
```

For retryable IMAP automation, generate a unique key for each intended send,
such as a UUID. Before the first attempt, save it with the active Bridge
username, draft ID, absolute config and state paths, and profile. Set `send_key` to that saved value and add
`--idempotency-key "$send_key"` to the send command. For retries, use the same
captured options, draft ID, and key. If delivery is uncertain, inspect it before retrying.

## Agent Playbooks

### 1. File-based draft creation

For long bodies use a file or pipe the text to `draft create --stdin`.
The following command creates a draft.

```bash
./protonmailcli --json --no-input draft create \
  --to info@example.com \
  --subject "Partnership follow-up" \
  --body-file ./drafts/partnership-followup.md
```

### 2. Batch draft ingestion from a manifest

Save this example as `drafts.json` and supply the two body files.

```json
[
  {"to":["a@example.com","second@example.com"],"subject":"Hello A","body_file":"./drafts/a.md","idempotency_key":"weekly-001-a"},
  {"to":["b@example.com"],"subject":"Hello B","body_file":"./drafts/b.md","idempotency_key":"weekly-001-b"}
]
```

Before the first Bridge batch, set `BATCH_CONFIG` and `BATCH_STATE` to its
absolute config and state paths, `BATCH_PROFILE` to its profile, and
`BATCH_ACCOUNT` to the exact Bridge username whose drafts you reviewed.
Record all four values with the manifest and restore them before a retry.

To check the username, read `data.active` with
`./protonmailcli --json --config "${BATCH_CONFIG:?}" --state "${BATCH_STATE:?}" --profile "${BATCH_PROFILE:?}" bridge account list`.
If the active account is empty, read `data.username` from
`./protonmailcli --json --config "${BATCH_CONFIG:?}" --state "${BATCH_STATE:?}" --profile "${BATCH_PROFILE:?}" auth status`.
Each Bridge batch command below checks the recorded `BATCH_ACCOUNT` again
before it reads drafts, replays a receipt, or dispatches a row.

Use a distinct item-level `idempotency_key` for each draft and omit command-level
`--idempotency-key` when you want to correct individual inputs. A Bridge
command-level key caches the entire result, including partial failures.
Preview the manifest first.

```bash
./protonmailcli --json --no-input --config "${BATCH_CONFIG:?}" --state "${BATCH_STATE:?}" --profile "${BATCH_PROFILE:?}" --expect-account "${BATCH_ACCOUNT:?}" --dry-run draft create-many --file drafts.json
```

After checking the preview, create the drafts.

```bash
./protonmailcli --json --no-input --config "${BATCH_CONFIG:?}" --state "${BATCH_STATE:?}" --profile "${BATCH_PROFILE:?}" --expect-account "${BATCH_ACCOUNT:?}" draft create-many --file drafts.json
```

After a dispatch failure, inspect the original destination. If SMTP fallback
was attempted, check both INBOX and Drafts. Follow the
[recovery procedure](#imap-draft-identity-and-diagnostics) before retrying.

### 3. Search with filters and pagination

```bash
./protonmailcli --json --no-input search messages \
  --mailbox "All Mail" \
  --from billing@example.com \
  --after 2026-01-01 \
  --limit 100 \
  --cursor 0
```

### 4. Safe non-interactive send

Use the [account-pinned preview and send sequence](#automate-safely) above.
Generate a unique key for each intended send.

### 5. Tag-driven triage

Bridge tags are IMAP keywords. This command modifies the selected message.

```bash
./protonmailcli --json --no-input tag add \
  --message-id imap:INBOX:845 \
  --tag invoices
```

### 6. Contract checks

Run `go test ./internal/app -run TestContractFixtures -v` before changing
machine output. See the [testing guide](docs/testing-strategy.md).

### 7. Native batch operations

Use the [recorded account settings](#2-batch-draft-ingestion-from-a-manifest)
and validate the [manifest and retry plan](docs/agent-manifest-schemas.md).
In Bridge mode, a matching completed command key replays the batch result.
Changing a recipient conflicts with that receipt (`idempotency_conflict`,
exit 6). Local-state batches accept item keys only.

For an undispatched row with no saved intent, reuse the original item key.
Keep the original item keys if replaying successful rows. A pending send
blocks the retry. Keep the receipt. Only after confirming non-delivery
should you assign that row a fresh item key. Submit only
rows confirmed unsent. New keys cannot identify previous successes.

These examples preview whole batches with command keys. Replace the sample
keys for each new batch. Omit `--dry-run` after review to create drafts or
**send mail**.
Use `--stdin` instead of `--file` for a piped manifest.

```bash
./protonmailcli --json --no-input --config "${BATCH_CONFIG:?}" --state "${BATCH_STATE:?}" --profile "${BATCH_PROFILE:?}" --expect-account "${BATCH_ACCOUNT:?}" --dry-run draft create-many --file drafts.json --idempotency-key batch-drafts-001
./protonmailcli --json --no-input --config "${BATCH_CONFIG:?}" --state "${BATCH_STATE:?}" --profile "${BATCH_PROFILE:?}" --expect-account "${BATCH_ACCOUNT:?}" --dry-run message send-many --file sends.json --idempotency-key batch-send-001
```

## Development

Run `make verify` on macOS for the local gate or `make docs-check` for
documentation and help snapshots. See [development sessions](docs/development-sessions.md)
for worktrees, hooks and landing.

## Release

Start with `make changelog-context VERSION=vX.Y.Z`. Link each new bullet to
its verified pull request or commit. Review and commit the changelog section
that will become the GitHub release notes. Check the exact release candidate
even if an earlier commit passed CI. Run the final publication command only after
reviewing the dry-run artifacts and approving publication.

```bash
make release-check VERSION=vX.Y.Z
make release-dry-run VERSION=vX.Y.Z
```

Publication uses `make release VERSION=vX.Y.Z`. The Make targets call
`scripts/changelog-context.sh`, `scripts/release-check.sh` and `scripts/release.sh`.
See [Releasing](RELEASING.md) and [release recovery](docs/release-recovery.md).

## Docs

- [Documentation index](docs/README.md)
- [Capabilities and limitations](docs/current-state.md)
- [CLI reference](docs/cli-spec.md)
- [Configuration and security](docs/config-and-security.md)
- [IMAP workflows and recovery](docs/imap-workflows.md)
- [Release history](CHANGELOG.md)

## License

[MIT](LICENSE)
