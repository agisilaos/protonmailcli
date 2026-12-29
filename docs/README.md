# Documentation

## Core

- [CLI specification](cli-spec.md) — commands, flags, exit codes and the JSON envelope.
- [Capabilities and limitations](current-state.md) — which commands use Bridge and where local state matters.
- [Config and security](config-and-security.md) — setup, configuration precedence, credentials and state permissions.
- [Testing and verification](testing-strategy.md) — local checks, CI, live test precautions and benchmarks.

## Behavior reference

- [IMAP workflows](imap-workflows.md) — draft, send, follow-up and batch flows over Bridge.
- [IMAP safety and message decoding](imap-behavior.md) — UID validation, scoped expunge and MIME decoding.
- [Bridge transport](config-and-transport.md) — certificate trust, SMTP modes and delivery acknowledgement.
- [Local command behavior](local-command-behavior.md) — `PMAIL_USE_LOCAL_STATE` parity and preview semantics.

## Agent and schema docs

- [Agent manifests and contract schemas](agent-manifest-schemas.md)
- JSON schemas for [drafts](schemas/draft-create-many.schema.json) and [sends](schemas/message-send-many.schema.json)

## Agent configuration

See [AGENTS.md](../AGENTS.md) for the development workflow and conventions.

- [Issue tracker](agents/issue-tracker.md) — issues live as GitHub issues, via `gh`.
- [Triage labels](agents/triage-labels.md) — the five canonical triage roles.
- [Domain docs](agents/domain.md) — single-context `GLOSSARY.md` and `docs/adr/`.

## Help snapshots

- [Command help snapshots](help/) capture both streams. The default is local mode.
  Files prefixed with `bridge-mode-` capture Bridge flags and account-guarded examples offline.
- Add a unique lowercase text filename, a tab and a command path ending in
  `--help` to [the manifest](../scripts/help-snapshots.txt). Omit all other flags.
- `make update-help` explicitly refreshes stdout/stderr snapshots from a
  temporary binary and cache without running setup. A failed capture leaves
  the previous pages intact. Avoid concurrent refreshes of the same directory.
  The generator rejects nonregular targets and rolls
  back earlier replacements on a write error. If restoration fails, check
  the reported backup directory. A crash can interrupt publication.
  Run `make check-help` to see all text snapshot differences,
  including stale pages that need manual removal.
- `make help-script-test` checks stream capture, drift detection and cleanup.

[Mail views and reports](mail-views.md) covers read-only filtering, output fields and grouping.

## Local verification

- [Executable examples](../examples/README.md) let you practice local workflows and inspect the CLI results.
- [Development sessions](development-sessions.md) covers new chats, worktrees,
  direct landing, hooks, pruning and archived session refs.
- `python3 -B scripts/install-hooks.py` installs the pre-commit and commit-msg
  hooks for the clone. Run it once; every worktree shares them.
- [Verification commands](testing-strategy.md) cover the full local gate and focused checks.
- `python3 -B scripts/docs-reality-check.py` checks that backticked paths, Make
  targets and `PMAIL_*` variables in the docs still name something real.
  `make docs-check` runs it.
- `scripts/release-config.sh` owns release names, metadata and the pinned bundle fingerprint.
- `scripts/cli-shared/` contains the local copy of the common process helpers.

## Release

- [Release runbook](../RELEASING.md) covers changelog preparation, checks and publication.
- [Release history](../CHANGELOG.md) records published changes.
- [Interrupted release recovery](release-recovery.md) explains reported phases and retained artifacts.
