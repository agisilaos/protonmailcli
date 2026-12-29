"""Capture only offline help, validating the entire manifest before running it."""

from __future__ import annotations

import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import sys
import tempfile


def topics(manifest: Path) -> dict[str, list[str]]:
    result = {}
    for number, line in enumerate(manifest.read_text().splitlines(), 1):
        if not line or line.startswith("#"):
            continue
        name, _, command = line.partition("\t")
        if not re.fullmatch(r"[a-z0-9][a-z0-9-]*\.txt", name) or name in result:
            raise SystemExit(f"{manifest}:{number}: invalid or duplicate filename {name!r}")
        # A flag taking a value could consume --help and execute the command.
        if not re.fullmatch(r"(?:[a-z][a-z-]* ){0,3}--help", command):
            raise SystemExit(f"{manifest}:{number}: expected a command path followed by --help")
        result[name] = command.split()
    if not result:
        raise SystemExit("empty help manifest")
    return result


def publish(staged: Path, destination: Path, pages: dict[str, list[str]]) -> None:
    backup = Path(tempfile.mkdtemp(prefix=".help-backup-", dir=destination))
    installed = []
    keep_backup = False
    try:
        # Validate every target and preserve existing files before the first rename.
        for name in pages:
            target = destination / name
            try:
                mode = target.lstat().st_mode
            except FileNotFoundError:
                continue
            if not stat.S_ISREG(mode):
                raise SystemExit(f"{target}: expected a regular snapshot file")
            shutil.copy2(target, backup / name)
        try:
            for name in pages:
                (staged / name).replace(destination / name)
                installed.append(name)
        except BaseException:
            for name in reversed(installed):
                original = backup / name
                try:
                    if original.exists():
                        original.replace(destination / name)
                    else:
                        (destination / name).unlink()
                except OSError as error:
                    keep_backup = True
                    print(f"failed to restore {name}: {error}. Check {backup}", file=sys.stderr)
            raise
    finally:
        if not keep_backup:
            shutil.rmtree(backup)


def capture(binary: Path, manifest: Path, destination: Path) -> None:
    pages = topics(manifest)
    args = [binary, "--config", binary.parent / "config.toml", "--state", binary.parent / "state.json"]
    destination.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=destination) as folder:
        for name, command in pages.items():
            local = "0" if name.startswith("bridge-mode-") else "1"
            result = subprocess.run(
                [*args, *command], env=dict(os.environ, PMAIL_USE_LOCAL_STATE=local),
                stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
            )
            heading = b"Usage of " if len(command) > 1 else b"protonmailcli - "
            if result.returncode or not result.stdout.startswith(heading):
                print(f"failed to capture help for {name}", file=sys.stderr, flush=True)
                sys.stderr.buffer.write(result.stdout)
                raise SystemExit(result.returncode or 1)
            (Path(folder) / name).write_bytes(result.stdout)
        publish(Path(folder), destination, pages)


if __name__ == "__main__":
    capture(*map(Path, sys.argv[1:]))
