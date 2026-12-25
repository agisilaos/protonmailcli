"""Create and inspect session worktrees and guard their indexes."""

from contextlib import contextmanager
import os
from pathlib import Path
import re
import subprocess

from session_git import (
    ROOT, SessionError, checkout_inspection, fetch_default, git, hooks_disabled,
    origin_endpoint,
)

SESSION_NAME = re.compile(r"[a-z0-9]+(?:-[a-z0-9]+)*")
SESSION_BASE = "refs/worktree/protonmailcli/session-base"


class DirtyCheckout(SessionError):
    pass


def worktree_path(main_checkout, name):
    return main_checkout.with_name(f"{main_checkout.name}-{name}")


def session_origin(checkout):
    metadata = Path(git("rev-parse", "--absolute-git-dir", cwd=checkout))
    return metadata / "protonmailcli-session-origin"


def start(main_checkout, name):
    if not SESSION_NAME.fullmatch(name):
        raise SessionError("use a session name such as mailbox-preview")
    remote, config = origin_endpoint()
    branch, base = fetch_default(remote, config)
    session = f"fix/{name}"
    if session == branch:
        raise SessionError("the session branch name matches the remote default branch")
    path = worktree_path(main_checkout, name)
    if path.exists() or path.is_symlink():
        raise SessionError(f"the session checkout path already exists: {path}")
    try:
        git(*hooks_disabled(), "-c", f"core.hooksPath={os.devnull}", "worktree", "add",
            "--no-checkout", "--no-track", "-b", session, path, base)
        with session_origin(path).open("xb") as record:
            record.write(os.fsencode(path))
        git("update-ref", SESSION_BASE, base, cwd=path)
        git(
            *hooks_disabled(cwd=path),
            "-c", f"core.hooksPath={os.devnull}",
            "restore", "--source=HEAD", "--staged", "--worktree", "--", ".", cwd=path, umask=0o022,
        )
    except (OSError, subprocess.CalledProcessError, KeyboardInterrupt) as error:
        if not path.exists():
            raise
        raise SessionError(
            f"setup stopped with the checkout preserved at {path} and base {base}; "
            "see partial checkout recovery in docs/development-sessions.md"
        ) from error
    print(f"Session checkout: {path} (origin/{branch} at {base})")


def current_session(main_checkout, cwd=ROOT, original=ROOT, *, pruning=False):
    branch = git("branch", "--show-current", cwd=cwd)
    name = branch.removeprefix("fix/")
    if name == branch or not SESSION_NAME.fullmatch(name) or original != worktree_path(main_checkout, name):
        raise SessionError("run from the checkout made by scripts/session start")
    try:
        base = git("show-ref", "--hash", "--verify", "--", SESSION_BASE, cwd=cwd, reject_warnings=True)
    except subprocess.CalledProcessError as error:
        raise SessionError("this checkout has no session record from scripts/session start") from error
    for marker in (
        "rebase-merge", "rebase-apply", "sequencer", "MERGE_HEAD",
        "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_START",
        "NOTES_MERGE_PARTIAL", "NOTES_MERGE_REF", "NOTES_MERGE_WORKTREE",
    ):
        path = git("rev-parse", "--path-format=absolute", "--git-path", marker, cwd=cwd)
        if Path(path).exists():
            raise SessionError("finish the Git operation in this checkout first")
    inspection = checkout_inspection(cwd)
    if git(*inspection, "status", "--porcelain", "--untracked-files=all", cwd=cwd, reject_warnings=pruning):
        raise DirtyCheckout("commit the session's changes or set them aside before continuing")
    if git(*inspection, "ls-files", "--others", "--ignored", "--exclude-standard", cwd=cwd, reject_warnings=pruning):
        raise DirtyCheckout("move ignored files out of the session checkout before continuing")
    tracked = git(*inspection, "ls-files", "-v", "-z", cwd=cwd, reject_warnings=pruning).split("\0")
    if any(entry.startswith("S ") or entry[:1].islower() for entry in tracked):
        raise SessionError("restore normal index tracking before continuing")
    if git(*inspection, "rev-parse", "--shared-index-path", cwd=cwd, reject_warnings=pruning):
        raise SessionError("disable the split index in the session checkout before continuing")
    return branch, base


def owns_index_lock(path, handle):
    try:
        return os.path.samestat(path.stat(), os.fstat(handle.fileno()))
    except FileNotFoundError:
        return False


@contextmanager
def locked_index(path):
    with path.open("xb") as lock:
        try:
            yield lock
        finally:
            if owns_index_lock(path, lock):
                path.unlink()


def require_session_origin(checkout, original):
    if Path(git("rev-parse", "--show-toplevel", cwd=checkout)) != checkout:
        raise SessionError("Git is inspecting a different checkout")
    refs = git("for-each-ref", "--format=%(refname)", "refs/worktree/", "refs/bisect/",
               "refs/rewritten/", cwd=checkout, reject_warnings=True)
    if any(ref != SESSION_BASE for ref in refs.splitlines()):
        raise SessionError("checkout holds additional worktree references")
    record = session_origin(checkout)
    # Git omits dangling symbolic refs from for-each-ref. Inspect loose
    # private refs too, including lock files for updates still in progress.
    storage = git("rev-parse", "--show-ref-format", cwd=checkout)
    if storage not in ("files", "--show-ref-format"):  # Older Git echoes unknown options.
        raise SessionError("cannot inspect private references in this Git storage format")
    # Root refs such as SAVED_HEAD live beside HEAD, outside refs/.
    for entry in record.parent.iterdir():
        if entry.name.isupper() and entry.name not in {"HEAD", "FETCH_HEAD", "COMMIT_EDITMSG"}:
            raise SessionError("checkout holds additional worktree references")
    pending = [record.parent / "refs"]
    while pending:
        directory = pending.pop()
        if directory.is_symlink():
            raise SessionError("cannot inspect redirected worktree references")
        for entry in directory.iterdir():
            if entry.is_dir() and not entry.is_symlink():
                pending.append(entry)
            elif entry != record.parent / SESSION_BASE or entry.is_symlink():
                raise SessionError("checkout holds additional worktree references")
    if not record.is_file() or record.read_bytes() != os.fsencode(original):
        raise SessionError("cannot verify original session path")
