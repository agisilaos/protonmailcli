#!/usr/bin/env python3
"""Explore checked-in examples with the checkout CLI and disposable local state."""

from __future__ import annotations

import argparse
import json
from pathlib import Path
import subprocess
import sys
import tempfile

# Running the workbook must leave the checkout clean.
sys.dont_write_bytecode = True

import accounts
import batches
import drafts
import messages
import rules
from sandbox import Sandbox


ROOT = Path(__file__).resolve().parents[1]
CHAPTERS = {
    "accounts": accounts, "compose": drafts, "edit": drafts, "messages": messages,
    "replies": messages, "rules": rules, "draft-batches": batches, "send-batches": batches,
}


def catalog():
    lessons = {}
    for index, (chapter, module) in enumerate(CHAPTERS.items()):
        for offset in range(1, 11):
            number = f"{index * 10 + offset:02}"
            example = getattr(module, "ex" + number)
            lessons[number] = (chapter, example.title, example.explanation, example)
    return lessons


def run(binary, number, lesson):
    chapter, title, explanation, example = lesson
    with tempfile.TemporaryDirectory(prefix="proton-example-") as work:
        box = Sandbox(binary, Path(work))
        if chapter != "accounts":
            box.setup()
        example(box)
        return {"id": number, "chapter": chapter, "title": title,
                "description": explanation, "steps": box.steps}


def display(report, markdown):
    print(("\n## " if markdown else "\n") + report["id"] + " · " + report["title"])
    print(report["description"])
    for step in report["steps"]:
        print()
        if markdown:
            print("```text")
        if "file" in step:
            print("File", step["file"])
            print(step["content"])
        else:
            print("Arguments", json.dumps(step["argv"], ensure_ascii=False))
            if step["stdin"]:
                print("Stdin", json.dumps(step["stdin"], ensure_ascii=False))
            print("Exit", step["status"])
            print(json.dumps(step["stdout"], ensure_ascii=False, indent=2))
            if step["stderr"]:
                print("Stderr", step["stderr"].rstrip())
        if markdown:
            print("```")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    choose = parser.add_mutually_exclusive_group(required=True)
    choose.add_argument("--list", metavar="TEXT", nargs="?", const="", help="browse or search without building")
    choose.add_argument("--chapter", choices=CHAPTERS)
    choose.add_argument("--check", action="store_true", help="run every exercise")
    choose.add_argument("number", nargs="?", help="example number, e.g. 04")
    parser.add_argument("--format", choices=("text", "json", "markdown"), default="text")
    args = parser.parse_args()
    lessons = catalog()
    if args.list is not None:
        if args.format != "text":
            parser.error("--format applies to executed examples only")
        matches = 0
        for number, (chapter, title, description, _) in lessons.items():
            label = f"{number}  {chapter:14}  {title} · {description}"
            if args.list.casefold() in label.casefold():
                print(label)
                matches += 1
        if not matches:
            parser.error("no matching examples")
        return 0
    if args.number is not None:
        if args.number not in lessons:
            parser.error("unknown example number, use --list")
        lessons = {args.number: lessons[args.number]}
    elif args.chapter:
        lessons = {n: item for n, item in lessons.items() if item[0] == args.chapter}

    reports = []
    failed = []
    with tempfile.TemporaryDirectory(prefix="proton-workbook-") as work:
        binary = Path(work).resolve() / "protonmailcli"
        try:
            build = subprocess.run(["go", "build", "-o", binary, "./cmd/protonmailcli"],
                                   cwd=ROOT, stdout=sys.stderr)
        except OSError as exc:
            print(f"Cannot build the checkout CLI: {exc}", file=sys.stderr)
            return 1
        if build.returncode:
            return 1
        for number, lesson in lessons.items():
            try:
                reports.append(run(binary, number, lesson))
            except Exception as exc:
                # A failed exercise must not hide independent failures later in the run.
                print(f"Example {number} ({lesson[1]}) failed: {exc}", file=sys.stderr)
                failed.append(number)
    if failed:
        print("Failed examples: " + ", ".join(failed), file=sys.stderr)
        return 1
    if args.format == "json":
        print(json.dumps(reports, ensure_ascii=False))
    elif args.check and args.format == "text":
        print(f"Passed {len(reports)} local examples")
    else:
        print("Local simulation only (PMAIL_USE_LOCAL_STATE=1). Temporary files. Treat output hints as part of the transcript.")
        for report in reports:
            display(report, args.format == "markdown")
    return 0


if __name__ == "__main__":
    sys.exit(main())
