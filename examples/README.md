# Practice with local mail

Run the examples from the root of a source checkout with the
[project Go toolchain](../RELEASING.md#go-toolchain) and Python 3.9 or newer.
Start with a search. Listing examples needs only Python.

```sh
python3 examples/run.py --list
python3 examples/run.py --list replay
python3 examples/run.py 25
```

Example 25 creates a draft called Agenda and previews a new subject.
Look for `Proposal` in the update result and `Agenda` in the next read.
The runner checks that the saved subject stayed the same.

| Chapter | Numbers | Try |
| --- | --- | --- |
| [accounts](accounts.py) | 01–10 | Compare two independent state files in 10. |
| [compose](drafts.py) | 11–20 | Read a body from a file with spaces in 14. |
| [edit](drafts.py) | 21–30 | Verify a failed edit preserves the draft in 24. |
| [messages](messages.py) | 31–40 | Compare a sent copy with a later edit in 34. |
| [replies](messages.py) | 41–50 | Retry a follow-up without duplicating it in 49. |
| [rules](rules.py) | 51–60 | Compare matched and changed counts in 59. |
| [draft-batches](batches.py) | 61–70 | Repair a missing body file in 67. |
| [send-batches](batches.py) | 71–80 | Retry only a failed local row in 75. |

## Read the transcript

Each execution builds the checkout CLI once. Go may need to download the
toolchain or modules. The CLI runs with `PMAIL_USE_LOCAL_STATE=1`, no input
prompts, a fresh directory per exercise and synthetic addresses. Commands
use a file configuration. Local sends write simulated messages. Temporary
files disappear when each exercise finishes.

Argument arrays show exactly what the runner passes after the executable.
The transcript includes inputs, exit statuses, JSON output and stderr.
Synthetic credential contents are omitted. IDs, times and paths can differ
between runs. Read error hints as output from the CLI. Keep the simulation
inside the runner. Copying individual commands into your own terminal can
change real settings or access mail.

Some exercises deliberately fail an operation. For example, 67 expects
exit 10 for partial success, repairs the failed row and checks that the
successful draft keeps its ID. A successful exercise exits zero. These
examples teach [local behavior](../docs/local-command-behavior.md). For
actual Bridge recovery, use the [Bridge guide](../docs/imap-workflows.md).

## Run a chapter or export results

```sh
python3 examples/run.py --chapter rules
python3 examples/run.py 67 --format markdown
python3 examples/run.py --chapter compose --format json
make examples-check
```

JSON output is an array, even for one exercise. Each entry has an ID, a
chapter, a title, a description and ordered steps. A step records a sample
file or a CLI call. The default `--check` run prints a summary. Use
`--check --format json` for all transcripts. Exercise failures appear on stderr
by example number and prevent export of incomplete results.
