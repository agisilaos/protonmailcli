# Config and Security

## Directory layout

Default paths used by the CLI:

- Config: `~/.config/protonmailcli/config.toml`
- State: `~/.local/share/protonmailcli/state.json`

If XDG variables are set:

- Config: `$XDG_CONFIG_HOME/protonmailcli/config.toml`
- State: `$XDG_DATA_HOME/protonmailcli/state.json`

## Config shape

```toml
[defaults]
profile = "default"
output = "human"
timeout = "30s"

[bridge]
host = "127.0.0.1"
imap_port = 1143
smtp_port = 1025
smtp_implicit_tls = false # true for Bridge SMTP SSL/TLS mode
tls = true
username = ""
password_file = ""
tls_cert_file = "" # optional trusted public IMAP/SMTP CA or certificate PEM

[safety]
require_confirm_send_non_tty = true
allow_force_send = true
```

## Setup

For an interactive session run `protonmailcli setup --interactive`.
Setup builds a fresh configuration. Review any existing file before replacing
it, especially custom certificate paths and safety settings.

Interactive setup uses supplied flags as prompt defaults. Press Enter to
keep them. The file path stays hidden. On macOS with cgo, new interactive
setups default to [Keychain](#macos-keychain) unless a password file or
file mode is selected. Use `--dry-run setup --interactive` to preview settings.

Combining `setup --interactive` with global `--no-input` or setup's
`--non-interactive` exits 2 before reading input or writing configuration.

The prompts cover profile, host, SMTP port and mode, IMAP port, username
and either a password file path or a hidden Keychain password prompt. Setup writes prompts to stderr. Press Enter after each answer or to accept a
default. Only the final password-file path can end with EOF after an answer
containing a non-whitespace character. Earlier EOF, a missing final answer, or a prompt or input read failure
exits with status 1 and preserves the existing configuration.

Both setup modes require SMTP and IMAP ports from 1 to 65535. An invalid port
flag exits with status 2 before any prompts or configuration writes. In
interactive setup, the setup flags `--profile`, `--bridge-smtp-port`,
`--smtp-implicit-tls` and `--bridge-imap-port` set the prompt defaults. Press Enter to keep a default or
enter a decimal port in that range. Invalid port or mode answers exit 2 and
preserve the existing configuration.
For SMTP the number may be followed by `starttls` or `implicit`.
See [SMTP security mode](config-and-transport.md#smtp-security-mode) to match Bridge.

For unattended setup, supply the Bridge username and the path to a private
file containing the Bridge password. Add `--smtp-implicit-tls` when Bridge
uses SSL/TLS. Replace the sample username, file and ports with your own.

```bash
protonmailcli --json --no-input setup --non-interactive \
  --profile default \
  --bridge-host 127.0.0.1 \
  --bridge-smtp-port 1025 \
  --bridge-imap-port 1143 \
  --username you@proton.me \
  --smtp-password-file ~/.config/protonmailcli/bridge.pass
```

Configuration updates are written to a private temporary file beside the target,
then replace it only after writing, syncing, and closing succeed. A failed staging
write leaves the previous configuration readable. Setup saves new files with permissions
0600. Atomic replacement does not guarantee recovery after power loss.

## Settings and precedence

Configuration uses TOML parsing and writing. Inline comments do not change values,
quoted `#` characters and escaped strings are preserved, and malformed values
(including quoted or misspelled booleans) fail configuration loading. Keep safety
settings as TOML booleans, for example:

```toml
[safety]
require_confirm_send_non_tty = true # require explicit confirmation
allow_force_send = false
```

Runtime defaults use this precedence, from highest to lowest:

1. Explicit CLI output/profile flags.
2. Nonempty `PMAIL_OUTPUT`, `PMAIL_PROFILE`, and `PMAIL_TIMEOUT` environment values.
3. Values in the configuration file.
4. Built-in defaults (`human`, `default`, and `30s`).

`PMAIL_OUTPUT` accepts `human`, `json`, or `plain`. `PMAIL_TIMEOUT` requires a
positive Go duration such as `100ms` or `30s`. Invalid nonempty output modes and
durations fail configuration loading. An empty environment variable leaves its
configured value unchanged. Environment defaults are applied when configuration
is loaded; they do not alter defaults persisted by initial setup.

Invalid TOML or defaults return `config_error`. A missing file returns
`config_missing`. For certificate trust and SMTP mode, see
[Bridge transport](config-and-transport.md).

## macOS Keychain

New interactive terminal setups on macOS with cgo use `credential_store = "keychain"`
in the Bridge section. A noninteractive setup, a supplied password file or
`--credential-store file` keeps file/environment behavior. Keychain password
entry requires a real terminal and disables echo. Ctrl-C or Ctrl-D at an empty hidden
prompt cancels setup with exit 1 and restores terminal echo. An initial account mismatch exits 2. A
selection change after that initial check exits 6. Use the generated Bridge
password. The CLI verifies IMAP login over STARTTLS with the configured
certificate policy before saving a new password. SMTP reachability alone
cannot establish that a password is valid.

The native Security framework adapter uses local generic password items in
the default file-based keychain. The CLI namespace includes the exact username,
host and both ports. Changing one requires a matching item or a new login.
Profiles and different config paths with the same identity share an item.
The CLI serializes changes to each Keychain item across profiles using a
per-user lock in Application Support. Contention exits 6. The lock contains
no password. If publication fails after verification, the error identifies whether the
password was added, replaced or reused. Other profiles share that outcome.
Setup and migration recheck the verified password before saving settings.
Migration checks for a shared item before contacting Bridge and only attempts
creation if the item was absent. Authentication previews check for overlapping
configuration, state and lock paths without creating locks.
Setup also checks the previous item before replacing it. Removing or rotating
the shared item during verification stops publication. Interactive verification
can request access again if you granted one-time permission.
The CLI does not enumerate other applications' credentials. Only the store
selection and account settings belong in config or state.

The selected account takes precedence over the auth username and config
username. Keychain mode ignores both saved file paths and
`PMAIL_SMTP_PASSWORD`, including during draft fallback. An explicit password
file on a mail command overrides Keychain for that command. When access is
denied, retry interactively after unlocking Keychain or granting access.
Status, doctor, non-terminal commands and `--no-input` never request Keychain UI.
An unavailable Keychain cannot silently switch the account to a different source.

Setup, login, logout and migration coordinate writes with a `.credentials.lock` file beside the
configuration file, even with separate state paths. On Unix the lock follows
the configuration file’s read and write permissions. Setup makes the lock
private when publishing a private replacement. Only the Unix configuration owner creates a new lock for an existing file.
Only the lock holder can
adjust the existing lock’s permissions. File login and logout can
still save user state when a read-only directory or a private lock prevents locking.
They recheck the configuration immediately before saving. Keychain setup also locks the account
selection until the configuration has been saved. Setup exits 6 if the file changed during
the prompts. Credential changes recheck the selected Bridge settings under the lock immediately before writing or deleting an item. Migration requires a build with native Keychain support, including
for previews. Unsupported builds reject Keychain login before prompting or contacting Bridge.

Setup stops if it cannot determine an existing configuration's credential store.
If Keychain access fails before the SMTP draft fallback starts, draft creation
returns `auth_missing` (exit 3) with a recovery hint.

Keychain changes recheck the locked account selection. A changed state
directory, retargeted `--state` parent symlink or account change during
verification stops the operation with exit 6.
Use the real state filename for setup. Setup rejects symlinks at the final
state filename, including dangling links. Use separate configuration, state and lock paths. Setup and authentication reject overlapping paths,
including aliases through a parent symlink and files that would need to serve
as parent directories. The check includes intermediate directories before
`..` and follows the macOS volume’s case sensitivity. Existing symlinks are resolved
again after a parent traversal. Configuration and state lock files must
have distinct identities even in different directories. Setup checks the nearest existing parent and rejects new symlinks along
the missing path. Setup and migration report a configuration conflict (exit 6)
if file identity, permissions or contents change during the final checks.
Setup and migration stage and rename files through an open directory handle. A retargeted
parent symlink detected before a write stops the operation with exit 6.
Migration keeps the staged file private during authorization and verifies its
contents before restoring shared permissions. Migration snapshots the configuration before IMAP verification and rechecks
both the configuration and the raw password file, including whitespace, before saving credentials
and switching stores. If the source changes, review both stores before retrying.
Migration removes the password-file setting regardless of TOML key casing and
checks the rewritten Bridge settings, defaults and send safety policy before replacing the configuration.
Login and logout resolve configuration symlinks and recheck the target.
Setup, account selection and history preserve exact usernames, including spaces.
IMAP and SMTP use the same untrimmed Keychain password.
Use the real file path for setup and migration. Migration rejects symlinks
even in preview and creates items atomically so concurrent imports cannot
replace an existing password.

Migration requires a regular configuration file, a password file associated
with the selected username and a working Bridge IMAP connection. It keeps
custom TOML settings and Unix file permissions, including group access,
but rewrites formatting and comments. An existing item
with a different password stops migration. If the config write fails after
the Keychain write, the saved item may already exist. Check the original file
and retry migration. A failure to save CLI state after a Keychain change
does not undo that change. Check `auth status` and the selected account.
Login and logout recheck the selected account after Keychain authorization and again before saving state.
Login, logout and migration retain the configuration and credential locks
through the state write and verify the Bridge settings again before saving.
If the state replacement is visible but the directory sync failed, inspect
the current state before retrying. The replacement may not survive a crash.
Setup and its preview reject a final state symlink even when reaching it
would require creating an intermediate directory first.
On conflict, exit 6 reports the Keychain outcome and leaves session state untouched.
Logout removes only the selected entry and preserves other accounts’ session metadata. Any original password file, other
accounts and Bridge sessions outside the CLI remain intact.

## Runtime credential sources

For legacy or file configurations, Bridge credentials are resolved in this order:

1. `PMAIL_SMTP_PASSWORD` environment variable
2. password file path from flag/auth/config (`--smtp-password-file`, auth state, or config)

For `message send` and `message send-many`, `--smtp-password-file` supplies the
password for both the initial IMAP draft read and the SMTP send. It can be the
only configured password source, including for `--dry-run`. In file mode, a nonempty
`PMAIL_SMTP_PASSWORD` still takes precedence over password files.

Username is resolved from the selected Bridge account, then auth state, then
config. Doctor uses the same precedence.

File login records local session details. It checks that the password file is
regular, readable, at most 64 KiB and nonempty after trimming. It rejects
named pipes and devices without waiting. `doctor` uses the same reader.
Neither command verifies the password with the server. `auth logout` marks
the session logged out. It leaves the username and password file path in state.
A configured credential source can still allow mail access.

Record a session and check its status.

```bash
protonmailcli --json --no-input auth login \
  --username you@proton.me \
  --password-file ~/.config/protonmailcli/bridge.pass
protonmailcli --json auth status
```

List accounts and select the intended username.

```bash
protonmailcli --json bridge account list
protonmailcli --json bridge account use --username you@proton.me
```

Interactive login writes prompts to stderr. If a prompt cannot be written,
login exits 1 before reading the answer or saving state.

## Secrets policy

- Do not pass raw secrets directly on command lines.
- Prefer macOS Keychain where available. Otherwise use password files (`--password-file`, `--smtp-password-file`) or `PMAIL_SMTP_PASSWORD` in controlled environments.
- Never commit password files, private keys, or token material.

IMAP debug logging (`PMAIL_IMAP_DEBUG=1`) omits the login exchange, including
server text that could echo credentials. Other protocol details can still be sensitive.

## Safety policy

- Redirecting stdin from a pipe, file, or `/dev/null` makes a send non-interactive.
- With the default `require_confirm_send_non_tty = true`, non-interactive `message send` requires `--confirm-send` unless `--force`.
- `--force` is allowed only when `allow_force_send = true`.
- Use `--dry-run` in automations before mutating commands.
- Setup previews preserve existing config, and read/preview commands do not
  initialize absent state files or directories.

## State files and writer locks

A new state file uses `0600`. Saves stage a replacement beside the destination.
A failed staging write leaves the old state readable. Use the same CLI version
for every writer to preserve locking and recovery behavior.

State writes require an operating system with a Unix or Windows lock backend. Commands that update the same state file take an exclusive writer lock before loading it. If another writer is active, the second command returns exit 6 with `state_busy` and can be retried. The adjacent `.lock` file may remain after the process releases the lock. Read-only commands and dry runs can run alongside a writer.

Use a regular state file at its own path. Unix writers reject hard-linked state
files because each alias could otherwise use a different lock for the same data.
Pass the actual file path to `--state` when a symbolic link points at it.

On Unix the writer matches the sidecar’s read/write permission bits to the
existing state file. When group and other read/write access differ, it also matches
the state's group before publishing a new sidecar. A failed group assignment
stops publication; an existing sidecar's owner may need to correct its group.
Equal group and other permissions need no group reassignment. Checkpoints apply
the same rule to the staged replacement: retain the existing state's group when
its group and other read/write access differ, before copying permissions or
publishing contents. If that group cannot be assigned, the checkpoint fails and
preserves the previous state. An already matching group needs no reassignment. New state starts with a private
`0600` sidecar. Group or permission changes through hard-linked sidecars are
rejected.
Read-access checks retry a state inode replaced by a concurrent checkpoint;
continued replacement returns `state_busy` rather than a permanent state error.
### Sharing a state file on Unix

A new lock is published only after its permissions are set. On macOS and
Linux, publication can fall back to atomic no-replace rename when hard links
are unavailable. Other Unix systems require hard links. Replacing an active
lock could let two writers proceed, so publication fails if neither safe
method is available.

Existing locks open read/write when possible. A read-only descriptor can
work on filesystems that permit exclusive locking that way. Otherwise the
original permission error remains available for read-only receipt recovery.

For shared state, keep the directory, state, and lock in the same shared group
(use a setgid directory where group inheritance requires it). When changing state
permissions or upgrading from an owner-only lock, have the lock's owner run
a mutating command once to update its permissions before another group user writes.
Lock files must be empty regular files without symbolic links. An abandoned
`.state-lock-*` staging name can remain after interruption; it does not prevent
locking the published file. Multiply linked locks are accepted only when their
permissions already match, so permission updates cannot change another alias.
Remove abandoned staging aliases before the lock owner changes shared permissions.
Leave published lock files in place: deleting or replacing one while a writer is active can
allow two writers to use different locks. Process exit releases the advisory
lock; an existing lock file alone does not mean a writer is still active.

### Other locking requirements

Shared writers on AIX and Solaris need write access to the sidecar for an exclusive
record lock. These platforms keep the compatible record lock in a subprocess of
the same executable, so reading a body file cannot release the writer lock. The
subprocess releases the lock when the command closes it or exits, including an
abrupt exit; mutations fail before dispatch if the lock owner cannot start.
Initial lock publication on AIX, Solaris, and illumos requires a filesystem that
supports hard links.

On Windows the sidecar inherits filesystem access controls. Before creating it,
the writer checks that it can open the existing regular state file for reading
and rejects a state file with multiple hard links before publishing a sidecar.
Use the registered state filename for writes. An alternate 8.3 filename is
rejected with the registered name in the error. The writer opens the sidecar
without following a symbolic link and requires an empty regular file.

A write-protected Windows volume still permits read-only receipt checks.
Windows readers share the state file for replacement. On filesystems that
support POSIX replacement, such as modern NTFS, a reader can finish on the old
snapshot while a checkpoint publishes the next one. If the directory cannot
be opened for this operation or the filesystem only supports ordinary rename,
an open reader can cause the checkpoint to fail.

### Checkpoint durability

With a durably provisioned state directory, a Unix checkpoint syncs the staged
file, atomically renames it, then syncs the parent directory before reporting
success. On Unix, state paths resolve their raw parent through the filesystem
before staging, locking, replacement, or sync. A symlink followed by `..` keeps
its filesystem meaning. A writer uses the resolved path for its initial load and
all checkpoints until it releases the lock, even if the original symlink changes.
On Unix a writer keeps its directory open and performs all state reads, staging,
replacement, cleanup and sync relative to that directory handle. Replacing the
directory while a command waits for input aborts its next state operation. A
replacement during a checkpoint cannot redirect that checkpoint to another profile.
Pinned loads open the final entry without following symlinks or blocking on special
files, and validate the opened descriptor before reading. Pinned saves perform no
path-based directory provisioning.
Other platforms retain their native state replacement and writer-lock behavior.
The final state filename still must satisfy the regular-file policy. Keyed SMTP and draft operations wait for this checkpoint before dispatch. The parent directory must
be openable for syncing, and its filesystem must support directory sync; an
unsupported or failed sync is an error rather than a successful checkpoint.
On macOS and Linux, missing state-directory components are created as siblings
with the same native `0755` creation mode, umask, inherited group, and inherited
ACLs as an ordinary directory. The CLI syncs a small initialization marker inside
the new directory before publishing it with atomic no-replace rename. Each
writer that encounters a recognized marker syncs the directory's actual parent
before removing the marker and using the directory, including when the path
passes through a symlink. This also recovers a creator interrupted after
publication. An unsupported atomic rename fails before the state directory is
used; pre-provision the directory on such filesystems. A competing destination is
inspected once: an existing directory can be used, while a dangling link,
non-directory, or vanished entry returns an error with staging cleaned up.
Existing unmarked shared
directories do not require access to their ancestors. Unrelated files and
symlinks at the marker name remain untouched. An interrupted unpublished
`.state-directory-*` sibling can remain and can be removed after confirming it
contains only its initialization marker.

Other Unix platforms sync each directory component they create, but directory
provisioning remains a separate durability boundary there. Complete first-use
setup in one process before starting concurrent writers: another process can
observe a new component before its creator syncs the parent, and an interrupted
creator can leave the same apparent state. After interrupted first-use setup,
ensure new components are durably provisioned before reuse. Do not remove
components containing state or other callers' files. Existing shared directories
do not require their ancestors to be opened or synced. Windows retains its
existing file-sync, directory creation, and native replacement behavior.

If directory sync fails after rename, the new state may already be visible.
The CLI reports that publication occurred but durability could not be confirmed;
it does not roll the checkpoint back. An intent-checkpoint failure dispatches
nothing, and a visible pending receipt continues to block automatic retries.
Keep the key and state when recovering from a checkpoint error. After a remote
operation has completed, failure to save its result still requires reconciliation
using the reported outcomes rather than repeating the operation.

## Retry receipts

Use a distinct key for each intended operation. A matching completed receipt
can replay the saved outcome. A changed payload conflicts. A pending Bridge
operation requires recovery, even when its manifest is unavailable. Keep the
original state and account when reconciling a command.

See [Bridge recovery](imap-workflows.md#batch-retry-keys),
[manifest examples](agent-manifest-schemas.md) and
[local replay](local-command-behavior.md) for the differences between
command and item keys.
