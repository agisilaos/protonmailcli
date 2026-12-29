"""Tagging and local filter rules."""

from drafts import create
from messages import read, send
from sandbox import check, lesson


@lesson("Tag inventory", "List registered tags in deterministic order.")
def ex51(s):
    for name in ("work", "archive", "finance"):
        s.call("tag", "create", "--name", name)
    check(s.call("tag", "list")["tags"], ["archive", "finance", "work"])


@lesson("Tag reuse", "Recreating a named tag returns its existing identity.")
def ex52(s):
    first = s.call("tag", "create", "--name", "work")
    again = s.call("tag", "create", "--name", "work")
    check(first["changed"], True)
    check(again["changed"], False)
    check(again["tag"]["id"], first["tag"]["id"])


@lesson("Tag persistence", "Apply two tags, remove one and verify the remaining tag.")
def ex53(s):
    msg = send(s, create(s))
    for name in ("agenda", "todo"):
        s.call("tag", "add", "--message-id", msg["id"], "--tag", name)
    removed = s.call("tag", "remove", "--message-id", msg["id"], "--tag", "todo")
    check(removed["changed"], True)
    check(read(s, msg)["tags"], ["agenda"])


@lesson("Repeated tagging", "Detect a no-op on a second addition.")
def ex54(s):
    msg = send(s, create(s))
    args = ("tag", "add", "--message-id", msg["id"], "--tag", "work")
    check(s.call(*args)["changed"], True)
    check(s.call(*args)["changed"], False)
    check(read(s, msg)["tags"], ["work"])


@lesson("Tag transfer", "Check which draft tags carry over to a simulated message.")
def ex55(s):
    msg = send(s, create(s, "Agenda", "Morning", "--tag", "todo", "--tag", "agenda"))
    check(read(s, msg)["tags"], ["todo", "agenda"])


def rule(s):
    result = s.call("filter", "create", "--name", "Billing", "--contains", "INVOICE",
                    "--add-tag", "finance")
    return result["filter"]["id"]


@lesson("Filter discovery", "Find a saved rule by name and retrieve its match criteria.")
def ex56(s):
    key = rule(s)
    items = s.call("filter", "list")["filters"]
    billing = [f for f in items if f["name"] == "Billing"]
    check([(f["id"], f["contains"], f["addTag"]) for f in billing], [(key, "INVOICE", "finance")])


@lesson("Filter test", "Count matching messages without tagging them.")
def ex57(s):
    msg = send(s, create(s, "Invoice"))
    outcome = s.call("filter", "test", "--filter-id", rule(s))
    check(outcome["matched"], 1)
    check(outcome["changed"], 0)
    check(read(s, msg).get("tags", []), [])


@lesson("Filter application", "Tag only matching messages and verify unchanged neighbors.")
def ex58(s):
    billing = send(s, create(s, body="Invoice attached"))
    agenda = send(s, create(s))
    outcome = s.call("filter", "apply", "--filter-id", rule(s))
    check(outcome["changed"], 1)
    check(read(s, billing)["tags"], ["finance"])
    check(read(s, agenda).get("tags", []), [])


@lesson("Rerun a rule", "Distinguish total matches from newly changed messages on a second pass.")
def ex59(s):
    send(s, create(s, "Invoice"))
    apply = ("filter", "apply", "--filter-id", rule(s))
    check(s.call(*apply)["changed"], 1)
    repeated = s.call(*apply)
    check(repeated["matched"], 1)
    check(repeated["changed"], 0)


@lesson("Retire a rule", "Delete a rule while keeping labels already applied.")
def ex60(s):
    msg = send(s, create(s, "Invoice"))
    key = rule(s)
    s.call("filter", "apply", "--filter-id", key)
    s.call("filter", "delete", "--filter-id", key)
    check(s.call("filter", "list")["count"], 0)
    check(read(s, msg)["tags"], ["finance"])
