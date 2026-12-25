"""Survey worktrees offline and prune eligible sessions through the shared archive path."""

import os
from pathlib import Path
import subprocess

from session_archive import archive_checkout, require_unused_archive
from session_checkout import (
    DirtyCheckout, current_session, require_session_origin, session_origin,
)
from session_git import ROOT, SessionError, default_base, git, is_ancestor


def inspect_session(main_checkout, checkout, default, base):
    if checkout.is_symlink() or (checkout / ".git").is_symlink() or not checkout.is_dir():
        raise SessionError("missing or redirected checkout")
    common = git("rev-parse", "--path-format=absolute", "--git-common-dir", cwd=checkout)
    if Path(common) != main_checkout / ".git" or not (checkout / ".git").is_file():
        raise SessionError("not a linked checkout of this repository")
    if os.path.lexists(session_origin(checkout).with_name("index.lock")):
        raise SessionError("checkout index is locked")
    session, session_base = current_session(main_checkout, cwd=checkout, original=checkout, pruning=True)
    require_session_origin(checkout, checkout)
    if session == default:
        raise SessionError("default branch")
    if ROOT == checkout or Path.cwd().is_relative_to(checkout):
        raise SessionError("current checkout")
    head = git("rev-parse", "HEAD", cwd=checkout)
    if head == session_base or not is_ancestor(session_base, head, cwd=main_checkout):
        raise SessionError("no commits built on the recorded session base")
    if not base:
        raise SessionError("cannot verify origin/HEAD, run git remote set-head origin --auto")
    if not is_ancestor(head, base, cwd=main_checkout):
        return {"state": "unlanded", "detail": "HEAD is not on the default branch"}
    reference = f"refs/archive/worktree/{checkout.name}"
    require_unused_archive(main_checkout, reference)
    return {"state": "landed", "detail": "reached the default branch",
            "session": session, "session_base": session_base, "head": head, "ref": reference}


def survey(main_checkout):
    records = git("worktree", "list", "--porcelain", "-z", cwd=main_checkout, raw=True)
    default, base = default_base(main_checkout)
    rows = []
    for record in records.rstrip(b"\0").split(b"\0\0"):
        fields = dict(field.partition(" ")[::2] for field in os.fsdecode(record).split("\0"))
        checkout = Path(fields["worktree"])
        if checkout == main_checkout:
            continue
        row = {"path": checkout, "head": fields.get("HEAD", "-"), "state": "protected"}
        if not checkout.exists():
            row.update(state="missing", detail="checkout unavailable")
        elif "locked" in fields:
            row.update(detail="locked worktree")
        elif not fields.get("branch", "").startswith("refs/heads/fix/"):
            row.update(detail="not a session branch")
        else:
            try:
                row.update(inspect_session(main_checkout, checkout, default, base))
            except DirtyCheckout as error:
                row.update(state="dirty", detail=str(error))
            except SessionError as error:
                row.update(detail=str(error))
            except (OSError, UnicodeDecodeError, subprocess.CalledProcessError):
                row.update(detail="could not verify checkout")
        if "HEAD" in fields and fields["HEAD"].strip("0"):
            try:
                row["activity"] = git("log", "-1", "--format=%cr", fields["HEAD"], cwd=main_checkout)
            except subprocess.CalledProcessError:
                row.update(state="protected", detail="could not read recorded HEAD")
        rows.append(row)
    return rows


def list_sessions(main_checkout):
    rows = survey(main_checkout)
    print(f"{main_checkout}  (main checkout)")
    if not rows:
        print("No session worktrees.")
        return
    for row in sorted(rows, key=lambda row: row["path"].name):
        head = row["head"][:9]
        activity = row.get("activity", "unknown")
        print(f"{row['path']}  {head}  {row['state']:<8}  "
              f"last commit {activity}  ({row['detail']})")


def prune(main_checkout, apply_changes):
    rows = survey(main_checkout)
    removable = [row for row in rows if row["state"] == "landed"]
    for row in rows:
        action = ("remove" if apply_changes else "would") if row["state"] == "landed" else "keep"
        print(f"{action:<7} {row['path']}: {row['detail']}")

    if not removable:
        print("\nNothing to prune.")
        return
    if not apply_changes:
        print(f"\n{len(removable)} worktree(s) would be removed. Run with --apply to do it.")
        return

    for row in removable:
        checkout = row["path"]
        try:
            current = inspect_session(main_checkout, checkout, *default_base(main_checkout))
            if current["state"] != "landed" or any(
                current[key] != row[key] for key in ("session", "session_base", "head")
            ):
                raise SessionError("checkout changed during cleanup")
            archive_checkout(main_checkout, checkout, row["session"], row["session_base"],
                             row["head"], archive_ref=row["ref"])
        except (SessionError, OSError, UnicodeDecodeError, subprocess.CalledProcessError) as error:
            raise SessionError(f"prune stopped at {checkout}: {error}") from error
    print(f"\nRemoved {len(removable)} worktree(s). "
          f"{len(rows) - len(removable)} kept. Archived refs: git for-each-ref refs/archive")
