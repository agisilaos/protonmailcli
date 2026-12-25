"""Coordinate landing, isolated review and release qualification."""

import json
import os
from pathlib import Path
import subprocess
import tempfile

from session_checkout import current_session
from session_git import (
    ROOT, SessionError, checkout_inspection, default_tip, fetch_default, git, origin_endpoint,
    require_ancestor, session_environment,
)
from session_push import push_qualified
from session_rebase import rebase_candidate

QUALIFICATION_ENV = {
    "GOENV", "GOFLAGS", "GOWORK", "GNUMAKEFLAGS",
    "MAKEFILES", "MAKEFLAGS", "MAKELEVEL", "MAKEOVERRIDES", "MFLAGS",
}


def run_logged(command, path, cwd=ROOT, extra_env=None):
    env = {
        key: value for key, value in session_environment().items()
        if not key.startswith("PMAIL_") and key not in QUALIFICATION_ENV
    }
    env.update(extra_env or {})
    print(f"Running {command[0]} (log: {path})", flush=True)
    with path.open("w") as log:
        result = subprocess.run(
            command, cwd=cwd, stdin=subprocess.DEVNULL,
            stdout=log, stderr=subprocess.STDOUT, env=env,
        )
    if result.returncode:
        raise SessionError(f"{command[0]} exited {result.returncode}; see {path}")


def review(base, head, evidence, checkout, env):
    schema = evidence / "review-schema.json"
    schema.write_text(json.dumps({
        "type": "object",
        "properties": {
            "findings": {"type": "array", "items": {"type": "string"}},
        },
        "required": ["findings"],
        "additionalProperties": False,
    }))
    verdict = evidence / "review.json"
    run_logged([
        os.environ.get("PROTONMAILCLI_CODEX", "codex"), "exec",
        "--sandbox", "read-only", "--ephemeral", "--output-schema", schema,
        "--output-last-message", verdict,
        f"Statically review the committed change from {base} to {head} in this checkout. "
        f"Use git diff --no-ext-diff --no-textconv {base} {head} and read relevant tracked code. The caller runs "
        "tests and records any checkpoint separately. Keep your work read-only. "
        "Report actionable regressions, safety issues, or missed requirements in the "
        "documented workflow. Treat the remote service and configured hooks as trusted. "
        "Give a path and line for each finding. Return an empty findings "
        "array when the static review is complete and there are no actionable findings. "
        "If the committed diff cannot be read, report that as a finding.",
    ], evidence / "review.log", cwd=checkout, extra_env=env)
    try:
        result = json.loads(verdict.read_text())
        findings = result["findings"]
        if (set(result) != {"findings"} or not isinstance(findings, list)
                or not all(isinstance(item, str) and item.strip() for item in findings)):
            raise ValueError("invalid findings")
    except (OSError, ValueError, TypeError, KeyError) as error:
        raise SessionError(f"Codex produced no valid verdict; see {evidence / 'review.log'}") from error
    if findings:
        raise SessionError(f"Codex reported {len(findings)} finding(s); see {verdict}")


def qualify(session, base, head, evidence):
    with tempfile.TemporaryDirectory(prefix="protonmailcli-qualification-") as directory:
        checkout = Path(directory) / "checkout"
        env = {
            "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1",
            "GIT_ATTR_NOSYSTEM": "1", "GIT_CEILING_DIRECTORIES": str(Path(directory).parent),
        }
        git(
            "clone", "--quiet", "--no-checkout",
            "--template=", "--config", f"core.hooksPath={os.devnull}",
            "--config", f"core.attributesFile={os.devnull}",
            "--no-local", "--single-branch", "--no-tags", "--branch", session, ROOT, checkout,
            cwd=Path(directory), extra_env=env,
        )
        git("remote", "remove", "origin", cwd=checkout, extra_env=env)
        if git("rev-parse", "HEAD", cwd=checkout, extra_env=env) != head:
            raise SessionError("the session changed before qualification; run land again")
        git("restore", "--source=HEAD", "--staged", "--worktree", "--", ".",
            cwd=checkout, extra_env=env, umask=0o022)
        if git("status", "--porcelain", "--untracked-files=all", "--ignored=matching",
               cwd=checkout, extra_env=env):
            raise SessionError("the qualification checkout is dirty")
        review(base, head, evidence, checkout, env)
        run_logged(
            ["scripts/release-check.sh", "--ci"], evidence / "release-check.log", cwd=checkout,
            extra_env={
                **env, "GOENV": "off", "GOWORK": "off",
                "PROTONMAILCLI_RELEASE_CHECK_DIR": str(evidence / "build"),
            },
        )
        binary = evidence / "build" / "protonmailcli"
        if not binary.is_file() or not os.access(binary, os.X_OK):
            raise SessionError(f"the release check did not produce an executable; see {evidence / 'release-check.log'}")


def land(main_checkout, dry_run):
    session, previous_base = current_session(main_checkout)
    original_head = git("rev-parse", "HEAD")
    remote, config = origin_endpoint(push=True)
    no_hooks = checkout_inspection() if dry_run else []
    branch, base = fetch_default(remote, config, git_options=no_hooks)
    if current_session(main_checkout) != (session, previous_base) or git("rev-parse", "HEAD") != original_head:
        raise SessionError("the session changed during fetch; run land again")
    if session == branch:
        raise SessionError("run land from a feature branch")
    require_ancestor(previous_base, base, f"origin/{branch} no longer descends from this session's base")
    if git("rev-list", "--max-count=1", "--merges", f"{base}..HEAD"):
        raise SessionError("session contains merge commits; prepare a linear branch before landing")
    head = rebase_candidate(main_checkout, session, previous_base, base, original_head)
    require_ancestor(base, head, "the candidate must be a fast-forward from the reviewed base")
    if head == base:
        print(f"Session has no commits ahead of origin/{branch}")
        return
    evidence_root = Path.home() / "Library/Logs/protonmailcli/sessions"
    evidence_root.mkdir(parents=True, exist_ok=True)
    evidence = Path(tempfile.mkdtemp(prefix=f"{session[4:]}-", dir=evidence_root))
    qualify(session, base, head, evidence)
    if current_session(main_checkout) != (session, base) or git("rev-parse", "HEAD") != head:
        raise SessionError("the session changed during qualification; run land again")
    if default_tip(remote, config) != (branch, base):
        raise SessionError("origin's default branch changed during qualification; run land again")
    push_qualified(remote, config, session, branch, base, head, dry_run)
    action = "Dry run passed for" if dry_run else "Landed"
    print(f"{action} {head} on origin/{branch}. Evidence: {evidence}")
