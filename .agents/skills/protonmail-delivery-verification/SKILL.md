---
name: protonmail-delivery-verification
description: Verify ProtonMailCLI changes or investigate regressions involving IMAP draft creation, SMTP delivery, duplicate prevention, interrupted sends or batch receipt recovery. Use for contributor testing and review. Excludes routine inbox use, sending mail for a user and release publishing.
---

# Verify ProtonMailCLI delivery

Identify the operation, backend, point of failure and whether the caller used
a single, command or item key. State what could already have reached the server.
For a regression, reproduce it with a failing fixture before editing behavior.
For a review, keep the investigation read-only.

## Keep the test offline

Run from the checkout root. Disable inherited live test switches in the shell
running **all** verification commands, including the full gate.

```sh
export PMAIL_E2E_BRIDGE=0 PMAIL_E2E_REAL_SEND=0
unset PMAIL_SMTP_PASSWORD PMAIL_USE_LOCAL_STATE
```

Use the [fixture table](../../../docs/testing-strategy.md#shared-fixtures).
Give each invocation its own `mailTransport` and use `runWorkflow` when intercepting
SMTP or a reconnect. Unset operations use the real implementation. Point them
at fixture-owned loopback peers with synthetic credentials. Use temporary
config and state, and the same in-memory Keychain application across retries.
A local-state preview proves planning only. Use protocol fixtures to count
actual requests and simulate dropped replies.

A request to verify delivery does not authorize live access. The Bridge E2E
test creates a real draft even with sending disabled. Require explicit permission
for that write and separate authorization for any real SMTP delivery, including
fallback to self. For authorized live testing, use the [opt-in procedure](../../../docs/testing-strategy.md#optional-live-bridge-test)
with a dedicated test account and agreed cleanup. Stop on ambiguous outcomes.

## Choose the failure boundary

Use [IMAP workflows](../../../docs/imap-workflows.md) for exact recovery rules.
Select the relevant checks below. Run the named tests with verbose output and
confirm each intended case ran. A successful command can match zero tests.

### Draft creation

```sh
go test -count=1 -v ./internal/bridge -run '^TestAppend(DraftUsesAssignedUID|WaitsForTaggedRejectionOrContinuation)$'
go test -count=1 -v ./internal/app -run '^Test(SaveDraftWithFallbackWhenAppendFails|DraftFallbackChecksDestinationAfterAppendRejection|PB08FallbackPreservesIntendedRecipients|PB09FallbackNeverReturnsSourceUID|UncertainAppendDoesNotAttemptSMTPFallback|LostAppendKeepsOriginalDestinationInRecovery|FallbackDraftLostSMTPCompletionRequiresReconciliation)$'
```

- A confirmed APPEND needs a single valid APPENDUID. Missing identity or
  lost completion must report `imap_draft_create_uncertain` without SMTP.
  Use the lost-APPEND workflow fixture to assert one append and zero SMTP
  calls.
- Only a tagged APPEND rejection permits fallback. Recheck the exact destination
  before sending once to self. Verify the intended To header and confirm the
  moved copy in that destination. Never substitute the INBOX UID.
- On uncertainty, retain the original mailbox identity, state and keys. Reconcile
  INBOX and the original Drafts destination before considering another creation.

### Draft replacement

```sh
go test -count=1 -v ./internal/app -run '^Test(PB05DraftUpdatePreservesOriginalUntilReplacementConfirmed|DraftUpdatePartialOutcomePreservesConfirmedID)$'
```

- Never fall back to SMTP during an update. A tagged APPEND rejection returns
  `imap_draft_update_failed`. Lost completion or missing replacement identity
  returns `imap_draft_update_uncertain`. Both leave the original in place.
- Delete the original only after confirming the replacement UID. If deletion
  fails, expect `imap_draft_update_uncertain` with the confirmed replacement
  ID. Inspect the original before retrying and avoid creating another copy.

### Send or receipt failure

```sh
go test -count=1 -v ./internal/app -run '^Test(KeyedSMTPRequiresDurableIntentBeforeDispatch|KeyedSMTPDryRunDoesNotPersistIntent|UnacknowledgedKeyedSMTPIsNotReplayed|AcceptedKeyedSMTPKeepsPendingIntentWhenReceiptSaveFails|UnkeyedSendLostSMTPCompletionRequiresReconciliation|CompletedSendReplaysRecordedMailboxAfterTopologyChanges)$'
```

Prove the pending intent is durable before keyed dispatch. A dry run reserves
nothing. Distinguish an explicit rejection from a missing final acknowledgement.
After possible acceptance, check for `imap_send_uncertain` (exit 4), non-retryable recovery
and zero additional dispatches. A failed receipt save can follow successful SMTP.
Keep the original account, state, keys and exact draft ID. Never clear a pending
record, change keys or resend to discover what happened. Even an unkeyed send
needs reconciliation. For completed single or item receipts, verify replay
checks the recorded source and content without another send.

### Batch or concurrent callers

```sh
go test -count=1 -v ./internal/app -run '^Test(PendingSendBatchStateOrdering|ReadonlyFreshBatchKeyStillReportsPendingItem|CompletedSendBatchReceiptPrecedesItemVerification|MixedKeySendBatchUncertaintyPreservesEarlierOutcomes|SendBatchRetryAfterConfirmedRejection)$'
go test -race -count=1 ./internal/app
```

Keep command and row keys distinct. Check account identity before replay.
A pending command stops before manifest reads. A matching completed send
command replays its saved result and exit status before checking item keys.
A new command key cannot bypass pending items. For a lost SMTP reply,
check [batch results](../../../docs/agent-manifest-schemas.md) against transport
calls. `data.count` and `data.results` include earlier successes and the
uncertain row with its zero-based index and exact draft ID. Later rows must
be absent and untouched. Only an independently confirmed unsent row can be
considered for a replacement intent. Preserve keys for untouched rows.
For overlapping commands also check isolation of streams, recipients and state locks.

## Report evidence

Run `make verify` for contributor handoff with the live switches still disabled.
Report the tested revision, cases run or skipped, exit status, observed side
effects, receipt state and unresolved live behavior. Redact credentials, mail
content, real addresses and keys. If evidence cannot establish delivery, say so
and identify the next authorized inspection.
