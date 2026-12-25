import subprocess


class SessionEndCases:
    def test_end_refuses_a_matching_worktree_created_manually(self):
        manual = self.root / "repo-manual"
        self.git(self.repo, "worktree", "add", "-b", "fix/manual", manual, self.base)
        self.assertIn("no session record", self.session(manual, "end", status=1))
        self.assertTrue(manual.is_dir())

    def test_end_preserves_ignored_files_added_during_fetch(self):
        env = self.git_wrapper("""
if sys.argv[1:2] == ["-C"] and "ls-remote" in sys.argv[3:]:
    Path(os.environ["SESSION_TEST_WORKTREE"], "fixture.pass").write_text("fixture")
""")
        self.assertIn("move ignored files", self.session(self.worktree, "end", status=1, **env))
        self.assertEqual((self.worktree / "fixture.pass").read_text(), "fixture")

    def test_end_restores_checkout_with_an_ignored_file_added_just_before_move(self):
        env = self.git_wrapper("""
worktree = Path(os.environ["SESSION_TEST_WORKTREE"])
if sys.argv[3:6] == ["worktree", "move", str(worktree)]:
    (worktree / "fixture.pass").write_text("fixture")
""")
        self.assertIn("move ignored files", self.session(self.worktree, "end", status=1, **env))
        self.assertEqual((self.worktree / "fixture.pass").read_text(), "fixture")
        self.assertIn(str(self.worktree), self.session(self.repo, "list"))

    def test_end_preserves_a_file_written_after_the_final_scan(self):
        env = self.git_wrapper("""
if sys.argv[3:5] == ["worktree", "remove"]:
    Path(sys.argv[5]).with_name("files").joinpath("late.pass").write_text("fixture")
""")
        self.session(self.worktree, "end", **env)
        files = list(self.root.glob(".repo-mailbox-preview-end-*/files/late.pass"))
        self.assertEqual(len(files), 1)
        self.assertEqual(files[0].read_text(), "fixture")
        self.assertFalse((files[0].parent / ".git").exists())
        self.assertFalse(self.worktree.exists())

    def test_end_holds_the_index_lock_until_unregistration(self):
        metadata = self.git(self.worktree, "rev-parse", "--absolute-git-dir")
        blob = self.git(self.worktree, "rev-parse", "HEAD:scripts/session")
        marker = self.root / "late-stage-blocked"
        env = self.git_wrapper("""
if sys.argv[3:5] == ["worktree", "remove"]:
    archive = Path(sys.argv[5]).with_name("files")
    metadata = os.environ["SESSION_TEST_METADATA"]
    blob = os.environ["SESSION_TEST_BLOB"]
    result = subprocess.run(
        [real_git, f"--git-dir={metadata}", f"--work-tree={archive}", "update-index",
         "--add", "--cacheinfo", f"100644,{blob},staged-only"],
        stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
    )
    assert result.returncode and "index.lock" in result.stderr
    Path(os.environ["SESSION_TEST_STAGE_MARKER"]).touch()
""")
        self.session(
            self.worktree, "end", SESSION_TEST_METADATA=metadata, SESSION_TEST_BLOB=blob,
            SESSION_TEST_STAGE_MARKER=str(marker), **env,
        )
        self.assertTrue(marker.is_file())
        self.assertFalse(self.worktree.exists())

    def test_end_restores_the_worktree_after_an_unregister_failure(self):
        env = self.git_wrapper("""
if sys.argv[3:5] == ["worktree", "remove"]:
    sys.exit(17)
""")
        self.assertIn("could not unregister the checkout; restored", self.session(
            self.worktree, "end", status=1, **env,
        ))
        self.assertTrue((self.worktree / "scripts/session").is_file())
        self.session(self.worktree, "end")
        self.assertFalse(self.worktree.exists())

    def test_end_restores_an_interrupted_move_before_git_updates_the_registration(self):
        env = self.git_wrapper("""
if sys.argv[3:5] == ["worktree", "move"] and sys.argv[5] == os.environ["SESSION_TEST_WORKTREE"]:
    Path(sys.argv[5]).rename(sys.argv[6])
    sys.exit(17)
""")
        self.session(self.worktree, "end", status=1, **env)
        self.assertTrue((self.worktree / "scripts/session").is_file())
        self.assertEqual(self.git(self.worktree, "status", "--porcelain"), "")
        self.session(self.worktree, "end")
        self.assertFalse(self.worktree.exists())

    def test_end_reports_files_already_returned_to_the_original_path(self):
        env = self.git_wrapper("""
if sys.argv[3:5] == ["worktree", "remove"]:
    sys.exit(17)
if sys.argv[3:5] == ["worktree", "move"] and sys.argv[6] == os.environ["SESSION_TEST_WORKTREE"]:
    Path(sys.argv[5]).rename(sys.argv[6])
    sys.exit(17)
""")
        self.assertIn(f"files at {self.worktree}, Git pointer at {self.worktree / '.git'}", self.session(
            self.worktree, "end", status=1, **env,
        ))
        self.assertTrue((self.worktree / "scripts/session").is_file())
        self.git(self.repo, "worktree", "repair", self.worktree)
        self.session(self.worktree, "end")
        self.assertFalse(self.worktree.exists())

    def test_end_does_not_nest_the_worktree_under_a_recreated_original_path(self):
        env = self.git_wrapper("""
if sys.argv[3:5] == ["worktree", "remove"]:
    sys.exit(17)
if sys.argv[3:5] == ["worktree", "move"] and sys.argv[6] == os.environ["SESSION_TEST_WORKTREE"]:
    original = Path(sys.argv[6])
    original.mkdir()
    (original / "new-file").write_text("preserve")
""")
        self.assertIn("could not restore the checkout; files at", self.session(
            self.worktree, "end", status=1, **env,
        ))
        self.assertEqual(sorted(path.name for path in self.worktree.iterdir()), ["new-file"])
        retained = list(self.root.glob(".repo-mailbox-preview-end-*/checkout/scripts/session"))
        self.assertEqual(len(retained), 1)

    def test_end_leaves_the_archive_detached_when_registration_is_already_removed(self):
        env = self.git_wrapper("""
if sys.argv[3:5] == ["worktree", "remove"]:
    subprocess.run([real_git, *sys.argv[1:]], check=True)
    sys.exit(17)
""")
        self.assertIn("could not restore the checkout; files at", self.session(
            self.worktree, "end", status=1, **env,
        ))
        retained = list(self.root.glob(".repo-mailbox-preview-end-*/files"))
        self.assertEqual(len(retained), 1)
        self.assertTrue((retained[0] / "scripts/session").is_file())
        self.assertFalse((retained[0] / ".git").exists())
        self.assertEqual(self.git(self.repo, "branch", "--list", "fix/mailbox-preview"), "fix/mailbox-preview")

    def test_end_restores_the_gitfile_when_archive_rename_is_interrupted(self):
        script = """
import os
from pathlib import Path
import runpy
import signal
import sys

rename = Path.rename
def interrupt_archive(path, target):
    if Path(target).name == "files":
        timing = os.environ["SESSION_TEST_INTERRUPT"]
        if timing == "after":
            rename(path, target)
        if timing == "term":
            os.kill(os.getpid(), signal.SIGTERM)
        raise KeyboardInterrupt
    return rename(path, target)

Path.rename = interrupt_archive
sys.path.insert(0, str(Path("scripts").resolve()))
sys.argv = ["scripts/session", "end"]
runpy.run_path("scripts/session", run_name="__main__")
"""
        for timing, status in (("before", 130), ("after", 130), ("term", 143)):
            with self.subTest(timing=timing):
                result = subprocess.run(
                    ["python3", "-c", script], cwd=self.worktree,
                    env={**self.env, "SESSION_TEST_INTERRUPT": timing},
                    stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True,
                )
                self.assertEqual(result.returncode, status, result.stdout)
                self.assertTrue((self.worktree / ".git").is_file())
                self.assertEqual(self.git(self.worktree, "status", "--porcelain"), "")
        self.session(self.worktree, "end")
        self.assertFalse(self.worktree.exists())

    def test_end_refuses_when_the_default_branch_changes_during_fetch(self):
        self.change(self.worktree, "session-change")
        self.git(self.worktree, "push", self.remote, "HEAD:refs/heads/master")
        self.git(self.remote, "update-ref", "refs/heads/main", self.base)
        env = self.git_wrapper("""
if sys.argv[3:4] == ["fetch"]:
    subprocess.run(
        [real_git, "-C", os.environ["SESSION_TEST_REMOTE"], "symbolic-ref", "HEAD", "refs/heads/main"],
        check=True,
    )
""")
        self.assertIn("default branch changed during fetch", self.session(
            self.worktree, "end", status=1, **env,
        ))
        self.assertTrue((self.worktree / "session-change").is_file())

    def test_end_preserves_the_branch_if_another_worktree_advances_it(self):
        env = self.git_wrapper("""
if sys.argv[3:5] == ["worktree", "remove"]:
    subprocess.run([real_git, *sys.argv[1:]], check=True)
    repo = Path(sys.argv[2])
    other = repo.parent / "other"
    subprocess.run(
        [real_git, "-C", str(repo), "worktree", "add", str(other), "fix/mailbox-preview"],
        check=True,
    )
    subprocess.run(
        [real_git, "-C", str(other), "commit", "--quiet", "--allow-empty", "-m", "Concurrent commit"],
        check=True,
    )
    sys.exit(0)
""")
        self.session(self.worktree, "end", **env)
        self.assertEqual(self.git(self.root / "other", "branch", "--show-current"), "fix/mailbox-preview")
        self.assertEqual(self.git(self.root / "other", "log", "-1", "--format=%s"), "Concurrent commit")
        self.assertTrue(list(self.root.glob(".repo-mailbox-preview-end-*/files/scripts/session")))

    def test_end_can_archive_a_landed_worktree_in_a_single_branch_clone(self):
        head = self.change(self.worktree, "session-change")
        self.git(self.worktree, "push", self.remote, "HEAD:refs/heads/main")
        self.git(self.remote, "symbolic-ref", "HEAD", "refs/heads/main")
        self.git(self.repo, "branch", "protected-local", self.base)
        self.git(self.repo, "config", "--replace-all", "remote.origin.fetch",
                 "+refs/heads/main:refs/heads/protected-local")
        self.git(self.repo, "config", "branch.fix/mailbox-preview.remote", "origin")
        self.git(self.repo, "config", "branch.fix/mailbox-preview.merge", "refs/heads/fix/mailbox-preview")
        self.session(self.worktree, "end")
        self.assertEqual(self.git(self.repo, "rev-parse", "fix/mailbox-preview"), head)
        self.assertEqual(self.git(self.repo, "rev-parse", "protected-local"), self.base)

    def test_end_keeps_a_relative_origin_resolvable_after_moving_the_checkout(self):
        head = self.change(self.worktree, "session-change")
        self.git(self.worktree, "push", self.remote, "HEAD:refs/heads/master")
        self.git(self.repo, "remote", "set-url", "origin", "../remote.git")
        env = self.git_wrapper("""
if sys.argv[1:2] == ["-C"] and "ls-remote" in sys.argv[3:]:
    assert sys.argv[2] == os.environ["SESSION_TEST_WORKTREE"]
""")
        self.session(self.worktree, "end", **env)
        self.assertEqual(self.git(self.repo, "rev-parse", "fix/mailbox-preview"), head)
