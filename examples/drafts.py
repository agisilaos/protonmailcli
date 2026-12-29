"""Compose, edit and find synthetic drafts."""

from sandbox import OTHER, TO, check, lesson


def create(s, subject="Agenda", body="Morning", *extra):
    result = s.call("draft", "create", "--to", TO, "--subject", subject, "--body", body, *extra)
    check(result["createPath"], "local_state")
    return result["draft"]["id"]


def get(s, draft_id):
    return s.call("draft", "get", "--draft-id", draft_id)["draft"]


@lesson("Recipient ordering", "Save a draft addressed to two recipients and verify their order.")
def ex11(s):
    key = create(s, "Review", "Ready", "--to", OTHER)
    check(get(s, key)["to"], [TO, OTHER])


@lesson("Tagged draft", "Create a draft with multiple local tags and retrieve them.")
def ex12(s):
    key = create(s, "Review", "Ready", "--tag", "team", "--tag", "urgent")
    check(get(s, key)["tags"], ["team", "urgent"])


@lesson("Unicode subject", "Round-trip an international subject and emoji through JSON.")
def ex13(s):
    subject = "Καλημέρα ☀️ — 東京"
    check(get(s, create(s, subject))["subject"], subject)


@lesson("Body file", "Load UTF-8 content from a filename containing spaces.")
def ex14(s):
    s.write("meeting notes.txt", "Résumé\nΔευτέρα\n")
    item = s.call("draft", "create", "--to", TO, "--body-file", "meeting notes.txt")
    check(get(s, item["draft"]["id"])["body"], "Résumé\nΔευτέρα\n")


@lesson("Piped body", "Preserve whitespace and final newlines through --body-file -.")
def ex15(s):
    body = "  heading\n\tindented\n\n"
    item = s.call("draft", "create", "--to", TO, "--body-file", "-", stdin=body)
    check(get(s, item["draft"]["id"])["body"], body)


@lesson("Literal help", "Save --help as a subject value without triggering command help.")
def ex16(s):
    check(get(s, create(s, "--help"))["subject"], "--help")


@lesson("Missing body", "Recover from a missing body source without leaving a stray draft.")
def ex17(s):
    s.call("draft", "create", "--to", TO, status=2, error="validation_error")
    check(s.call("draft", "list")["count"], 0)
    create(s, body="A real body")
    check(s.call("draft", "list")["count"], 1)


@lesson("Positional arguments", "Diagnose a stray argument after the flag terminator without creating a draft.")
def ex18(s):
    s.call("draft", "create", "--to", TO, "--body", "Hello", "--", "extra",
           status=2, error="usage_error")
    check(s.call("draft", "list")["count"], 0)


@lesson("Recipient requirement", "Prevent saving a draft when the recipient list is empty.")
def ex19(s):
    error = s.call("draft", "create", "--body", "Missing address", status=2, error="validation_error")
    check("--to" in error["message"], True)
    check(s.call("draft", "list")["count"], 0)


@lesson("Draft index", "Relate two returned IDs to the entries in draft list.")
def ex20(s):
    first = create(s, "Review")
    second = create(s, "Invite")
    items = s.call("draft", "list")
    check(items["count"], 2)
    check({d["id"]: d["subject"] for d in items["drafts"]}, {first: "Review", second: "Invite"})


@lesson("Subject revision", "Change the subject while preserving body and tags.")
def ex21(s):
    key = create(s, "Before", "Keep this", "--tag", "important")
    s.call("draft", "update", "--draft-id", key, "--subject", "After")
    draft = get(s, key)
    check([draft["subject"], draft["body"], draft["tags"]], ["After", "Keep this", ["important"]])


@lesson("Body revision", "Replace the body from stdin while retaining the other fields.")
def ex22(s):
    key = create(s)
    s.call("draft", "update", "--draft-id", key, "--stdin", stdin="Afternoon\n")
    draft = get(s, key)
    check([draft["subject"], draft["body"], draft["to"]], ["Agenda", "Afternoon\n", [TO]])


@lesson("File revision", "Persist a file-backed edit and reopen the saved data.")
def ex23(s):
    key = create(s)
    s.write("revision.txt", "Revised agenda")
    s.call("draft", "update", "--draft-id", key, "--body-file", "revision.txt")
    s.write("revision.txt", "A later change on disk")
    check(get(s, key)["body"], "Revised agenda")


@lesson("Aborted edit", "Verify a failed input read preserves an existing draft.")
def ex24(s):
    key = create(s)
    before = get(s, key)
    s.call("draft", "update", "--draft-id", key, "--subject", "Changed", "--body-file",
           "missing.txt", status=2, error="validation_error")
    check(get(s, key), before)


@lesson("Edit preview", "Compare proposed and stored subjects across an unsaved update.")
def ex25(s):
    key = create(s)
    proposed = s.call("--dry-run", "draft", "update", "--draft-id", key, "--subject", "Proposal")
    check(proposed["draft"]["subject"], "Proposal")
    check(get(s, key)["subject"], "Agenda")


@lesson("Deletion preview", "Check the draft remains retrievable after a planned deletion.")
def ex26(s):
    key = create(s)
    plan = s.call("--dry-run", "draft", "delete", "--draft-id", key)
    check(plan["deleted"], True)
    check(get(s, key)["id"], key)


@lesson("Selective deletion", "Remove one draft and preserve another.")
def ex27(s):
    keep = create(s, "Keep")
    remove = create(s, "Remove")
    s.call("draft", "delete", "--draft-id", remove)
    check([d["id"] for d in s.call("draft", "list")["drafts"]], [keep])


@lesson("Find by body", "Select a single draft by content in a collection.")
def ex28(s):
    create(s, body="Lunch")
    key = create(s, body="Check the venue")
    results = s.call("search", "drafts", "--query", "VENUE")
    check([d["id"] for d in results["drafts"]], [key])


@lesson("Refresh a search", "Verify a saved edit removes a previous search match.")
def ex29(s):
    key = create(s)
    query = ("search", "drafts", "--query", "Morning")
    check(s.call(*query)["count"], 1)
    s.call("draft", "update", "--draft-id", key, "--body", "Evening")
    check(s.call(*query)["count"], 0)


@lesson("Decoding JSON", "Read literal quotes, ampersands and backslashes from a decoded response.")
def ex30(s):
    body = 'R&D: "A" or "B" in folder\\notes'
    key = create(s, body=body)
    check(get(s, key)["body"], body)
