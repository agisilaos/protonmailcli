"""Simulated delivery, search, mailbox lookup and replies."""

from accounts import login
from drafts import create, get
from sandbox import OTHER, OWNER, check, lesson


def send(s, key):
    result = s.call("message", "send", "--draft-id", key, "--confirm-send", key)
    check(result["sendPath"], "local_state")
    return result["message"]


def read(s, message):
    return s.call("message", "get", "--message-id", message["id"])["message"]


@lesson("Local confirmation", "Recover from a missing noninteractive send token with a confirmed preview.")
def ex31(s):
    key = create(s)
    args = ("--dry-run", "message", "send", "--draft-id", key)
    s.call(*args, status=7, error="confirmation_required")
    check(s.call(*args, "--confirm-send", key)["wouldSend"], True)
    check(s.call("search", "messages")["count"], 0)


@lesson("Simulated delivery", "Save one simulated message and fetch it by its returned ID.")
def ex32(s):
    key = create(s)
    message = send(s, key)
    check(message["draftId"], key)
    check(read(s, message), message)


@lesson("Delivery timestamp", "Link a simulated message time to the retained draft.")
def ex33(s):
    key = create(s)
    sent = send(s, key)
    check(get(s, key)["sentAt"], sent["sentAt"])


@lesson("Copy boundary", "Editing the draft later preserves the original message content.")
def ex34(s):
    key = create(s)
    sent = send(s, key)
    s.call("draft", "update", "--draft-id", key, "--body", "Later")
    check(get(s, key)["body"], "Later")
    check(read(s, sent)["body"], "Morning")


@lesson("Draft cleanup", "Deleting a sent draft leaves the simulated message readable.")
def ex35(s):
    key = create(s)
    sent = send(s, key)
    s.call("draft", "delete", "--draft-id", key)
    check(s.call("draft", "list")["count"], 0)
    check(read(s, sent), sent)


@lesson("Mailbox counts", "Compare local draft and message totals before and after simulated delivery.")
def ex36(s):
    def counts():
        boxes = s.call("mailbox", "list")["mailboxes"]
        return {b["id"]: b.get("count", 0) for b in boxes}

    key = create(s)
    check(counts(), {"drafts": 1, "sent": 0, "inbox": 0})
    send(s, key)
    check(counts(), {"drafts": 1, "sent": 1, "inbox": 1})


@lesson("Resolve by name", "Resolve the exact local INBOX spelling and inspect the match type.")
def ex37(s):
    box = s.call("mailbox", "resolve", "--name", "INBOX")
    check(box["matchedBy"], "name_exact")
    check(box["mailbox"]["id"], "inbox")


@lesson("Resolve by ID", "Resolve the lowercase mailbox ID and retrieve the display name.")
def ex38(s):
    box = s.call("mailbox", "resolve", "--name", "inbox")
    check(box["matchedBy"], "id_exact")
    check(box["mailbox"]["name"], "INBOX")


@lesson("Search by destination", "Find a sent message by its second recipient.")
def ex39(s):
    send(s, create(s))
    match = send(s, create(s, "Invite", "Lunch", "--to", OTHER))
    check(s.call("search", "messages", "--query", OTHER)["messages"], [match])


@lesson("Search scope", "Show why a message search does not return an unsent draft.")
def ex40(s):
    key = create(s, "Project Orion")
    check(s.call("search", "messages", "--query", "Orion")["count"], 0)
    check(s.call("search", "drafts", "--query", "Orion")["drafts"][0]["id"], key)


def reply(s, original, *options):
    return s.call("message", "follow-up", "--message-id", original["id"],
                  "--body", "Following up", *options)["draft"]


@lesson("Outgoing reply", "Reuse the original recipients of an outgoing message.")
def ex41(s):
    original = send(s, create(s, "Agenda", "Morning", "--to", OTHER))
    check(reply(s, original)["to"], original["to"])


@lesson("Incoming reply", "Change the synthetic local sender identity and reply to a prior sender.")
def ex42(s):
    original = send(s, create(s))
    login(s)
    check(s.call("auth", "status")["username"], OTHER)
    check(reply(s, original)["to"], [OWNER])


@lesson("Reply override", "Replace inferred recipients explicitly.")
def ex43(s):
    original = send(s, create(s))
    check(reply(s, original, "--to", OTHER)["to"], [OTHER])


@lesson("Reply subject", "Add a reply prefix to a nonempty subject.")
def ex44(s):
    original = send(s, create(s))
    check(reply(s, original)["subject"], "Re: Agenda")


@lesson("Existing reply", "Avoid doubling the case-insensitive reply prefix.")
def ex45(s):
    original = send(s, create(s, "RE: Agenda"))
    check(reply(s, original)["subject"], "RE: Agenda")


@lesson("Blank subject", "Inspect the subject of a reply to an untitled message.")
def ex46(s):
    original = send(s, create(s, ""))
    check(reply(s, original)["subject"], "Re:")


@lesson("Subject override", "Supply an explicit trimmed follow-up subject.")
def ex47(s):
    original = send(s, create(s))
    check(reply(s, original, "--subject", "  New topic  ")["subject"], "New topic")


@lesson("Follow-up preview", "Check proposed recipients and verify no new draft was saved.")
def ex48(s):
    original = send(s, create(s))
    before = s.state.read_bytes()
    proposed = s.call("--dry-run", "message", "follow-up", "--message-id", original["id"],
                      "--body", "Quick reminder")
    check(proposed["to"], original["to"])
    check(proposed["wouldCreateDraft"], True)
    check(s.state.read_bytes() == before, True)
    check(s.call("draft", "list")["count"], 1)


@lesson("Replay a reply", "Reopen the same follow-up with the original key without duplicating drafts.")
def ex49(s):
    original = send(s, create(s))
    first = reply(s, original, "--idempotency-key", "reminder")
    second = reply(s, original, "--idempotency-key", "reminder")
    check(first["to"], original["to"])
    check(first["body"], "Following up")
    check(first["subject"], "Re: Agenda")
    check(second, first)
    check(get(s, first["id"]), first)
    check(s.call("draft", "list")["count"], 2)


@lesson("Changed reply", "Show the conflict when a follow-up key is reused with changed content.")
def ex50(s):
    original = send(s, create(s))
    first = reply(s, original, "--idempotency-key", "reminder")
    s.call("message", "follow-up", "--message-id", original["id"], "--body", "Different",
           "--idempotency-key", "reminder", status=6, error="idempotency_conflict")
    check(first["body"], "Following up")
    check(get(s, first["id"]), first)
    check(s.call("draft", "list")["count"], 2)
