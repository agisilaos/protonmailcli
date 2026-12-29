"""Item keys, partial results and replay in local state only."""

import json

from drafts import create, get
from sandbox import OTHER, TO, check, lesson


def proposals():
    return [
        {"to": [TO], "subject": "Agenda", "body": "Morning", "idempotency_key": "draft-a"},
        {"to": [OTHER], "subject": "Notes", "body": "Afternoon", "idempotency_key": "draft-b"},
    ]


def batch(s, items, *, send=False, dry=False, status=0):
    action = ("message", "send-many") if send else ("draft", "create-many")
    options = ["--dry-run"] if dry else []
    result = s.call(*options, *action, "--stdin", stdin=json.dumps(items), status=status)
    rows = checked_rows(result, len(items), status, send=send, dry=dry)
    if send:
        check([row["draftId"] for row in rows], [item["draft_id"] for item in items])
    return rows


def checked_rows(result, count, status=0, *, send=False, dry=False):
    rows = result["results"]
    check(result["count"], count)
    check(len(rows), count)
    # All draft creation exercises use distinct items. Send exercises may replay one.
    created = set()
    for index, row in enumerate(rows):
        check(row["index"], index)
        check(isinstance(row["ok"], bool), True)
        if row["ok"]:
            check(row.get("dryRun", False), dry)
            if send:
                check(row.get("sendPath"), "local_state")
                if not dry:
                    sent = row.get("sentAt")
                    check(isinstance(sent, str) and bool(sent.strip()), True)
            elif not dry:
                check(row.get("createPath"), "local_state")
                key = row.get("draftId")
                check(isinstance(key, str) and bool(key.strip()), True)
                check(key in created, False)
                created.add(key)
    check(result["source"], "local")
    failures = sum(row["ok"] is False for row in rows)
    check(result["failed"], failures)
    check(result["success"], count - failures)
    check(0 if not failures else 1 if failures == count else 10, status)
    return rows


def send_row(key, receipt):
    return {"draft_id": key, "confirm_send": key, "idempotency_key": receipt}


def prepare(s):
    rows = batch(s, proposals())
    return [send_row(row["draftId"], f"send-{row['index']}") for row in rows]


def saved_messages(s, items):
    saved = s.call("search", "messages")
    messages = saved["messages"]
    expected = sorted(item["draft_id"] for item in items)
    check(saved["count"], len(expected))
    check(sorted(m["draftId"] for m in messages), expected)
    for message in messages:
        check(isinstance(message["id"], str) and bool(message["id"].strip()), True)
    check(len({m["id"] for m in messages}), len(expected))
    return {m["draftId"]: m for m in messages}


@lesson("Draft batch file", "Create two drafts from a file and map returned row IDs to subjects.")
def ex61(s):
    items = proposals()
    s.write("drafts.json", json.dumps(items))
    result = s.call("draft", "create-many", "--file", "drafts.json")
    rows = checked_rows(result, len(items))
    for row in rows:
        check(get(s, row["draftId"])["subject"], items[row["index"]]["subject"])


@lesson("Mixed body inputs", "Combine inline and file-backed bodies in one manifest.")
def ex62(s):
    s.write("notes.txt", "File notes")
    items = [proposals()[0], {"to": [OTHER], "subject": "Notes", "body_file": "notes.txt"}]
    rows = batch(s, items)
    check([get(s, row["draftId"])["body"] for row in rows], ["Morning", "File notes"])


@lesson("Body via pipe", "Read a single body from stdin with the manifest in a file.")
def ex63(s):
    s.write("drafts.json", json.dumps([{"to": [TO], "subject": "Meeting", "body_file": "-"}]))
    result = s.call("draft", "create-many", "--file", "drafts.json", stdin="From the pipe\n")
    rows = checked_rows(result, 1)
    check(get(s, rows[0]["draftId"])["body"], "From the pipe\n")


@lesson("Manifest via pipe", "Read the manifest from --file - and check recipient lists.")
def ex64(s):
    result = s.call("draft", "create-many", "--file", "-", stdin=json.dumps(proposals()))
    rows = checked_rows(result, 2)
    check([get(s, row["draftId"])["to"] for row in rows], [[TO], [OTHER]])


@lesson("Batch preview", "Inspect per-row preview results without creating drafts.")
def ex65(s):
    rows = batch(s, proposals(), dry=True)
    for row in rows:
        check(row["dryRun"], True)
        check("draftId" in row, False)
    check(s.call("draft", "list")["count"], 0)


@lesson("Reject an invalid row", "Inspect an all-invalid draft batch and recover the row error.")
def ex66(s):
    rows = batch(s, [{"to": [], "subject": "Meeting", "body": "Details"}], status=1)
    check(rows[0]["errorCode"], "validation_error")
    check(rows[0]["error"], "missing to")
    check(s.call("draft", "list")["count"], 0)


@lesson("Repair a partial batch", "Fix a missing file and retry with keyed successful rows preserved.")
def ex67(s):
    items = [proposals()[0], {"to": [OTHER], "subject": "Notes", "body_file": "later.txt",
                              "idempotency_key": "draft-later"}]
    partial = batch(s, items, status=10)
    check([row["ok"] for row in partial], [True, False])
    check(partial[1]["errorCode"], "validation_error")
    key = partial[0]["draftId"]
    original = get(s, key)
    check(original["id"], key)
    for field in ("to", "subject", "body"):
        check(original[field], items[0][field])
    s.write("later.txt", "Recovered body")
    repaired = batch(s, items)
    check(repaired[0], partial[0])
    check(get(s, key), original)
    check(get(s, repaired[1]["draftId"])["body"], "Recovered body")
    check(s.call("draft", "list")["count"], 2)


@lesson("Reorder keyed drafts", "Confirm replay returns the original IDs at the new indices.")
def ex68(s):
    first = batch(s, proposals())
    second = batch(s, proposals()[::-1])
    check(second, [dict(row, index=i) for i, row in enumerate(reversed(first))])
    check(s.call("draft", "list")["count"], 2)


@lesson("Changed file conflict", "Detect different body content under a saved draft item key.")
def ex69(s):
    items = [{"to": [TO], "subject": "Notes", "body_file": "notes.txt", "idempotency_key": "notes"}]
    s.write("notes.txt", "Original")
    saved = batch(s, items)
    s.write("notes.txt", "Changed")
    check(batch(s, items, status=1)[0]["errorCode"], "idempotency_conflict")
    check(get(s, saved[0]["draftId"])["body"], "Original")


@lesson("Preview then create", "Confirm a batch preview does not reserve item keys.")
def ex70(s):
    items = proposals()
    batch(s, items, dry=True)
    items[0]["body"] = "Updated after preview"
    rows = batch(s, items)
    check(get(s, rows[0]["draftId"])["body"], items[0]["body"])


@lesson("Prepare a send manifest", "Build confirmation pairs from draft creation results.")
def ex71(s):
    items = prepare(s)
    rows = batch(s, items, send=True, dry=True)
    for row in rows:
        check(row["draftId"], items[row["index"]]["confirm_send"])
        check(row["dryRun"], True)
    check(s.call("search", "messages")["count"], 0)


@lesson("Inspect a local send batch", "Verify two simulated deliveries through message search.")
def ex72(s):
    items = prepare(s)
    batch(s, items, send=True)
    saved_messages(s, items)


@lesson("Omitted confirmation", "Inspect a row-level error before correcting a missing token.")
def ex73(s):
    item = send_row(create(s), "send")
    missing = {"draft_id": item["draft_id"], "idempotency_key": "send"}
    failed = batch(s, [missing], send=True, status=1)
    check(failed[0]["errorCode"], "validation_error")
    check(s.call("search", "messages")["count"], 0)
    batch(s, [item], send=True)
    saved_messages(s, [item])


@lesson("Duplicate rows", "Reuse the same send item key twice within one local manifest and verify one saved message.")
def ex74(s):
    item = send_row(create(s), "one")
    rows = batch(s, [item, item], send=True)
    check(rows[1], dict(rows[0], index=1))
    saved_messages(s, [item])


@lesson("Retry failed sends", "Retry only an undispatched failed local row and verify final message count.")
def ex75(s):
    items = prepare(s)
    items[1]["confirm_send"] = "wrong"
    partial = batch(s, items, send=True, status=10)
    check([row["ok"] for row in partial], [True, False])
    check(partial[1]["errorCode"], "confirmation_required")
    saved = saved_messages(s, items[:1])
    items[1]["confirm_send"] = items[1]["draft_id"]
    batch(s, [items[1]], send=True)
    after = saved_messages(s, items)
    first = items[0]["draft_id"]
    check(after[first], saved[first])


@lesson("Replay a send batch", "Verify saved row receipts prevent repeated simulated delivery.")
def ex76(s):
    items = prepare(s)
    first = batch(s, items, send=True)
    saved = saved_messages(s, items)
    check(batch(s, items, send=True), first)
    check(saved_messages(s, items), saved)


@lesson("Changed draft conflict", "Reject a reused send key after a saved draft edit.")
def ex77(s):
    key = create(s)
    items = [send_row(key, "send")]
    batch(s, items, send=True)
    saved = saved_messages(s, items)
    s.call("draft", "update", "--draft-id", key, "--body", "Changed")
    retry = batch(s, items, send=True, status=1)
    check(retry[0]["errorCode"], "idempotency_conflict")
    check(saved_messages(s, items), saved)


@lesson("Validate before replay", "Show a saved send receipt cannot bypass row confirmation.")
def ex78(s):
    items = [send_row(create(s), "send")]
    batch(s, items, send=True)
    saved = saved_messages(s, items)
    items[0]["confirm_send"] = "mismatch"
    retry = batch(s, items, send=True, status=1)
    check(retry[0]["errorCode"], "confirmation_required")
    check(saved_messages(s, items), saved)


@lesson("Key scope collision", "Reject reuse of a draft item key for a send item.")
def ex79(s):
    draft = proposals()[0]
    saved = batch(s, [draft])[0]
    item = send_row(saved["draftId"], draft["idempotency_key"])
    check(batch(s, [item], send=True, status=1)[0]["errorCode"], "idempotency_conflict")
    check(s.call("search", "messages")["count"], 0)


@lesson("Reordered send replay", "Reconcile returned row positions with their original draft IDs after reordering.")
def ex80(s):
    items = prepare(s)
    first = batch(s, items, send=True)
    saved = saved_messages(s, items)
    reordered = batch(s, items[::-1], send=True)
    check(reordered, [dict(row, index=i) for i, row in enumerate(reversed(first))])
    check(saved_messages(s, items), saved)
