"""Capture only offline help, validating the entire manifest before running it."""

from __future__ import annotations

import os
from pathlib import Path
import re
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
        for name in pages:
            (Path(folder) / name).replace(destination / name)


if __name__ == "__main__":
    capture(*map(Path, sys.argv[1:]))
