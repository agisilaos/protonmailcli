# Changelog

All notable changes to this project will be documented in this file.

## [v0.5.0] - 2026-12-29

### Added

- Inspect a saved email offline with `eml`. Read headers, contacts, thread references and mailing list links, preview the body, check the message or extract a MIME part without setting up Bridge ([2fd64fa](https://github.com/agisilaos/protonmailcli/commit/2fd64fa104d40b0812d03792abff9d7191f70952), [ff25625](https://github.com/agisilaos/protonmailcli/commit/ff25625a1acc1c5ad80333da5009fc0a776f8034)).

- Filter and sort messages and drafts, choose output fields or summarize matches with reports such as `--report from-domain --top 10`. Bridge still fetches every server match before applying these options ([00b6814](https://github.com/agisilaos/protonmailcli/commit/00b681403acb4e2146ba3c27d32d9506ab3b5b3e), [226ab2e](https://github.com/agisilaos/protonmailcli/commit/226ab2ee97107b2a13804b7365bdc8492eac96e2)).

- Explore command groups with offline `--help` and practice with the local examples. Regenerate Bash or Zsh completions to get grouped actions, global options and file paths ([026f3aa](https://github.com/agisilaos/protonmailcli/commit/026f3aa1995e144e54b34a009967abfee4044adc), [85bdf01](https://github.com/agisilaos/protonmailcli/commit/85bdf010b543522edf4f4df6ece4d3d779567f92), [099af19](https://github.com/agisilaos/protonmailcli/commit/099af19fc1e90d8ddccb901bccaf53caa8bfba13), [8a0b90d](https://github.com/agisilaos/protonmailcli/commit/8a0b90da76501e02490badcdf2f7aec0dbecd3a1)).

### Changed

- Follow-ups now fetch only the five source headers they need, so large attachments and malformed message bodies no longer get in the way of preparing a reply ([a816b9c](https://github.com/agisilaos/protonmailcli/commit/a816b9c02ae356d920bc05b118ce18f2bc953278)).

- Reading mail through Bridge now uses less memory for large multipart messages by decoding the message as it arrives ([5c5b54a](https://github.com/agisilaos/protonmailcli/commit/5c5b54a7286cc8909bcd861d8297d1eb030bf0f8), [3c6de77](https://github.com/agisilaos/protonmailcli/commit/3c6de779cb43a3940833c68a7dec279278195bf8)).

## [v0.4.0] - 2026-12-25

New interactive macOS setups can save the Bridge password in Keychain.
Existing password-file setups keep working. STARTTLS remains the SMTP default.

### Added

- Run `doctor` before setup to check local Bridge ports. Guided setup hides password entry and verifies IMAP login before saving a Keychain credential for the selected username, host and ports ([c929489](https://github.com/agisilaos/protonmailcli/commit/c929489bf46fbc1f8c1c8d79b89ee42df21a4937), [190bc74](https://github.com/agisilaos/protonmailcli/commit/190bc74f40c2e4377b40c1918a65757f25ccc6fa)).

- Preview a move from a password file with `--dry-run auth migrate --to keychain`. Migration keeps the original file. Use `auth status` to check availability without prompting, `auth login` to rotate the password and `auth logout` to remove it after confirmation ([c929489](https://github.com/agisilaos/protonmailcli/commit/c929489bf46fbc1f8c1c8d79b89ee42df21a4937), [4be16fe](https://github.com/agisilaos/protonmailcli/commit/4be16fedc7a0094d94cdb2d289f359a2792823cb), [da8db1b](https://github.com/agisilaos/protonmailcli/commit/da8db1b45c8b391ac4d0de066ee5faf344aa4f69)).

- For Bridge’s SSL/TLS mode, use `setup --smtp-implicit-tls` or set `smtp_implicit_tls = true` under `[bridge]`. The CLI verifies the certificate before reading the SMTP greeting ([b102947](https://github.com/agisilaos/protonmailcli/commit/b102947c5a935207b6fbfec5abf1228609758aa2), [d080a22](https://github.com/agisilaos/protonmailcli/commit/d080a22d6a694b9dc872bf9a25295c86f179fdf7)).

### Changed

- With a saved configuration, `doctor` now tests IMAP and SMTP TLS without authenticating. A reachable port can still fail the check. Invalid local certificate settings take precedence over connection errors ([b102947](https://github.com/agisilaos/protonmailcli/commit/b102947c5a935207b6fbfec5abf1228609758aa2), [c6a2afd](https://github.com/agisilaos/protonmailcli/commit/c6a2afd109f460f878fcfa54a1fac18193ec0f6f)).

### Fixed

- Setup and authentication detect conflicting account, path and credential changes before saving. If a password changes but saving session state fails, the error explains what changed and how to recover ([5b6d516](https://github.com/agisilaos/protonmailcli/commit/5b6d516fc18ecb0af9f27e380eab0fd0a308a5cc), [d939772](https://github.com/agisilaos/protonmailcli/commit/d939772a4d293c4cd63d5a07fb1bb10801f901e3), [33bd4ab](https://github.com/agisilaos/protonmailcli/commit/33bd4ab0d8c94440e1c69a796c1197c46a6354b1)).

- Replaying a draft batch preserves credential errors and recovery instructions. Concurrent invocations keep their input, output and mail transports separate ([b6c2c27](https://github.com/agisilaos/protonmailcli/commit/b6c2c27f897e69d82288a59fd80b049ce1876315), [251a2aa](https://github.com/agisilaos/protonmailcli/commit/251a2aa07bf467aad37e9e147d29bfc6d9817277), [2a60047](https://github.com/agisilaos/protonmailcli/commit/2a60047970f09ccbb3bb46010a06d2441f2654ea)).

## [v0.3.1] - 2026-12-25

This patch reduces memory use and repeated work when searching, reading and
sending mail. Commands, flags and exit codes are unchanged. Existing retry
receipts remain compatible.

### Changed

- Local searches and filters can stop at the first match in each message without creating a lowercase copy of the entire message. Matches can still span fields ([1a2eab6](https://github.com/agisilaos/protonmailcli/commit/1a2eab6155ab2a0c7b6631bd9b83c9a412a88a02), [cece1c8](https://github.com/agisilaos/protonmailcli/commit/cece1c832f8cf4d9d3ca563cccf29c7fcd4b9857)).
- Reading multipart messages uses less memory when they contain large attachments. The CLI skips attachments when decoding the body and stops decoding alternatives once it finds usable plain text ([d729b49](https://github.com/agisilaos/protonmailcli/commit/d729b49ae3e8ee17740da0c56e908e9ed34d6b80)).
- Repeated operations on the same mailbox reuse the formatted `EXAMINE` and `SELECT` commands. Each operation still checks the server’s response ([3c320c4](https://github.com/agisilaos/protonmailcli/commit/3c320c4198e3c2cc0e5cdfed33ff015751aec159)).
- Bridge searches validate criteria once. Search results and draft listings usually avoid a second sort when building a page. The CLI still fetches every match before pagination and counts duplicate UIDs separately ([abaea37](https://github.com/agisilaos/protonmailcli/commit/abaea37d1d2d4de62a94a60460dc2f7d32f79546), [d536a11](https://github.com/agisilaos/protonmailcli/commit/d536a11494bb6a8f6ee0cb751f96f6451aa7d43c)).
- Drafts, sends, follow-ups and batches skip unnecessary hashing when checking a new idempotency key. Retries still verify the payload before replaying a completed result ([546fd40](https://github.com/agisilaos/protonmailcli/commit/546fd40a404239567f1bc5e1cc0b09cd5ea18e77), [0558a27](https://github.com/agisilaos/protonmailcli/commit/0558a278667168994f1f590939ff7a3e9941753a), [5a472bd](https://github.com/agisilaos/protonmailcli/commit/5a472bda465e0678c33034628e43ee1793231b18), [56e3451](https://github.com/agisilaos/protonmailcli/commit/56e3451bae53a502adeb5695944081f2c9013127), [f0d19e7](https://github.com/agisilaos/protonmailcli/commit/f0d19e7d87284ae7694524415f8e1a6ee71e88fc)).
- Follow-ups on long threads spend less time checking for duplicate message IDs. Draft creation and sending also use fewer temporary allocations when building outgoing messages ([006f49b](https://github.com/agisilaos/protonmailcli/commit/006f49bded480f3422389cdbc9a993a503315dae), [4ae2432](https://github.com/agisilaos/protonmailcli/commit/4ae2432772d78366fcc8ab834390abf250d4e2cc)).
- Commands do less work checking for help and validating arguments. For example, `--body --help` still sets the body to the literal text `--help` ([8f21171](https://github.com/agisilaos/protonmailcli/commit/8f211713e45bb69db1472866bbb20c6eadaa2f46), [12dd56d](https://github.com/agisilaos/protonmailcli/commit/12dd56d39a22d26066038379ae526dd127d40738), [92ceedf](https://github.com/agisilaos/protonmailcli/commit/92ceedf31fed708b311a60110202f1595e83a066)).

## [v0.3.0] - 2026-11-27

No command was added or removed and no exit code changed meaning. Apart from one
new global safety flag, this release is Bridge transport security, correctness of
input and output handling, durability of in-flight mutations, and the development
workflow that produced them.

### Changed

- **IMAP now verifies the Bridge server certificate and the configured hostname before logging in**, including on loopback connections and during send previews. A certificate that v0.2.2 accepted unchecked may now be rejected. For a Bridge certificate outside system trust, set `bridge.tls_cert_file` to an explicitly trusted CA or certificate PEM; it applies to both IMAP and SMTP ([88ca426](https://github.com/agisilaos/protonmailcli/commit/88ca426)).
- Every certificate in a trust bundle is validated instead of the first alone, and validated trust is reused for the remainder of one Bridge operation rather than re-derived per connection ([b2ce5c6](https://github.com/agisilaos/protonmailcli/commit/b2ce5c6), [d9b8336](https://github.com/agisilaos/protonmailcli/commit/d9b8336)).
- A certificate verification failure is reported as a configuration error rather than a transport error, so automation can tell a misconfigured trust store from an unreachable Bridge ([2517c48](https://github.com/agisilaos/protonmailcli/commit/2517c48), [aee780b](https://github.com/agisilaos/protonmailcli/commit/aee780b)).
- A non-regular file given as a certificate is rejected before it is read, and a failed TLS upgrade closes the socket instead of leaving it open ([ea54604](https://github.com/agisilaos/protonmailcli/commit/ea54604), [0d7c8a4](https://github.com/agisilaos/protonmailcli/commit/0d7c8a4)).
- SMTP enforces the configured send policy and reports accepted-send semantics explicitly ([815d1b9](https://github.com/agisilaos/protonmailcli/commit/815d1b9)).
- The toolchain requires Go 1.27.1 throughout, matching `go.mod`, the release scripts and CI ([#2](https://github.com/agisilaos/protonmailcli/pull/2)).

### Added

- **`--expect-account <username>`**, a global flag that refuses to run a Bridge mail command unless that account is the active one, so a script cannot act on the wrong mailbox after an account switch. It applies to `draft`, `message`, `search`, `mailbox` and `tag`; any other command exits 2 with `usage_error`, and local-state mode exits 2 with `validation_error` ([0e4d2c4](https://github.com/agisilaos/protonmailcli/commit/0e4d2c4)).
- Worktree development sessions with direct landing: `scripts/session start` opens a sibling checkout off the latest default branch, `land` rebases, runs a Codex review and qualifies the push, and `end` removes a landed session ([51d48f3](https://github.com/agisilaos/protonmailcli/commit/51d48f3)).
- `scripts/session list` reports each session worktree's state and last commit, and `scripts/session prune` removes landed ones, recording every HEAD under `refs/archive/` first ([29b26d3](https://github.com/agisilaos/protonmailcli/commit/29b26d3)).
- `scripts/docs-reality-check.py` fails when a backticked path, Make target or `PMAIL_*` variable in the documentation names nothing real, and runs as part of `make docs-check`. Pre-commit and commit-msg hooks check staged whitespace, Go formatting and the message shape ([29b26d3](https://github.com/agisilaos/protonmailcli/commit/29b26d3)).

### Fixed

- **Setup no longer loses a working configuration when input fails.** An EOF in an unfinished prompt, a prompt that cannot be written, a failed buffered read and a conflicting `--interactive`/`--non-interactive` pair all stop before anything is saved, and invalid Bridge ports are rejected before the first prompt ([#11](https://github.com/agisilaos/protonmailcli/pull/11), [c3c5e08](https://github.com/agisilaos/protonmailcli/commit/c3c5e08), [b53332f](https://github.com/agisilaos/protonmailcli/commit/b53332f), [ee9876f](https://github.com/agisilaos/protonmailcli/commit/ee9876f), [1e757de](https://github.com/agisilaos/protonmailcli/commit/1e757de)).
- **An uncertain draft creation is no longer reported as a plain failure.** Creation intent is persisted before dispatch, an ambiguous outcome is classified as non-retryable so a replay cannot duplicate a draft, and an uncertain APPEND destination is retained for recovery ([#5](https://github.com/agisilaos/protonmailcli/pull/5), [#6](https://github.com/agisilaos/protonmailcli/pull/6), [f18299a](https://github.com/agisilaos/protonmailcli/commit/f18299a)).
- **State survives a failed save.** A failed write leaves the previous state intact rather than truncating it, checkpoints are pinned, and a confirmed draft or send outcome is kept even when writing the receipt afterwards fails ([#4](https://github.com/agisilaos/protonmailcli/pull/4), [6554b9e](https://github.com/agisilaos/protonmailcli/commit/6554b9e), [caa4a45](https://github.com/agisilaos/protonmailcli/commit/caa4a45)).
- **Batch operations keep their state and recovery context.** A partial batch reports per-item outcomes without losing the results already confirmed ([0e4d2c4](https://github.com/agisilaos/protonmailcli/commit/0e4d2c4)).
- **Human mode shows results, not just status.** Command results and `doctor` checks are printed alongside an error, plain errors stay on one line and carry their diagnostic data, and CRLF separators are stripped before human error codes ([a954aa1](https://github.com/agisilaos/protonmailcli/commit/a954aa1), [a31468d](https://github.com/agisilaos/protonmailcli/commit/a31468d), [237690a](https://github.com/agisilaos/protonmailcli/commit/237690a), [c805d4f](https://github.com/agisilaos/protonmailcli/commit/c805d4f)).
- A closed stdout pipe is reported without retrying the work or losing the command's status ([#10](https://github.com/agisilaos/protonmailcli/pull/10), [483ca74](https://github.com/agisilaos/protonmailcli/commit/483ca74)).
- **Dry-run previews describe what would happen without inventing it.** A local creation preview returns a plan that keeps the proposed inputs and the creation path, omits absent optional tags, and retains nested resource plans without inventing IDs or timestamps ([a1f5016](https://github.com/agisilaos/protonmailcli/commit/a1f5016), [3c589fa](https://github.com/agisilaos/protonmailcli/commit/3c589fa), [deb61b0](https://github.com/agisilaos/protonmailcli/commit/deb61b0), [44b7c30](https://github.com/agisilaos/protonmailcli/commit/44b7c30), [9f56e24](https://github.com/agisilaos/protonmailcli/commit/9f56e24)).
- An interactive send requires a terminal, and preview and local command input contracts are honored consistently ([8b54e63](https://github.com/agisilaos/protonmailcli/commit/8b54e63), [775fb56](https://github.com/agisilaos/protonmailcli/commit/775fb56)).
- Draft retrieval uses the send password file, credential reads are bounded and retain their diagnostic detail, and an undelivered interactive prompt is not read from ([3b27fff](https://github.com/agisilaos/protonmailcli/commit/3b27fff), [26fb930](https://github.com/agisilaos/protonmailcli/commit/26fb930), [fc7acd1](https://github.com/agisilaos/protonmailcli/commit/fc7acd1)).
- An incomplete message collection is rejected rather than returned as a partial result, and retrieval failure is distinguished from a missing message ([#7](https://github.com/agisilaos/protonmailcli/pull/7)).
- IMAP validates command scope and preserves decoded message content ([22b1355](https://github.com/agisilaos/protonmailcli/commit/22b1355)).
- Draft identity and authentication diagnostics are protected against account switches ([#3](https://github.com/agisilaos/protonmailcli/pull/3)).
- Leaf `--help` renders before configuration is loaded, so help works on an unconfigured machine, and Bash completion respects command depth ([#9](https://github.com/agisilaos/protonmailcli/pull/9), [#8](https://github.com/agisilaos/protonmailcli/pull/8)).

## [v0.2.2] - 2026-02-25

### Added
- Add `message follow-up` command to create follow-up drafts from existing messages (thread-aware in IMAP mode)
- Add threading header support (`In-Reply-To`, `References`) for IMAP follow-up draft creation
- Add contract and unit test coverage for follow-up draft flows and dry-run behavior

### Changed
- Accept mailbox-qualified IMAP message IDs (`imap:<mailbox>:<uid>`) for message retrieval and follow-up flows
- Update CLI docs and help snapshots for the new `message follow-up` command and usage examples

## [v0.2.1] - 2026-02-19

### Added
- Add canonical mailbox mapping metadata for agents (33daaf4)
- Add deterministic error categories for JSON failures (c217f97)
- Add mailbox resolve command with deterministic matching (a292894)
- Add draft/send path telemetry for agent workflows (fde8ff6)

### Refactored
- Refactor mailbox actions and centralize error classification (467a0f1)
- Refactor local draft/message responses to typed structs (7d79d20)
- Refactor command parsing helpers and manifest-driven help snapshots (16f82c5)

### Changed
- Normalize JSON help handling across mailbox/search/tag (4f5723e)
- Normalize help behavior for tag/filter and harden help snapshots (2c48456)
- Expand contract fixtures for mailbox resolve and path telemetry (e0df062)
