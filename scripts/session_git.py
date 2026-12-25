"""Run Git with the session environment and verify the origin and its default branch."""

from functools import cache
import os
from pathlib import Path
import re
import subprocess

from session_transport import LOOKUP_REMOTE, config_entries, transport_environment

ROOT = Path(__file__).resolve().parents[1]
SHELL_ENV = {"BASH_ENV", "BASHOPTS", "CDPATH", "ENV", "SHELLOPTS"}


class SessionError(Exception):
    pass


@cache
def session_environment():
    result = subprocess.run(
        ["git", "rev-parse", "--local-env-vars"], text=True, stdout=subprocess.PIPE,
    )
    if result.returncode:
        raise SessionError("could not determine Git's repository-local environment variables")
    local = set(result.stdout.splitlines()) | SHELL_ENV | {
        "GIT_ATTR_SOURCE", "GIT_EXTERNAL_DIFF", "GIT_NAMESPACE", "GIT_QUARANTINE_PATH",
    }
    return {
        key: value for key, value in os.environ.items()
        if key not in local and not key.startswith(("BASH_FUNC_", "GIT_CONFIG_KEY_", "GIT_CONFIG_VALUE_"))
    }


def git(*args, cwd=ROOT, capture=True, extra_env=None, input_text=None, umask=-1, reject_warnings=False, raw=False):
    env = {**session_environment(), "GIT_NO_REPLACE_OBJECTS": "1", "GIT_GRAFT_FILE": ""}
    env.update(extra_env or {})
    result = subprocess.run(
        ["git", "-C", cwd, *args],
        check=True,
        stdout=subprocess.PIPE if capture else None,
        stderr=subprocess.PIPE if reject_warnings else None,
        text=not raw,
        env=env,
        input=input_text,
        umask=umask,
    )
    if reject_warnings and result.stderr:
        raise SessionError("Git reported a warning during checkout inspection")
    if raw:
        return result.stdout
    return result.stdout.rstrip("\n") if capture else None


def configured_hook_events(cwd=ROOT, extra_env=None):
    config = git("config", "--null", "--list", "--includes", cwd=cwd, extra_env=extra_env)
    keys = (setting.partition("\n")[0] for setting in config.split("\0"))
    return dict.fromkeys(key for key in keys if key.startswith("hook.") and key.endswith(".event"))


def hooks_disabled(cwd=ROOT, extra_env=None):
    return [part for key in configured_hook_events(cwd, extra_env) for part in ("-c", f"{key}=")]


def checkout_inspection(cwd=ROOT):
    return [*hooks_disabled(cwd), "-c", f"core.hooksPath={os.devnull}", "-c", "core.fsmonitor=false"]


def default_tip(remote, config):
    env = transport_environment(config, session_environment(), remote)
    rows = git(
        f"--git-dir={os.devnull}", "ls-remote", "--symref", "--", LOOKUP_REMOTE, "HEAD",
        extra_env=env,
    ).splitlines()
    refs = [row for row in rows if row.endswith("\tHEAD")]
    if len(refs) == 2:
        ref, sha = refs
        branch = re.fullmatch(r"ref: refs/heads/(.+)\tHEAD", ref)
        commit = re.fullmatch(r"([0-9a-f]{40}|[0-9a-f]{64})\tHEAD", sha)
        if branch and commit:
            return branch[1], commit[1]
    raise SessionError("could not resolve the default branch of origin")


def fetch_default(remote, config, git_options=()):
    branch, _ = default_tip(remote, config)
    ref = f"refs/heads/{branch}"
    git(*git_options, "fetch", "--no-tags", "--no-prune", "--no-prune-tags", "--refmap=", "--",
        "origin", ref)
    base = git("rev-parse", "--verify", "FETCH_HEAD")
    if default_tip(remote, config) != (branch, base):
        raise SessionError("origin's default branch changed during fetch; retry")
    return branch, base


def absolute_endpoint(url):
    if re.match(r"^[^/]*:", url):
        return url
    return str((ROOT / Path(url).expanduser()).resolve())


def origin_endpoint(push=False):
    config = git("config", "--null", "--list", "--includes")
    if any(key == "remote.origin.vcs" and value for key, value in config_entries(config)):
        raise SessionError("origin must use a standard Git transport without remote.origin.vcs")
    remote = git("remote", "get-url", "origin")
    if push and remote != git("remote", "get-url", "--push", "--all", "origin"):
        raise SessionError("origin must use the same single URL for fetch and push")
    return absolute_endpoint(remote), config


def require_ancestor(ancestor, descendant, message):
    try:
        git("merge-base", "--is-ancestor", ancestor, descendant)
    except subprocess.CalledProcessError as error:
        raise SessionError(message) from error


def is_ancestor(ancestor, descendant, cwd=ROOT):
    try:
        git("merge-base", "--is-ancestor", ancestor, descendant, cwd=cwd, reject_warnings=True)
        return True
    except subprocess.CalledProcessError:
        return False


def default_base(main_checkout):
    """Origin's default branch as the last fetch left it, without touching the network.

    A cleanup command must work offline, so this reads the remote-tracking ref
    rather than asking the remote. A session that landed after the last fetch
    therefore reads as unlanded, which holds it back rather than removing it.
    """
    try:
        branch = git("symbolic-ref", "--quiet", "refs/remotes/origin/HEAD", cwd=main_checkout)
        if branch.startswith("refs/remotes/origin/"):
            base = git("show-ref", "--hash", "--verify", "--", branch, cwd=main_checkout, reject_warnings=True)
            return branch.removeprefix("refs/remotes/origin/"), base
    except (subprocess.CalledProcessError, UnicodeDecodeError, SessionError):
        pass
    return None, None
