# protonmailcli

Search Proton Mail, manage drafts and send messages from your terminal through Proton Mail Bridge.

Start Bridge on your Mac. Use the username and password it shows for your mailbox. Keep your Proton account password out of the CLI.

[Install](#install) · [Quick start](#setup) · [Find mail](#find-mail) · [Docs](#docs)

## Install

### Homebrew

```sh
brew install agisilaos/tap/protonmailcli &&
  protonmailcli --version
```

<details>
<summary>Build from source with Go 1.27.1</summary>

Use the [project’s Go toolchain](RELEASING.md#go-toolchain) and build from the repository root.

```sh
git clone https://github.com/agisilaos/protonmailcli.git &&
  cd ./protonmailcli &&
  go build -o protonmailcli ./cmd/protonmailcli &&
  ./protonmailcli --version
```

Run `./protonmailcli` from that directory to use the checkout binary. The quick start uses the installed command.

</details>

## Usage

### Try it without Bridge

From a source checkout with Go and Python 3.9 or newer, run a
[local example](examples/README.md). Each exercise uses fresh temporary files
and synthetic mail. Example 25 compares a proposed draft edit with the saved draft.

```sh
python3 examples/run.py --list
python3 examples/run.py 25
```

### Setup

If you already have a working configuration, skip to [Check mailbox access](#check-mailbox-access). Setup writes a new configuration. [Review your settings](docs/config-and-security.md#setup) before replacing an existing file.

1. Open your account’s mailbox details in Bridge. Find the host, IMAP and SMTP ports, and SMTP security mode.
2. Match the [SMTP mode](docs/config-and-transport.md#smtp-security-mode). The default is STARTTLS. For SSL/TLS, enter the port followed by `implicit` at the SMTP prompt, for example `1025 implicit` if Bridge shows port 1025.
3. For a new configuration on macOS with cgo, interactive Bridge setup defaults to Keychain. Enter the Bridge password at the hidden prompt. For file storage, use `--credential-store file` and supply a private password file outside the repository.

```sh
protonmailcli setup --interactive
```

If first-time setup fails because the Bridge certificate is untrusted, export the public certificate in PEM format from the intended Bridge instance. While the configuration is still new, retry with the actual path to that file. Keep the private key out of the CLI.

```sh
protonmailcli setup --interactive --tls-cert-file "/path/to/bridge-cert.pem"
```

### Check mailbox access

Use the same shell for this check and the examples that follow. If you switch from zsh to Bash for a recipe, repeat this check in Bash first. At the prompt, paste the exact username shown by Bridge for your mailbox. Keep the same configuration, state, profile and Bridge instance for all the examples below.

```sh
protonmailcli doctor
```

```sh
printf 'Bridge username > ' >&2
IFS= read -r BRIDGE_ACCOUNT && [ -n "$BRIDGE_ACCOUNT" ] &&
  protonmailcli --expect-account "$BRIDGE_ACCOUNT" mailbox list
```

Stop if either command fails. The account check rejects a different active username and [offline simulations](docs/local-command-behavior.md). Run `protonmailcli bridge account list` to investigate a mismatch. A selected account or saved login can override the configuration file.

`doctor` checks local prerequisites and tests the IMAP and SMTP connections without logging in. Seeing your mailboxes confirms that Bridge accepted your IMAP credentials. Listing mailboxes reads no messages.

If either check fails, compare the ports and security mode with Bridge. For certificate errors, see [Bridge trust and transport](docs/config-and-transport.md).

<details>
<summary>SMTP settings for scripts and existing configurations</summary>

For unattended setup with SSL/TLS, add `--smtp-implicit-tls`. For an existing configuration, set `smtp_implicit_tls = true` under `[bridge]`. Check `protonmailcli setup --help` for support on older versions.

</details>

### Find mail

```sh
protonmailcli --expect-account "${BRIDGE_ACCOUNT:?}" search messages --query invoice
protonmailcli --expect-account "${BRIDGE_ACCOUNT:?}" search drafts --query sync
protonmailcli --expect-account "${BRIDGE_ACCOUNT:?}" draft list
```

With Bridge, `search messages` searches INBOX by default. To search another mailbox, use the [mailbox prompt](#3-search-with-filters-and-pagination).

For paginated Bridge results, put `--json` before the command.

```sh
protonmailcli --expect-account "${BRIDGE_ACCOUNT:?}" --json search messages --query invoice --limit 25
```

Pass `data.nextCursor` to `--cursor` with the same search criteria until the cursor is empty or absent.

The checkout build also [inspects saved email offline](docs/eml.md). Try `./protonmailcli eml parts --file message.eml` to list attachments and body alternatives.

With the checkout build, [filter and summarize mail](docs/mail-views.md)
before returning a page. For example, find drafts missing a subject or body,
or rank sending domains in an invoice search.

```bash
./protonmailcli --json --expect-account "${BRIDGE_ACCOUNT:?}" search drafts --any no-subject --any no-body --fields id,subject
./protonmailcli --json --expect-account "${BRIDGE_ACCOUNT:?}" search messages --query invoice --report from-domain --top 5
```

These options still fetch every server match. Views return `data.rows`
or `data.ids`, and grouped reports return `data.groups`.

<details>
<summary>Try a search offline</summary>

This subshell enables local mode, initializes a temporary configuration once and searches the same isolated state. Expect no messages in a fresh simulation. Only local commands omit the Bridge account guard here. Keep `--expect-account` on live searches.

```sh
(
  demo=$(mktemp -d) || exit 1
  trap 'rm -rf -- "$demo"' EXIT
  export PMAIL_USE_LOCAL_STATE=1 || exit 1
  protonmailcli --config "$demo/config.toml" --state "$demo/state.json" \
    setup --non-interactive --username demo@example.invalid &&
  protonmailcli --config "$demo/config.toml" --state "$demo/state.json" \
    search messages --query invoice
)
```

Local search also supports [conditions, views and reports](docs/mail-views.md). The [filter commands](docs/local-command-behavior.md#local-search-and-filters) operate on local messages only.

</details>

Use `protonmailcli --help` for the command list or `protonmailcli draft create --help` for individual flags. Help works offline.

### Read IDs for the examples

Use the original listing or search page you reviewed. In `--json` output, find the draft under `data.drafts` or the message under `data.messages`. Stop if the command failed or you cannot identify a unique item.

Use the full `id` with its mailbox, such as `"imap:Archive:41"` or `"imap-v2:Drafts:41"`. A bare `uid` like `"41"` can select a different message in the default mailbox. At each ID prompt below, paste the `id` value **including the JSON double quotes and any escapes**, without the trailing comma. The examples use `jq` to decode that string before passing it to the CLI. This works for any mailbox or page without repeating the search.

### Compose and preview

Preview a draft without saving it. Remove `--dry-run` only when you want to create it.

```sh
protonmailcli --expect-account "${BRIDGE_ACCOUNT:?}" --dry-run draft create \
  --to alice@example.invalid \
  --subject "Weekly sync" --body "Status update"
```

Preview delivery of an existing draft. Run the block in a terminal and paste the [quoted draft ID](#read-ids-for-the-examples) at the prompt. This preview may read Bridge. It sends no mail.

```sh
(
  printf 'Paste the quoted JSON draft ID > ' >&2
  IFS= read -r raw_id &&
    draft_id=$(printf '%s\n' "$raw_id" | jq -ers '
      select(length == 1) | .[0] | strings |
      select(test("^imap(-v2)?:.+:[0-9]+$") and (test("[[:cntrl:]]") | not))') &&
    [ -n "$draft_id" ] &&
    protonmailcli --json --no-input --expect-account "${BRIDGE_ACCOUNT:?}" --dry-run message send \
      --draft-id "$draft_id" \
      --confirm-send "$draft_id"
)
```

The default non-interactive policy requires confirmation. Before sending, review the recipients, subject and body. See [Automate safely](#automate-safely) for a separate, account-checked send step.

### IMAP draft identity and diagnostics

Pass the ID from `draft list` unchanged after [decoding it](#read-ids-for-the-examples) to `draft get`, `draft delete`, or `message send`.
If the CLI reports an ambiguous older receipt, use its `message get` command
for each candidate mailbox. Compare the recipients, subject, and body before
choosing the intended draft. The listing covers only the selected Drafts folder.

Read each ID as data and pass it in a quoted variable as shown above. This preserves spaces and shell characters in mailbox names. Refresh IDs after
recreating a mailbox. If creation is uncertain, keep your state and keys,
inspect the original destination and check both INBOX and Drafts if SMTP fallback
was attempted. A failed move can leave the copy in INBOX. Confirm absence before
replacing any draft. See [draft recovery](docs/imap-workflows.md#draft-creation-and-recovery).

### Create a follow-up

Create a threaded follow-up draft from an existing message. Paste the [quoted message ID](#read-ids-for-the-examples) at the prompt. This saves a draft.

```sh
(
  printf 'Paste the quoted JSON message ID > ' >&2
  IFS= read -r raw_id &&
    message_id=$(printf '%s\n' "$raw_id" | jq -ers '
      select(length == 1) | .[0] | strings |
      select(test("^imap(-v2)?:.+:[0-9]+$") and (test("[[:cntrl:]]") | not))') &&
    [ -n "$message_id" ] &&
    protonmailcli --json --no-input --expect-account "${BRIDGE_ACCOUNT:?}" message follow-up \
      --message-id "$message_id" \
      --body "Quick follow-up on this thread."
)
```

### Move a password file to Keychain

Check the selected username and Bridge ports in the preview. Migration keeps the original password file.

```sh
protonmailcli bridge account list
protonmailcli --expect-account "${BRIDGE_ACCOUNT:?}" --dry-run auth migrate --to keychain
```

After confirming the preview matches `BRIDGE_ACCOUNT`, run the migration.

```sh
protonmailcli --expect-account "${BRIDGE_ACCOUNT:?}" auth migrate --to keychain
protonmailcli auth status
```

Use `auth login` to rotate a password. In Keychain mode, `auth logout` asks before removing the selected account’s saved password. See [Keychain setup and recovery](docs/config-and-security.md#macos-keychain).

### Automate safely

- Use `--json --no-input` and check both the exit status and the result.
  Exit 10 means partial success. Inspect each batch row before retrying.
- Pin the account with `--expect-account` and preserve the same state file.
  A preview reserves no keys. An unkeyed operation has no durable replay protection.
- If delivery is uncertain, reconcile the outcome before another attempt.
  A missing response does not prove that the server rejected the message.
- See the [CLI specification](docs/cli-spec.md) for output fields, errors,
  exit codes and shell completion.

The Bash recipes below use `./protonmailcli` from the checkout. If you installed with Homebrew, replace `./protonmailcli` with `protonmailcli` throughout each recipe.

<details>
<summary>Review a draft and send it in a separate step</summary>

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

**This next command sends mail.** Review the preview first, then run it in the same shell. The send stops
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

</details>

## Agent Playbooks

The examples use the checkout binary. For Homebrew, replace `./protonmailcli` with `protonmailcli`. Check the selected account before saving drafts, changing tags or sending mail.

<details>
<summary>Draft files, batch manifests, search, sending and recovery</summary>

### 1. File-based draft creation

For long bodies use a file or pipe the text to `draft create --stdin`.
The following command creates a draft. Use the [reviewed Bridge username](#check-mailbox-access).

```bash
./protonmailcli --json --no-input --expect-account "${BRIDGE_ACCOUNT:?}" draft create \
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

Use the [reviewed Bridge username](#check-mailbox-access). Choose the number next to the exact mailbox name. The quotes make trailing spaces visible. The example uses `jq` to select the name from the same listing. It prints results only if the returned mailbox still matches.

```bash
(
  result=$(./protonmailcli --json --expect-account "${BRIDGE_ACCOUNT:?}" mailbox list) || {
    code=$?
    printf '%s\n' "$result" >&2
    exit "$code"
  }
  printf '%s\n' "$result" | jq -r '.data.mailboxes | to_entries[] | "\(.key + 1)  \(.value.name | @json)"' >&2 || exit 1
  printf 'Mailbox number > ' >&2
  IFS= read -r choice || exit 1
  mailbox=$(printf '%s\n' "$result" | jq -er --arg n "$choice" '
    .data.mailboxes | to_entries[] | select((.key + 1 | tostring) == $n) | .value.name') || exit 2
  [ -n "$mailbox" ] || exit 2
  page=$(./protonmailcli --json --no-input --expect-account "${BRIDGE_ACCOUNT:?}" search messages \
    --mailbox "$mailbox" --from billing@example.com --limit 100) || {
    code=$?
    printf '%s\n' "$page" >&2
    exit "$code"
  }
  printf '%s\n' "$page" | jq -e --arg name "$mailbox" '.data.mailbox == $name' >/dev/null || {
    printf 'Mailbox mismatch. List mailboxes and choose again.\n' >&2
    exit 2
  }
  printf '%s\n' "$page"
)
```

Use the returned `data.nextCursor` for the next page, keeping the mailbox and filters unchanged.

### 4. Safe non-interactive send

Use the [account-pinned preview and send sequence](#automate-safely) above.
Generate a unique key for each intended send.

### 5. Tag-driven triage

Bridge tags are IMAP keywords. Keep the reviewed `BRIDGE_ACCOUNT` and paste the [quoted ID](#read-ids-for-the-examples) of the message you reviewed at the prompt. This command modifies that message.

```bash
(
  printf 'Paste the quoted JSON message ID > ' >&2
  IFS= read -r raw_id &&
    message_id=$(printf '%s\n' "$raw_id" | jq -ers '
      select(length == 1) | .[0] | strings |
      select(test("^imap(-v2)?:.+:[0-9]+$") and (test("[[:cntrl:]]") | not))') &&
    [ -n "$message_id" ] &&
    ./protonmailcli --json --no-input --expect-account "${BRIDGE_ACCOUNT:?}" tag add \
      --message-id "$message_id" \
      --tag invoices
)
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

</details>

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

| Guide | What you’ll find |
|---|---|
| [Setup and credentials](docs/config-and-security.md) | Configuration, Keychain and password files |
| [Bridge connections](docs/config-and-transport.md) | Certificates, TLS modes and connection failures |
| [CLI reference](docs/cli-spec.md) | Commands, JSON output, exit codes and shell completion |
| [IMAP workflows](docs/imap-workflows.md) | Draft identity, delivery receipts and recovery |
| [Batch manifests](docs/agent-manifest-schemas.md) | Draft and send schemas, previews and retry keys |
| [Capabilities and limitations](docs/current-state.md) | Bridge and local-state behavior |
| [Documentation index](docs/README.md) | All guides and developer references |

[Release history](CHANGELOG.md)

## License

[MIT](LICENSE)
