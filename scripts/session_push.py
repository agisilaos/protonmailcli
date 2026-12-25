"""Publish the qualified commit through an isolated Git transport and pre-push check."""

import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

from session_git import ROOT, SessionError, git, session_environment
from session_transport import LOOKUP_REMOTE, supports_config_hooks, transport_environment


def push_qualified(remote, config, session, branch, base, head, dry_run):
    git_executable = shutil.which("git")
    if not git_executable:
        raise SessionError("could not locate Git for the pre-push check")
    flags = ["--dry-run"] if dry_run else []
    original_hook = git("rev-parse", "--path-format=absolute", "--git-path", "hooks/pre-push")
    config_hooks = supports_config_hooks(git("version"))
    hook_mode = "configured" if config_hooks else "file"
    if dry_run or (config_hooks and git("config", "--type=bool", "--default=true", "--get",
                                       "hook.pre-push.enabled") == "false"):
        hook_mode = ""
    with tempfile.TemporaryDirectory(prefix="protonmailcli-push-") as directory:
        transport_env = transport_environment(config, {}, remote)
        current_config = git("config", "--null", "--list", "--includes")
        if transport_environment(current_config, {}, remote) != transport_env:
            raise SessionError("origin's transport settings changed during qualification")
        bare = Path(directory) / "transport.git"
        object_format = git("rev-parse", "--show-object-format")
        git(
            "init", "--quiet", "--bare", "--template=", f"--object-format={object_format}", bare,
            cwd=Path(directory),
            extra_env={
                "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1",
                "GIT_CEILING_DIRECTORIES": str(Path(directory).parent),
            },
        )
        objects = git("rev-parse", "--path-format=absolute", "--git-path", "objects")
        (bare / "objects/info/alternates").write_text(f"{objects}\n")
        local_ref = f"refs/heads/{session}"
        git(
            f"--git-dir={bare}", "update-ref", local_ref, head, "",
            cwd=Path(directory), extra_env=transport_env,
        )
        hook_config = {
            key: value for key, value in session_environment().items()
            if key in {"GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM"}
        }
        hook = Path(directory) / "pre-push"
        hook.write_text("""#!/usr/bin/env python3
import errno
import json
import os
import subprocess
import sys
import tempfile

destination = sys.argv[2]
if destination != os.environ["PROTONMAILCLI_QUALIFIED_URL"]:
    sys.exit("session: Git resolved an unexpected push destination")

git = os.environ["PROTONMAILCLI_GIT"]
root = os.environ["PROTONMAILCLI_ORIGINAL_ROOT"]
local_keys = {
    "GIT_CONFIG", "GIT_CONFIG_PARAMETERS", "GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE",
    "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_INDEX_FILE", "GIT_PREFIX",
}
network_env = {key: value for key, value in os.environ.items() if key not in local_keys}
hook_env = {
    key: value for key, value in network_env.items()
    if key not in {"GIT_CONFIG_COUNT", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM"}
    and not key.startswith(("GIT_CONFIG_KEY_", "GIT_CONFIG_VALUE_"))
}
hook_env.update(json.loads(os.environ["PROTONMAILCLI_ORIGINAL_CONFIG"]))
mode = os.environ["PROTONMAILCLI_RUN_PRE_PUSH"]
if mode == "configured":
    with tempfile.NamedTemporaryFile() as refs:
        refs.write(sys.stdin.buffer.read())
        refs.flush()
        status = subprocess.run(
            [git, "hook", "run", "--ignore-missing", f"--to-stdin={refs.name}", "pre-push", "--",
             "origin", destination],
            cwd=root, env=hook_env,
        ).returncode
        if status:
            sys.exit(status)
elif mode == "file":
    original = os.environ["PROTONMAILCLI_ORIGINAL_HOOK"]
    if os.path.isfile(original) and os.access(original, os.X_OK):
        command = [original, "origin", destination]
        try:
            status = subprocess.run(command, cwd=root, env=hook_env).returncode
        except OSError as error:
            if error.errno != errno.ENOEXEC:
                raise
            status = subprocess.run(["/bin/sh", *command], cwd=root, env=hook_env).returncode
        if status:
            sys.exit(status)

advertisement = subprocess.run(
    [git, f"--git-dir={os.devnull}", "ls-remote", "--symref", "--",
     os.environ["PROTONMAILCLI_LOOKUP_REMOTE"], "HEAD"],
    cwd=root, stdout=subprocess.PIPE, text=True, env=network_env,
)
if advertisement.returncode:
    sys.exit(advertisement.returncode)
branch = os.environ["PROTONMAILCLI_QUALIFIED_BRANCH"]
base = os.environ["PROTONMAILCLI_QUALIFIED_BASE"]
expected = {f"ref: refs/heads/{branch}\\tHEAD", f"{base}\\tHEAD"}
if not expected.issubset(advertisement.stdout.splitlines()):
    sys.exit("session: the remote default branch changed before the push")
""")
        hook.chmod(0o700)
        try:
            # The explicit lease compares the remote tip during the push. The
            # caller has already checked that this update is a fast-forward.
            git(
                f"--git-dir={bare}",
                "-c", "hook.pre-push.enabled=true", "-c", f"core.hooksPath={directory}", "push", *flags,
                "--no-follow-tags", "--recurse-submodules=no",
                f"--force-with-lease=refs/heads/{branch}:{base}", "--",
                LOOKUP_REMOTE, f"{local_ref}:refs/heads/{branch}", capture=False,
                extra_env={
                    **transport_env,
                    "PROTONMAILCLI_ORIGINAL_ROOT": str(ROOT),
                    "PROTONMAILCLI_ORIGINAL_CONFIG": json.dumps(hook_config),
                    "PROTONMAILCLI_QUALIFIED_URL": remote,
                    "PROTONMAILCLI_QUALIFIED_BRANCH": branch,
                    "PROTONMAILCLI_QUALIFIED_BASE": base,
                    "PROTONMAILCLI_GIT": os.path.abspath(git_executable),
                    "PROTONMAILCLI_LOOKUP_REMOTE": LOOKUP_REMOTE,
                    "PROTONMAILCLI_RUN_PRE_PUSH": hook_mode,
                    "PROTONMAILCLI_ORIGINAL_HOOK": original_hook,
                },
            )
        except subprocess.CalledProcessError as error:
            raise SessionError(f"git push exited {error.returncode}") from error
