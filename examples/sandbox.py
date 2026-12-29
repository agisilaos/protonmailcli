"""One disposable local session for the checked-in examples and smoke test."""

from __future__ import annotations

import json
from pathlib import Path
import subprocess

OWNER = "demo@example.invalid"
TO = "reader@example.invalid"
OTHER = "editor@example.invalid"


def lesson(title, explanation):
    def describe(example):
        example.title = title
        example.explanation = explanation
        return example
    return describe


def check(actual, expected):
    # Keep checks active under python -O and distinguish JSON booleans from numbers.
    if type(actual) is not type(expected) or actual != expected:
        raise AssertionError(f"expected {expected!r}, got {actual!r}")
    # Python container equality treats True as 1 and False as 0.
    if isinstance(expected, dict):
        for key, value in expected.items():
            check(actual[key], value)
    elif isinstance(expected, (list, tuple)):
        for observed, value in zip(actual, expected):
            check(observed, value)


class Sandbox:
    def __init__(self, binary: Path, folder: Path):
        self.binary = binary.resolve()
        self.folder = folder
        self.config = folder / "config.toml"
        self.state = folder / "state.json"
        self.steps = []
        self.meta = {}

    def write(self, name, content, *, private=False):
        path = self.folder / name
        path.write_text(content, encoding="utf-8")
        if private:
            path.chmod(0o600)
        self.steps.append({"file": name, "content": "[synthetic credential]" if private else content})

    def call(self, *args, stdin="", status=0, error=None, state="state.json", plain=False):
        argv = ["--plain" if plain else "--json", "--no-input",
                "--config", self.config.name, "--state", state, *args]
        env = {
            "HOME": str(self.folder),
            "XDG_DATA_HOME": str(self.folder / "data"),
            "XDG_CONFIG_HOME": str(self.folder / "settings"),
            "PMAIL_USE_LOCAL_STATE": "1",
        }
        result = subprocess.run(
            [self.binary, *argv], cwd=self.folder, env=env, input=stdin.encode(),
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=30,
        )
        stdout, stderr = result.stdout.decode(), result.stderr.decode()
        if result.returncode != status:
            raise AssertionError(f"{argv}: expected exit {status}, got {result.returncode}: {stdout} {stderr}")
        if plain:
            fields = stdout.removesuffix("\n").split("\t")
            check(len(fields), 4)
            check(fields[:3], ["ok", "true", "data"])
            check(len(stdout.splitlines()), 1)
            return json.loads(fields[3])

        envelope = json.loads(stdout)
        check(envelope["ok"], error is None)
        self.meta = envelope["meta"]
        self.steps.append({"argv": argv, "stdin": stdin, "status": status,
                           "stdout": envelope, "stderr": stderr})
        if error is not None:
            check(envelope["error"]["code"], error)
            return envelope["error"]
        data = envelope["data"]
        preview = args[:1] == ("--dry-run",)
        command = args[1:3] if preview else args[:2]
        if command == ("message", "send"):
            check(data.get("sendPath"), "local_state")
        if not preview and command in (("draft", "create"), ("message", "follow-up")):
            check(data.get("createPath"), "local_state")
        if "source" in data:
            check(data["source"], "local")
        for record in [data, *data.get("results", [])]:
            for field in ("createPath", "sendPath"):
                if field in record:
                    check(record[field], "local_state")
        return data

    def setup(self, *, profile="default", dry=False):
        options = ["--dry-run"] if dry else []
        data = self.call(*options, "setup", "--non-interactive", "--credential-store", "file",
                         "--username", OWNER, "--profile", profile,
                         "--bridge-host", "127.0.0.1", "--bridge-imap-port", "1",
                         "--bridge-smtp-port", "1")
        check(data["configured"], not dry)
        check(data["configPath"], self.config.name)
        check(self.config.is_file(), not dry)
        return data
