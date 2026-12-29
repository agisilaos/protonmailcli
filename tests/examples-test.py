"""Regression checks for the executable workbook and the smoke harness."""

import contextlib
import io
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "examples"))
from sandbox import Sandbox, check
import run
import accounts
import batches
import messages
import smoke


def result(data, *, ok=True):
    return subprocess.CompletedProcess([], 0, json.dumps({"ok": ok, "data": data, "meta": {}}).encode(), b"")


class SandboxTests(unittest.TestCase):
    def setUp(self):
        work = tempfile.TemporaryDirectory()
        self.addCleanup(work.cleanup)
        self.box = Sandbox(Path("unused"), Path(work.name))

    def test_reject_incorrect_setup_target_or_status(self):
        self.box.config.touch()
        for data in ({"configured": False, "configPath": "config.toml"},
                     {"configured": True, "configPath": "different.toml"}):
            with patch("subprocess.run", return_value=result(data)), self.assertRaises(AssertionError):
                self.box.setup()

    def test_port_example_checks_the_cause(self):
        self.box.config.touch()
        with patch.object(self.box, "setup"), patch.object(self.box, "call",
                side_effect=[{"message": "unrelated validation failure"}, {"username": "demo@example.invalid"}]):
            with self.assertRaises(AssertionError):
                accounts.ex06(self.box)

    def test_smoke_detects_wrong_preview_id_and_state_changes(self):
        draft = {"id": "d_1", "body": "Hello from smoke test\nSecond line\twith a tab\n",
                 "subject": "smoke", "to": ["reader@example.invalid"]}
        created = {"source": "local", "createPath": "local_state", "draft": draft}
        for issue in ("id", "state"):
            self.box.state.write_bytes(b"before")

            def respond(*args, **kwargs):
                if "--dry-run" not in args:
                    return created
                if issue == "state":
                    self.box.state.write_bytes(b"after")
                return {"action": "send", "source": "local", "sendPath": "local_state",
                        "draftId": "wrong" if issue == "id" else draft["id"],
                        "dryRun": True, "wouldSend": True}

            with self.subTest(issue=issue), patch.object(self.box, "setup"), \
                    patch.object(self.box, "call", side_effect=respond), self.assertRaises(AssertionError):
                smoke.smoke(self.box)

    def test_file_batch_requires_both_drafts(self):
        row = {"index": 0, "ok": True, "draftId": "d_1", "createPath": "local_state"}
        for rows in ([], [row, row], [row, dict(row, index=1)]):
            data = {"source": "local", "count": 2, "success": 2, "failed": 0, "results": rows}
            with self.subTest(rows=rows), patch.object(self.box, "call", return_value=data), \
                    patch("batches.get", side_effect=[{"subject": "Agenda"}, {"subject": "Notes"}]), \
                    self.assertRaises(AssertionError):
                batches.ex61(self.box)

    def test_batch_requires_boolean_row_status_and_integer_index(self):
        for index, value in ((0, None), (0, 0), (0, "false"), (False, True)):
            data = {"source": "local", "count": 1, "success": 1, "failed": 0,
                    "results": [{"index": index, "ok": value, "draftId": "a", "createPath": "local_state"}]}
            with self.subTest(index=index, value=value), patch.object(self.box, "call", return_value=data), \
                    self.assertRaises(AssertionError):
                batches.batch(self.box, [batches.proposals()[0]])

    def test_successful_batch_rows_require_local_paths(self):
        for send, dry in ((False, False), (True, True), (True, False)):
            row = {"index": 0, "ok": True, "dryRun": dry, "draftId": "a"}
            if send and not dry:
                row["sentAt"] = "now"
            data = {"source": "local", "count": 1, "success": 1, "failed": 0, "results": [row]}
            with self.subTest(send=send, dry=dry), patch.object(self.box, "call", return_value=data), \
                    self.assertRaises(AssertionError):
                batches.batch(self.box, [batches.send_row("a", "key") if send else batches.proposals()[0]],
                              send=send, dry=dry)

    def test_retry_stops_before_resending_the_wrong_row(self):
        for flags, saved in (([False, True], "a"), ([True, False], "b")):
            items = [batches.send_row(key, key) for key in ("a", "b")]
            rows = [{"ok": flags[0]}, {"ok": flags[1], "errorCode": "confirmation_required"}]
            search = {"count": 1, "messages": [{"draftId": saved}]}
            with self.subTest(flags=flags), patch("batches.prepare", return_value=items), \
                    patch("batches.batch", return_value=rows) as dispatch, \
                    patch.object(self.box, "call", return_value=search):
                with self.assertRaises(AssertionError):
                    batches.ex75(self.box)
                dispatch.assert_called_once()

    def test_local_writes_require_explicit_paths(self):
        for command in (("draft", "create"), ("message", "send"), ("message", "follow-up"),
                        ("--dry-run", "message", "send")):
            with self.subTest(command=command), patch("subprocess.run", return_value=result({"source": "local"})):
                with self.assertRaises(AssertionError):
                    self.box.call(*command)

    def test_send_manifest_validates_returned_draft_id(self):
        data = {"source": "local", "count": 1, "success": 1, "failed": 0,
                "results": [{"index": 0, "ok": True, "sendPath": "local_state", "draftId": "b", "sentAt": "now"}]}
        with patch.object(self.box, "call", return_value=data), self.assertRaises(AssertionError):
            batches.batch(self.box, [batches.send_row("a", "key")], send=True)

    def test_prepare_requires_two_distinct_real_ids(self):
        first = {"index": 0, "ok": True, "draftId": "a", "createPath": "local_state"}
        for key in ("a", None, "", "  ", 1):
            data = {"source": "local", "count": 2, "success": 2, "failed": 0,
                    "results": [first, dict(first, index=1, draftId=key)]}
            with self.subTest(key=key), patch.object(self.box, "call", return_value=data), \
                    self.assertRaises(AssertionError):
                batches.prepare(self.box)

    def test_repair_rejects_stale_or_changed_draft(self):
        first = {"ok": True, "draftId": "a"}
        partial = [first, {"ok": False, "errorCode": "validation_error"}]
        repaired = [first, {"ok": True, "draftId": "b"}]
        original = {"id": "a", "subject": "Agenda", "body": "Morning", "to": ["reader@example.invalid"]}
        for bad in (dict(original, id="wrong"), dict(original, body="Changed")):
            reads = iter([original, bad])

            def get(box, key):
                return next(reads) if key == "a" else {"id": "b", "body": "Recovered body"}

            with self.subTest(bad=bad), patch.object(self.box, "call", return_value={"count": 2}), \
                    patch("batches.batch", side_effect=[partial, repaired]), patch("batches.get", side_effect=get), \
                    self.assertRaises(AssertionError):
                batches.ex67(self.box)

    def test_replay_rejects_replaced_messages(self):
        items = [batches.send_row(key, key) for key in ("a", "b")]
        rows = [{"draftId": item["draft_id"], "index": i, "sentAt": "now"} for i, item in enumerate(items)]
        saved = [dict(row, id="m_" + row["draftId"], body="original") for row in rows]
        for example in (batches.ex76, batches.ex80):
            for change in ({"id": "different"}, {"body": "different"}):
                after = [dict(saved[0], **change), saved[1]]
                reads = [{"count": 2, "messages": messages} for messages in (saved, after)]
                replay = rows if example is batches.ex76 else [dict(rows[1], index=0), dict(rows[0], index=1)]
                with self.subTest(example=example, change=change), patch.object(self.box, "call", side_effect=reads), \
                        patch("batches.prepare", return_value=items), patch("batches.batch", side_effect=[rows, replay]), \
                        self.assertRaises(AssertionError):
                    example(self.box)

    def test_reordered_send_rejects_changed_receipt(self):
        items = [batches.send_row(key, key) for key in ("a", "b")]
        rows = [{"draftId": "a", "index": 0, "sentAt": "first"}, {"draftId": "b", "index": 1, "sentAt": "second"}]
        replay = [dict(rows[1], index=0, sentAt="different"), dict(rows[0], index=1)]
        saved = {"count": 2, "messages": [dict(row, id="m_" + row["draftId"]) for row in rows]}
        with patch.object(self.box, "call", return_value=saved), patch("batches.prepare", return_value=items), \
                patch("batches.batch", side_effect=[rows, replay]), self.assertRaises(AssertionError):
            batches.ex80(self.box)

    def test_reply_replay_preserves_returned_and_stored_draft(self):
        first = {"id": "reply", "to": ["reader@example.invalid"], "body": "Following up", "subject": "Re: Agenda"}
        for replay, stored in ((dict(first, to=[]), first), (first, dict(first, body="changed"))):
            with patch.object(self.box, "call", return_value={"count": 2}), patch("messages.create"), \
                    patch("messages.send", return_value={"to": first["to"]}), \
                    patch("messages.reply", side_effect=[first, replay]), patch("messages.get", return_value=stored), \
                    self.assertRaises(AssertionError):
                messages.ex49(self.box)

    def test_isolation(self):
        with patch.dict("os.environ", {"PMAIL_USE_LOCAL_STATE": "0", "PMAIL_OUTPUT": "invalid",
                                       "PMAIL_TIMEOUT": "invalid", "PMAIL_SMTP_PASSWORD": "fake"}):
            with patch("subprocess.run", return_value=result({})) as invoke:
                self.box.call("draft", "list")
        args, kwargs = invoke.call_args
        self.assertIn("--no-input", args[0])
        self.assertEqual(kwargs["cwd"], self.box.folder)
        self.assertEqual(kwargs["input"], b"")
        self.assertGreater(kwargs["timeout"], 0)
        env = kwargs["env"]
        self.assertEqual({k: v for k, v in env.items() if k.startswith("PMAIL_")},
                         {"PMAIL_USE_LOCAL_STATE": "1"})
        for key in ("HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME"):
            self.assertTrue(Path(env[key]).is_relative_to(self.box.folder))

    def test_false_success_and_wrong_backend(self):
        for response in (result({"nested": {"ok": True}}, ok=False),
                         result({"source": "imap"}), result({"sendPath": "smtp"}),
                         result({"results": [{"createPath": "imap"}]})):
            with self.subTest(response=response), patch("subprocess.run", return_value=response):
                with self.assertRaises(AssertionError):
                    self.box.call("draft", "list")

    def test_plain_is_one_record(self):
        bad = subprocess.CompletedProcess([], 0, b'ok\ttrue\tdata\t{}\nextra\n', b"")
        with patch("subprocess.run", return_value=bad), self.assertRaises(AssertionError):
            self.box.call("draft", "list", plain=True)

    def test_wrong_exit_and_wrong_code(self):
        result = subprocess.CompletedProcess([], 2, b'{"ok":false,"error":{"code":"usage_error"},"meta":{}}', b"")
        with patch("subprocess.run", return_value=result):
            with self.assertRaises(AssertionError):
                self.box.call("draft", "list")
            with self.assertRaises(AssertionError):
                self.box.call("draft", "list", status=2, error="validation_error")

    def test_private_input_is_redacted(self):
        self.box.write("synthetic.txt", "fake-only", private=True)
        self.assertNotIn("fake-only", json.dumps(self.box.steps))
        self.assertEqual((self.box.folder / "synthetic.txt").stat().st_mode & 0o777, 0o600)

    def test_boolean_is_not_a_number(self):
        for value, expected in ((1, True), ({"active": 0}, {"active": False}),
                                ({"inbox": True}, {"inbox": 1}),
                                ([{"flags": (True,)}], [{"flags": (1,)}])):
            with self.subTest(value=value), self.assertRaises(AssertionError):
                check(value, expected)
        check({"a": [1], "b": False}, {"b": False, "a": [1]})


class WorkbookTests(unittest.TestCase):
    def invoke(self, *args):
        with patch.object(sys, "argv", ["run.py", *args]), contextlib.redirect_stdout(io.StringIO()) as out:
            code = run.main()
        return code, out.getvalue()

    def test_missing_go_has_a_short_error(self):
        with patch("subprocess.run", side_effect=FileNotFoundError("missing go")), \
                contextlib.redirect_stderr(io.StringIO()) as err:
            self.assertEqual(self.invoke("01"), (1, ""))
        self.assertIn("missing go", err.getvalue())

    def test_selection_before_build(self):
        with patch("subprocess.run") as build:
            code, out = self.invoke("--list", "RePlAy")
            self.assertEqual(code, 0)
            self.assertIn("76 ", out)
            self.assertNotIn("01  accounts", out)
            for args in (("99",), ("--list", "absent-token"), ("01", "--check")):
                with self.assertRaises(SystemExit), contextlib.redirect_stderr(io.StringIO()):
                    self.invoke(*args)
            build.assert_not_called()

    def test_chapter_builds_once_and_preserves_numbers(self):
        with patch("subprocess.run", return_value=result({})) as build, \
                patch("run.run", side_effect=lambda binary, number, item: number):
            code, out = self.invoke("--chapter", "compose", "--format", "json")
        self.assertEqual(code, 0)
        self.assertEqual(json.loads(out), [str(i) for i in range(11, 21)])
        build.assert_called_once()
        self.assertIs(build.call_args.kwargs.get("stdout"), sys.stderr)

    def test_bulk_reports_multiple_failures(self):
        def execute(binary, number, item):
            if number == "01":
                raise subprocess.TimeoutExpired("synthetic command", 30)
            if number == "80":
                raise AttributeError("unexpected data shape")
        with patch("subprocess.run", return_value=result({})), patch("run.run", side_effect=execute), \
                contextlib.redirect_stderr(io.StringIO()) as err:
            code, out = self.invoke("--check", "--format", "json")
        self.assertEqual((code, out), (1, ""))
        self.assertIn("timed out", err.getvalue())
        self.assertIn("unexpected data shape", err.getvalue())
        self.assertIn("Failed examples: 01, 80", err.getvalue())

    def test_markdown_explains_inputs_and_status(self):
        box = Sandbox(Path("unused"), Path("."))
        with patch("subprocess.run", return_value=result({"count": 0})):
            box.call("draft", "list", stdin="demo")
        report = {"id": "01", "title": "List", "description": "Count", "steps": box.steps}
        with patch("subprocess.run", return_value=result({})), patch("run.run", return_value=report):
            code, out = self.invoke("01", "--format", "markdown")
        self.assertEqual(code, 0)
        for text in ("## 01", "PMAIL_USE_LOCAL_STATE=1", 'Stdin "demo"', "Exit 0", '"count": 0'):
            self.assertIn(text, out)


if __name__ == "__main__":
    unittest.main()
