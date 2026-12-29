# Local command behavior

Set `PMAIL_USE_LOCAL_STATE=1` for offline mail simulations. Use a separate
state path to keep simulated receipts apart from live Bridge operations.
Filters always read local messages. See the [CLI reference](cli-spec.md)
for global flags and argument validation.

## Previews and edits

`--dry-run setup` reports `configured: false` and `dryRun: true` without writing
config. Reads and previews leave missing state files and directories absent.
A writer may create the parent directory and its lock file before validation
finishes. The state file itself appears on the first save.

Draft updates distinguish an omitted field from an explicitly empty value.
Use `--subject ''` or `--body ''` to clear the corresponding field. A body update
still accepts only one source: `--body`, `--body-file`, or `--stdin`.

Both single and bulk sends simulate delivery in
the local state file without credentials or an SMTP connection. Confirmation
and force policy still apply. Successful sends report `sendPath: local_state`.

## Local search and filters

`search messages` and `search drafts` match
`--query` against the subject, body and To addresses in that order. The
search applies Unicode lowercase to both sides and preserves whitespace.
Fields and successive addresses are separated by a single space, including
the space after the body when the To list is empty. A query may span those
boundaries. An empty query returns every record.
Local `draft list --query` uses that same match. Both search commands and
draft listing support [mail views and reports](mail-views.md). Local pages
are unlimited by default. Local drafts have no sender field.

`filter test` and `filter apply` search local messages. A filter matches a
substring of the subject and body joined by one space, with Unicode lowercase
applied to both the search text and the message. A phrase can span that
space. Matching stops at the first occurrence in each message.

For example, create a filter, then substitute its returned ID for `f_123`.
Review the match count before applying the tag.

```bash
protonmailcli --json filter create --name invoices --contains invoice --add-tag finance
protonmailcli --json filter test --filter-id f_123
protonmailcli --json filter apply --filter-id f_123
```

`test` reports the number of matching messages and leaves tags unchanged.
`apply` adds the tag only when its exact spelling is absent. Repeating an
apply counts the same matches but reports zero changes if every matching
message already has that tag.

## Local receipts

Local `message send-many` checks each row’s confirmation before looking up
its receipt, including on retries. A new item key skips hashing during
lookup. Saving or verifying a receipt still covers the draft ID, ordered
recipients, subject, and body. A later row with the same key can replay a
result saved earlier in the same batch.

Local `message follow-up` previews still resolve recipients and read the
body. With a new key they skip building a receipt. A saved key requires
the same message ID, ordered recipients, subject, and body to replay.

Local batch commands reject command-level `--idempotency-key` (exit 2).
Local batch manifests honor item `idempotency_key` values. Repeating a key with
the same recipient/content payload (and draft ID for sends) replays its receipt.
A changed payload conflicts. Keep the same state file between invocations;
previews do not reserve keys. Concurrent writers for the same state file
receive a retryable `state_busy` conflict while another command holds the lock.
Commands release it after their last state change and before printing the result.
When writer access is unavailable but state remains readable, commands can still
validate input and replay matching local receipts without saving. This includes
local follow-up drafts and item-keyed draft/send batches. Replayed successes do
not count as new state changes; mixed local results retain exit 10, and an
all-invalid local batch retains exit 1. Fresh local mutations still require
write access, and changed keyed payloads remain conflicts.

For state permissions, shared writers and checkpoint failures, see
[state files and writer locks](config-and-security.md#state-files-and-writer-locks).
For remote batches, see [Bridge recovery](imap-workflows.md#read-only-state-and-replay).
