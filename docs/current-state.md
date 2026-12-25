# Capabilities and limitations

This page describes the checked-out source. For published changes, read the
[changelog](../CHANGELOG.md). Check an installed build with
`protonmailcli --version` and use command-specific help to see its flags.

## Where commands operate

| Task | Where it runs | What to expect |
| --- | --- | --- |
| Setup and account selection | Local configuration and state | `auth login` checks the password file. `bridge account use` selects a username. |
| Diagnostics | Local checks and Bridge | `doctor` checks prerequisites, TCP and TLS. Use `mailbox list` to test a login. |
| Read, search and tag | Bridge IMAP | Reads preserve unread status. Tags use IMAP keywords. |
| Drafts and follow-ups | Bridge IMAP | The client discovers the Drafts mailbox. A definite APPEND rejection can trigger SMTP delivery to the same account and a move to Drafts. |
| Send | Bridge IMAP and SMTP | The CLI reads a draft, checks confirmation and submits it through SMTP. |
| Filters | Local state | Filters match local messages. They do not create rules on Proton servers. |

For a simulation, set `PMAIL_USE_LOCAL_STATE=1` and use separate config and
state paths. Local sends never submit SMTP mail. The supported search fields
and batch options differ from Bridge mode. See [local behavior](local-command-behavior.md).

## Limits that matter in automation

- Message IDs omit UIDVALIDITY. Obtain fresh IDs after recreating a mailbox.
- Bridge search fetches and decodes all matches before returning a page.
  A smaller page limits output but does not reduce the number of fetches.
- Message bodies prefer inline plain text and can fall back to HTML.
  Attachments are excluded from body selection and have no separate download command.
- An interrupted delivery can leave a pending receipt. Keep the key and state,
  then reconcile delivery before attempting any replacement.

See [IMAP workflows](imap-workflows.md), [message decoding](imap-behavior.md)
and the [CLI reference](cli-spec.md) for the exact behavior.
