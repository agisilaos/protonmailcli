"""Rebase in a disposable checkout and install the candidate under the index lock."""

import os
from pathlib import Path
import shutil
import subprocess
import tempfile

from session_checkout import SESSION_BASE, current_session, locked_index, owns_index_lock
from session_git import ROOT, SessionError, checkout_inspection, git, require_ancestor
from session_transport import config_entries


class RetainedCandidate(SessionError):
    pass


def checkout_conversion(cwd):
    config = git("config", "--null", "--list", "--includes", cwd=cwd)
    return {
        key: value for key, value in config_entries(config)
        if key.startswith("filter.") or key in {
            "core.attributesfile", "core.autocrlf", "core.checkroundtripencoding",
            "core.eol", "core.filemode", "core.ignorecase", "core.precomposeunicode",
            "core.protecthfs", "core.protectntfs", "core.safecrlf", "core.sparsecheckout",
            "core.sparsecheckoutcone", "core.symlinks", "index.sparse",
        }
    }


def require_matching_conversion(candidate):
    conversion = checkout_conversion(ROOT)
    if conversion != checkout_conversion(candidate):
        raise SessionError("checkout conversion settings differ between the session and disposable worktree")
    attributes = conversion.get("core.attributesfile")
    if attributes and not Path(attributes).expanduser().is_absolute():
        raise SessionError("use an absolute Git attributes file path before rebasing a session")


def update_session_refs(branch_ref, updates):
    with tempfile.TemporaryDirectory(prefix="protonmailcli-ref-guard-") as directory:
        hook = Path(directory) / "reference-transaction"
        hook.write_text("""#!/bin/sh
if [ "$1" = prepared ]; then
    branch=$(git symbolic-ref --quiet HEAD) || exit 1
    if [ "$branch" != "$PROTONMAILCLI_EXPECTED_BRANCH" ]; then
        echo "session: the checked-out branch changed during installation" >&2
        exit 1
    fi
fi
""")
        hook.chmod(0o700)
        git(
            *checkout_inspection(), "-c", "hook.reference-transaction.enabled=true",
            "-c", f"core.hooksPath={directory}", "update-ref", "--stdin",
            input_text=updates, extra_env={"PROTONMAILCLI_EXPECTED_BRANCH": branch_ref},
        )


def install_candidate(candidate, head, original_head, branch_ref, previous_base, base):
    require_matching_conversion(candidate)
    options = checkout_inspection(candidate)
    metadata = git("rev-parse", "--absolute-git-dir", cwd=candidate)
    live_index = Path(git("rev-parse", "--path-format=absolute", "--git-path", "index"))
    prepared_index = candidate.parent / "installation-index"
    index_lock = live_index.with_name("index.lock")
    receipt = f"refs/worktree/protonmailcli/install/{candidate.parent.name}"
    retained = False
    # Hold Git's live index lock while the candidate's detached checkout
    # updates the live files against a private copy of the index.
    checkout = [
        *options, "-c", "core.splitIndex=false", f"--git-dir={metadata}", f"--work-tree={ROOT}",
        "checkout", "--no-overwrite-ignore", "--detach",
    ]
    env = {"GIT_INDEX_FILE": str(prepared_index)}
    git(*options, "update-ref", "--no-deref", "HEAD", original_head, head, cwd=candidate)
    try:
        with locked_index(index_lock) as lock:
            if (git("symbolic-ref", "--quiet", "HEAD") != branch_ref
                    or git("rev-parse", "HEAD") != original_head
                    or git("rev-parse", SESSION_BASE) != previous_base):
                raise SessionError("the session changed before applying the candidate")
            if git(*checkout_inspection(), "status", "--porcelain", "--untracked-files=all"):
                raise SessionError("the session index or files changed before applying the candidate")
            ready = False
            checkout_started = False
            try:
                if live_index.exists():
                    shutil.copy2(live_index, prepared_index)
                checkout_started = True
                git(*checkout, head, extra_env=env, capture=False, umask=0o022)
                with prepared_index.open("rb") as source:
                    shutil.copyfileobj(source, lock)
                lock.flush()
                os.fsync(lock.fileno())
                ready = True
                update_session_refs(
                    branch_ref,
                    f"update {branch_ref} {head} {original_head}\n"
                    f"update {SESSION_BASE} {base} {previous_base}\n"
                    f"create {receipt} {head}\n",
                )
                index_lock.replace(live_index)
            except (OSError, subprocess.CalledProcessError, KeyboardInterrupt) as error:
                try:
                    if ready and ref_exists(receipt):
                        if owns_index_lock(index_lock, lock):
                            index_lock.replace(live_index)
                    elif git("rev-parse", "HEAD", cwd=candidate) == head:
                        git(*checkout, original_head, extra_env=env, capture=False, umask=0o022)
                        if git("rev-parse", branch_ref) != original_head or git("rev-parse", SESSION_BASE) != previous_base:
                            raise SessionError("session refs changed during candidate installation")
                    elif checkout_started:
                        raise SessionError("candidate checkout did not complete") from error
                except (SessionError, OSError, subprocess.CalledProcessError, KeyboardInterrupt) as recovery_error:
                    retained = True
                    raise RetainedCandidate(
                        f"candidate {head} recovery files retained at {candidate.parent}"
                    ) from recovery_error
                raise
    finally:
        if not retained:
            if ref_exists(receipt):
                git(*checkout_inspection(), "update-ref", "-d", receipt, head)
            prepared_index.unlink(missing_ok=True)
            git(*options, "update-ref", "--no-deref", "HEAD", head, cwd=candidate)


def ref_exists(ref):
    try:
        git("rev-parse", "--verify", "--quiet", ref)
    except subprocess.CalledProcessError as error:
        if error.returncode != 1:
            raise
        return False
    return True


def rebase_candidate(main_checkout, session, previous_base, base, original_head):
    branch_ref = f"refs/heads/{session}"
    base_update = f"update {SESSION_BASE} {base} {previous_base}\n"
    if git("merge-base", base, original_head) == base:
        update_session_refs(branch_ref, f"verify {branch_ref} {original_head}\n{base_update}")
        return original_head

    holding = Path(tempfile.mkdtemp(prefix="protonmailcli-rebase-"))
    candidate = holding / "checkout"
    retained = False
    try:
        git(*checkout_inspection(), "worktree", "add", "--detach", "--no-checkout",
            candidate, original_head)
        options = checkout_inspection(candidate)
        try:
            require_matching_conversion(candidate)
            git(*options, "restore", "--source=HEAD", "--staged", "--worktree", "--", ".", cwd=candidate)
            try:
                git(
                    *options, "rebase", "--merge", "--no-autostash", "--no-update-refs",
                    "--no-fork-point", "--no-rebase-merges", "--reapply-cherry-picks", base,
                    cwd=candidate, capture=False,
                )
            except (subprocess.CalledProcessError, KeyboardInterrupt) as error:
                marker = git("rev-parse", "--path-format=absolute", "--git-path", "rebase-merge", cwd=candidate)
                if Path(marker).exists():
                    git(*options, "rebase", "--abort", cwd=candidate)
                if isinstance(error, subprocess.CalledProcessError):
                    raise SessionError(f"rebase onto {base} did not complete; see conflict recovery in the runbook") from error
                raise
            head = git("rev-parse", "HEAD", cwd=candidate)
            require_ancestor(base, head, "the candidate must be a fast-forward from the reviewed base")
            if current_session(main_checkout) != (session, previous_base) or git("rev-parse", "HEAD") != original_head:
                raise SessionError("the session changed during rebase; run land again")
            install_candidate(candidate, head, original_head, branch_ref, previous_base, base)
            if git("branch", "--show-current") != session or git("rev-parse", "HEAD") != head:
                raise SessionError("the session changed during candidate installation; run land again")
            return head
        except RetainedCandidate:
            retained = True
            raise
        finally:
            if not retained:
                try:
                    remove_flags = ["--force"] if {path.name for path in candidate.iterdir()} == {".git"} else []
                    git(*checkout_inspection(), "worktree", "remove", *remove_flags, candidate)
                except (OSError, subprocess.CalledProcessError) as error:
                    raise SessionError(f"temporary rebase worktree retained at {candidate}") from error
    finally:
        if not candidate.exists():
            holding.rmdir()
