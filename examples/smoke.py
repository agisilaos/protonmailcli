"""Check the freshly built CLI through public output in an empty workspace."""

from pathlib import Path
import sys
import tempfile

from sandbox import Sandbox, TO, check


def smoke(box):
    box.setup()
    body = "Hello from smoke test\nSecond line\twith a tab\n"
    created = box.call("draft", "create", "--to", TO, "--subject", "smoke", "--stdin", stdin=body)
    check(created["source"], "local")
    check(created["createPath"], "local_state")
    draft = created["draft"]
    draft_id = draft["id"]
    check(isinstance(draft_id, str) and bool(draft_id.strip()), True)
    check("sentAt" in draft, False)
    check(draft["body"], body)
    check(draft["subject"], "smoke")
    check(draft["to"], [TO])

    get = ("draft", "get", "--draft-id", draft_id)
    check(box.call(*get)["draft"], draft)
    check(box.call(*get, plain=True)["draft"], draft)

    before = box.state.read_bytes()
    plan = box.call("--dry-run", "message", "send", "--draft-id", draft_id, "--confirm-send", draft_id)
    check(plan["action"], "send")
    check(plan["source"], "local")
    check(plan["sendPath"], "local_state")
    check(plan["draftId"], draft_id)
    check(plan["dryRun"], True)
    check(plan["wouldSend"], True)
    check(box.state.read_bytes() == before, True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as work:
        smoke(Sandbox(Path(sys.argv[1]), Path(work)))
