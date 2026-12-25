# Development sessions

Use one branch and worktree per implementation chat in a standard clone with
trusted Git hooks and a trusted `origin` that uses a standard Git transport.
Landing requires the resolved fetch and push URLs for `origin` to match.
Start or list sessions from the primary checkout. Read-only investigations can use an
existing checkout.

## Start a chat

Give the chat a short task name, an issue or description of the expected
behavior, the scope, relevant evidence, and how to verify completion. State
whether the chat may implement, commit, and land. For example, copy and fill in
this prompt:

> Start a protonmailcli session named `<short-name>`. Implement `<outcome>`.
> The scope is `<files or behavior>`. Use `<issue, reproduction, or evidence>`.
> Verify `<observable result>`. Stop after `<implementation, commit, or landing>`.

1. Run `scripts/session list` to identify existing worktrees and check for
   overlapping ownership. Resume an existing checkout if it owns this work.
2. Run `scripts/session start <short-name>` and switch to the printed sibling
   checkout. It starts at the fetched tip of GitHub's default branch
   (currently `master`) on `fix/<short-name>`. Setup restores tracked files
   with checkout hooks disabled.
3. Make the scoped change and run focused checks as you work. Stage changed
   files by explicit path. Keep another session's changes in its checkout.

## Land and end

1. When authorized, commit the changes as a linear series and confirm the
   worktree is clean. Move any ignored local files, such as credentials or
   build artifacts, out of the checkout before landing. Use a regular Git
   index for the session checkout.
2. Run `scripts/session land --dry-run` to rehearse a landing, or
   `scripts/session land` to publish an authorized landing. Both rebase the
   local branch after checking the fetched commit against the resolved
   remote. Rebase runs in a disposable worktree, and installation refuses
   to overwrite ignored files or replace a newly advanced session branch.
   The session and disposable worktree need matching checkout settings,
   including filters, symlinks, and line endings. Use an absolute path
   for any configured attributes file.
   They use a fresh checkout
   with isolated Git configuration for a read-only Codex review and one
   run of `scripts/release-check.sh --ci`. A real
   landing fast-forwards the same remote default branch from the exact tip used
   during qualification. Landings take turns across worktrees of the same clone.
   The configured pre-push hook runs for a real landing and receives the
   session branch as the local ref.
   The session checks the default branch again inside the pre-push hook
   using the resolved destination and its configured transport settings,
   including protocol options. It records those settings before fetching.
   The push and its final lookup share an isolated transport configuration.
   The push honors configured signing and push options.
   Pinned HTTP connections require a destination that works without redirects.
   Git's ref update guards the branch tip, and a server-side default-branch
   switch can still happen after that last check.
3. If the rebase reports conflicts, the session branch keeps its original
   commits. From the clean session checkout in a shell with `umask 022`,
   replace `<base>` with the exact commit printed by the command and run:

   ```sh
   git rebase --merge --no-autostash --no-update-refs --no-fork-point \
     --no-rebase-merges --reapply-cherry-picks <base>
   ```

   Resolve the conflicts, stage the resolutions, and run
   `git rebase --continue`. After the rebase completes, record the printed base with
   `git update-ref refs/worktree/protonmailcli/session-base <base>`, then retry.
   If installation fails or is interrupted, inspect the session status before retrying.
   The command reports the recovery directory if a partial installation
   needs inspection.
   If review reports findings, address them and commit before
   retrying. If the gate fails or the remote advances, inspect the
   reported result and rerun from the clean worktree. If the remote rewound
   past the recorded base, start a fresh session and bring over only the
   commits you still intend to land.
4. Run `scripts/session end` when finished. It unregisters the worktree
   after confirming the checkout is clean and its commit is on the current
   remote default branch. The local branch is retained. The command
   prints the archive directory. Its `files/` subdirectory contains the
   checkout. Discard the whole archive once any processes using that
   checkout have finished. Move ignored local files, such as
   credentials, out of the checkout before ending.
   Once your local default branch includes the landing, you can remove
   the retained branch with `git branch --delete fix/<name>`.
   If cleanup is interrupted or Git refuses to unregister the worktree,
   the command restores the original path when possible and reports where
   the files are retained. An archive whose registration is already gone
   remains detached from the repository. If files returned to the original
   path before Git updated its registration, use `git worktree repair <path>`
   from the primary checkout.

## Partial checkout recovery

If `start` prints a checkout path and base after setup stops, fix the
underlying Git error and inspect the checkout before restoring files.
Record the printed base with
`git update-ref refs/worktree/protonmailcli/session-base <base>` from the
session checkout. In a still-empty checkout, finish with
`git restore --source=HEAD --staged --worktree -- .`.

Landing requires Git, Python 3.9 or newer, the project's macOS release toolchain and an
authenticated Codex CLI. Git 2.54 or newer supports config-based Git hooks.
Set `PROTONMAILCLI_CODEX` to select a different
installed Codex executable. Review output, the release check log and the
version-stamped binary are retained under
`~/Library/Logs/protonmailcli/sessions/`. The landing checks clear Proton Mail
variables and use the project's Make and Go settings.

Use `scripts/session land` for publication so the exact commits pass review
and qualification. Those checks are enforced by the session command. GitHub's
existing release-check workflow also runs after a push to `master` or `main`.
Run `make session-script-test` to exercise changes to the session helper
against disposable local Git remotes.

## Archived sessions

The session commands preserve different forms of recovery data.

- `scripts/session end` retains the local branch and prints the path to the
  archived checkout files.
- `scripts/session prune --apply` records each clean landed checkout’s HEAD
  under `refs/archive/worktree/<checkout-name>` before removal. A missing
  checkout has no working directory to archive.
- Older archives may include `refs/archive/branch/<branch-name>` or explicit
  commits capturing abandoned work. Pruning never commits dirty files.

List archived commits with `git for-each-ref refs/archive`. To inspect one,
replace the example checkout name below with a name from that listing and
choose an unused destination.

```bash
name=protonmailcli-example
git worktree add --detach "/tmp/$name" "refs/archive/worktree/$name"
```

Only delete a ref once its work is confirmed landed or unwanted. Check the
exact ref first. For example, `git update-ref -d refs/archive/worktree/protonmailcli-example`
deletes that one archived reference.

## Hooks

Run the installer once per clone:

```bash
python3 -B scripts/install-hooks.py
```

It writes `pre-commit` and `commit-msg` launchers into the clone's shared hooks
directory, so one run covers the main checkout and every session worktree,
present and future. Each launcher execs the tracked hook under `.githooks/` in
whichever worktree the commit is made from, and exits cleanly when that file is
absent, so a branch cut before the hooks existed still commits.

- `pre-commit` checks staged whitespace, runs `gofmt` over staged Go files and
  runs the docs-reality check over staged Markdown.
- `commit-msg` requires a blank line after the subject.

`core.hooksPath` is deliberately left unset. `scripts/session land` resolves the
repository's own pre-push hook through `git rev-parse --git-path` and rehearses
it against a disposable transport before the real push; repointing the hooks
directory would change what that resolves to. The installer refuses to run if
`core.hooksPath` has been set.

## Pruning sessions

`scripts/session list` shows every session worktree with its short HEAD, its
state, its last commit date and why it is in that state:

```bash
scripts/session list
```

The survey uses the locally recorded default branch from the last fetch.
A session can appear unlanded until you fetch again. A missing directory
appears as `missing`. For existing checkouts, changes visible in
`git status --porcelain` take precedence over the commit status.

Preview the proposed removals from the main checkout.

```bash
scripts/session prune
```

**Ignored files can be deleted even in a clean checkout.** The survey skips
ignored files and removal uses `git worktree remove --force`. The archive
preserves the commit only. It cannot recover ignored credentials, local
settings or other uncommitted files.

**Check missing registrations too.** Run `git worktree list --porcelain`
from the main checkout and inspect the HEAD of every missing entry. Pruning
skips both the landing check and the archive step for missing directories.
Removing a registration can discard the only reference to unlanded commits,
especially for a detached checkout. Before pruning, save each needed HEAD
under a separate ref, for example with `git branch recovery/example <commit>`
using a new branch name and the exact recorded commit. Verify the branch tip.
If a directory may be temporarily offline or a HEAD is unclear, defer pruning.

Before applying, stop processes writing to the candidate worktrees. In every
existing candidate run `git status --short --ignored --untracked-files=all`.
Move ignored files you need outside the worktrees, including credentials.
Keep any checkout you are unsure about. The command applies to all eligible
worktrees, so defer pruning if any candidate is unsafe.

Review the proposal again. Only then run `scripts/session prune --apply`
from the main checkout. It surveys the worktrees again, removes clean landed
checkouts and clears missing registrations. It keeps dirty and unlanded
checkouts. See [Archived sessions](#archived-sessions) for commit recovery.
