"""Close a session and recover its files and registration if cleanup is interrupted."""

import os
from pathlib import Path
import subprocess
import tempfile

from session_checkout import (
    current_session, locked_index, owns_index_lock, require_session_origin, session_origin,
)
from session_git import (
    ROOT, SessionError, default_base, default_tip, fetch_default, git, is_ancestor,
    origin_endpoint, require_ancestor,
)


def registered_worktree(path, main_checkout):
    records = git("worktree", "list", "--porcelain", "-z", cwd=main_checkout, raw=True)
    return b"worktree " + os.fsencode(path) in records.split(b"\0")


def end(main_checkout):
    session, session_base = current_session(main_checkout)
    head = git("rev-parse", "HEAD")
    remote, config = origin_endpoint()
    branch, base = fetch_default(remote, config)
    if session == branch:
        raise SessionError("the default branch cannot be ended")
    require_ancestor(head, base, f"session HEAD is not on origin/{branch}")
    if current_session(main_checkout) != (session, session_base) or git("rev-parse", "HEAD") != head:
        raise SessionError("the session changed during cleanup; run end again")
    if default_tip(remote, config) != (branch, base):
        raise SessionError("origin's default branch changed during cleanup; run end again")
    archive_checkout(main_checkout, ROOT, session, session_base, head)
    print(f"Ended {session}; the local branch is retained")


def archive_checkout(main_checkout, checkout, session, session_base, head, archive_ref=None):
    # Move the checkout away from its working path before the last inspection.
    # A refused cleanup restores the original path or leaves the files at the
    # holding path if something else has occupied the original one.
    original_gitfile = (checkout / ".git").read_bytes()
    known_gitfiles = {original_gitfile}
    holding = Path(tempfile.mkdtemp(prefix=f".{checkout.name}-end-", dir=checkout.parent))
    moved = holding / "checkout"
    archive = holding / "files"
    gitfile = holding / "worktree-gitfile"
    try:
        with locked_index(session_origin(checkout).with_name("index.lock")) as lock:
            git("worktree", "move", checkout, moved, cwd=main_checkout)
            if not owns_index_lock(session_origin(moved).with_name("index.lock"), lock):
                raise SessionError("checkout index lock changed during cleanup")
            if (current_session(main_checkout, cwd=moved, original=checkout, pruning=bool(archive_ref)) != (session, session_base)
                    or git("rev-parse", "HEAD", cwd=moved) != head):
                raise SessionError("the session changed before removal")
            if archive_ref:
                require_session_origin(moved, checkout)
                require_unused_archive(main_checkout, archive_ref)
                default, base = default_base(main_checkout)
                if not base or session == default or not is_ancestor(head, base, cwd=main_checkout):
                    raise SessionError("session is no longer eligible for pruning")
                git("update-ref", "--no-deref", archive_ref, head, "", cwd=main_checkout)
                print(f"archived {archive_ref}")
            (moved / ".git").rename(gitfile)
            moved.rename(archive)
            # Git only removes the registration of the now-missing worktree.
            # Processes still in that directory continue writing to the archive.
            try:
                git("worktree", "remove", moved, cwd=main_checkout)
            except (OSError, subprocess.CalledProcessError) as error:
                raise SessionError("could not unregister the checkout") from error
    except (SessionError, OSError, UnicodeDecodeError, subprocess.CalledProcessError, KeyboardInterrupt) as error:
        if archive.exists() or moved.exists():
            try:
                if checkout.exists() or checkout.is_symlink():
                    raise SessionError("the original path or worktree registration is unavailable")
                if registered_worktree(moved, main_checkout):
                    if archive.exists():
                        archive.rename(moved)
                    if gitfile.exists():
                        gitfile.rename(moved / ".git")
                    known_gitfiles.add((moved / ".git").read_bytes())
                    git("worktree", "move", moved, checkout, cwd=main_checkout)
                elif (registered_worktree(checkout, main_checkout) and moved.is_dir()
                      and (moved / ".git").read_bytes() == original_gitfile):
                    moved.rename(checkout)
                else:
                    raise SessionError("the original worktree registration is unavailable")
                if not registered_worktree(checkout, main_checkout):
                    nested = checkout / moved.name
                    if registered_worktree(nested, main_checkout):
                        git("worktree", "move", nested, moved, cwd=main_checkout)
                    raise SessionError("Git did not restore the worktree at its original path")
            except (SessionError, OSError, UnicodeDecodeError, subprocess.CalledProcessError, KeyboardInterrupt) as restore_error:
                location = archive if archive.exists() else moved
                if not location.exists() and (checkout / moved.name).exists():
                    location = checkout / moved.name
                if not location.exists():
                    try:
                        if (checkout / ".git").read_bytes() in known_gitfiles:
                            location = checkout
                    except OSError:
                        pass
                pointer = gitfile if gitfile.exists() else location / ".git"
                raise SessionError(
                    f"could not restore the checkout; files at {location}, Git pointer at {pointer}"
                ) from restore_error
            if isinstance(error, SessionError):
                raise SessionError(f"{error}; restored {checkout}") from error
        raise
    finally:
        if not moved.exists() and not archive.exists():
            holding.rmdir()
    print(f"Checkout archive retained at {holding}", flush=True)


def require_unused_archive(main_checkout, reference):
    try:
        git("check-ref-format", reference, cwd=main_checkout)
    except subprocess.CalledProcessError as error:
        raise SessionError("invalid archive reference") from error
    # for-each-ref omits symbolic references whose targets have disappeared.
    try:
        git("symbolic-ref", "--quiet", "--no-recurse", reference, cwd=main_checkout)
    except subprocess.CalledProcessError as error:
        if error.returncode != 1:
            raise
        if not git("for-each-ref", "--format=%(refname)", reference, cwd=main_checkout):
            return
    raise SessionError(f"archive already exists at {reference}")
