class SessionCleanupCases:
    archive_ref = "refs/archive/worktree/repo-mailbox-preview"

    def mark_landed(self):
        head = self.change(self.worktree, "session-change")
        self.git(self.repo, "update-ref", "refs/remotes/origin/master", head)
        self.git(self.repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/master")
        return head

    def test_prune_keeps_new_session_without_commits(self):
        self.assertIn("no commits built", self.session(self.repo, "prune", "--apply"))
        self.assertTrue(self.worktree.is_dir())

    def test_list_and_prune_preview_then_archive_only_a_landed_session(self):
        head = self.mark_landed()
        listing = self.session(self.repo, "list")
        self.assertIn(f"{self.worktree}  {head[:9]}  landed", listing)
        self.assertIn("would   " + str(self.worktree), self.session(self.repo, "prune"))
        self.assertTrue(self.worktree.is_dir())
        self.assertEqual(self.git(self.repo, "for-each-ref", "refs/archive"), "")
        self.session(self.repo, "prune", "--apply")
        self.assertFalse(self.worktree.exists())
        saved = list(self.root.glob(".repo-mailbox-preview-end-*/files/session-change"))
        self.assertEqual([path.read_text() for path in saved], ["session-change"])
        self.assertEqual(self.git(self.repo, "rev-parse", self.archive_ref), head)
        self.assertEqual(self.git(self.repo, "rev-parse", "fix/mailbox-preview"), head)
        self.assertIn("No session worktrees", self.session(self.repo, "list"))
        self.assertIn("Nothing to prune", self.session(self.repo, "prune", "--apply"))

    def test_prune_keeps_unrelated_matching_locked_and_missing_worktrees(self):
        self.mark_landed()
        manual = self.root / "repo-manual"
        other = self.root / "other"
        missing = self.root / "offline"
        self.git(self.repo, "worktree", "add", "-b", "fix/manual", manual, self.base)
        self.git(self.repo, "worktree", "add", "--detach", other, self.base)
        self.git(self.repo, "worktree", "add", "--detach", missing, self.base)
        missing.rename(self.root / "away")
        self.git(self.repo, "worktree", "lock", self.worktree)
        listing = self.session(self.repo, "list")
        for reason in ("no session record", "not a session branch", "missing", "locked worktree"):
            self.assertIn(reason, listing)
        self.git(self.repo, "worktree", "unlock", self.worktree)
        self.session(self.repo, "prune", "--apply")
        self.assertFalse(self.worktree.exists())
        registered = self.git(self.repo, "worktree", "list", "--porcelain")
        for path in (manual, other, missing):
            self.assertIn(f"worktree {path}\n", registered)
        self.assertTrue(manual.is_dir())
        self.assertTrue(other.is_dir())

    def test_prune_keeps_dirty_ignored_and_unlanded_sessions(self):
        self.mark_landed()
        self.git(self.repo, "config", "status.showUntrackedFiles", "no")
        for name in ("local.pass", "scratch", ".gitignore"):
            path = self.worktree / name
            path.write_text("fixture")
            self.assertIn("dirty", self.session(self.repo, "list"))
            self.assertIn("Nothing to prune", self.session(self.repo, "prune", "--apply"))
            self.assertEqual(path.read_text(), "fixture")
            path.unlink()
        self.git(self.worktree, "restore", ".gitignore")
        self.change(self.worktree, "ahead")
        self.assertIn("unlanded", self.session(self.repo, "list"))
        self.assertIn("Nothing to prune", self.session(self.repo, "prune", "--apply"))
        self.assertTrue((self.worktree / "ahead").exists())

    def test_prune_keeps_current_checkout_and_hidden_index_changes(self):
        self.mark_landed()
        self.assertIn("current checkout", self.session(self.worktree, "prune", "--apply"))
        self.git(self.worktree, "update-index", "--skip-worktree", ".gitignore")
        path = self.worktree / ".gitignore"
        path.write_text("private")
        self.assertIn("restore normal index tracking", self.session(self.repo, "prune", "--apply"))
        self.assertEqual(path.read_text(), "private")

    def test_prune_preserves_existing_archive(self):
        self.mark_landed()
        tip = self.change(self.repo, "other")
        self.git(self.repo, "update-ref", self.archive_ref, tip)
        self.assertIn("archive already exists", self.session(self.repo, "prune", "--apply"))
        self.assertEqual(self.git(self.repo, "rev-parse", self.archive_ref), tip)
        self.assertTrue(self.worktree.exists())

    def test_prune_restores_ignored_file_added_during_move(self):
        self.mark_landed()
        env = self.git_wrapper("""
worktree = Path(os.environ["SESSION_TEST_WORKTREE"])
if sys.argv[3:6] == ["worktree", "move", str(worktree)]:
    (worktree / "late.pass").write_text("private")
""")
        self.assertIn("restored", self.session(self.repo, "prune", "--apply", status=1, **env))
        self.assertEqual((self.worktree / "late.pass").read_text(), "private")
        self.assertEqual(self.git(self.repo, "for-each-ref", "refs/archive"), "")
        (self.worktree / "late.pass").unlink()
        self.session(self.repo, "prune", "--apply")
        self.assertFalse(self.worktree.exists())

    def test_prune_keeps_locked_and_in_progress_sessions(self):
        self.mark_landed()
        self.git(self.repo, "worktree", "lock", self.worktree)
        self.assertIn("locked worktree", self.session(self.repo, "prune", "--apply"))
        self.git(self.repo, "worktree", "unlock", self.worktree)
        other = self.change(self.repo, "parallel-change")
        self.git(self.worktree, "merge", "--no-commit", other)
        self.assertIn("finish the Git operation", self.session(self.repo, "prune", "--apply"))
        self.git(self.worktree, "merge", "--abort")
        self.assertTrue(self.worktree.is_dir())
        self.assertEqual(self.git(self.repo, "for-each-ref", "refs/archive"), "")

    def test_prune_keeps_default_branch_session(self):
        head = self.mark_landed()
        default = "refs/remotes/origin/fix/mailbox-preview"
        self.git(self.repo, "update-ref", default, head)
        self.git(self.repo, "symbolic-ref", "refs/remotes/origin/HEAD", default)
        self.assertIn(": default branch", self.session(self.repo, "prune", "--apply"))
        self.assertTrue(self.worktree.is_dir())
        self.assertEqual(self.git(self.repo, "for-each-ref", "refs/archive"), "")

    def test_prune_preserves_archive_and_checkout_when_unregister_fails(self):
        head = self.mark_landed()
        env = self.git_wrapper("""
if sys.argv[3:5] == ["worktree", "remove"]:
    sys.exit(1)
""")
        result = self.session(self.repo, "prune", "--apply", status=1, **env)
        self.assertIn(f"restored {self.worktree}", result)
        self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD"), head)
        self.assertEqual(self.git(self.repo, "rev-parse", self.archive_ref), head)
        self.assertIn("archive already exists", self.session(self.repo, "prune", "--apply"))
        self.assertTrue((self.worktree / "session-change").is_file())

    def test_prune_keeps_relocated_and_renamed_session(self):
        self.mark_landed()
        other = self.root / "repo-other"
        self.git(self.worktree, "branch", "-m", "fix/other")
        self.git(self.repo, "worktree", "move", self.worktree, other)
        self.assertIn("cannot verify original session path", self.session(self.repo, "list"))
        self.assertIn("Nothing to prune", self.session(self.repo, "prune", "--apply"))
        self.assertTrue((other / "session-change").is_file())

    def test_prune_keeps_dangling_symbolic_archive(self):
        self.mark_landed()
        target = "refs/heads/gone"
        self.git(self.repo, "symbolic-ref", self.archive_ref, target)
        self.assertIn("archive already exists", self.session(self.repo, "list"))
        self.assertIn("Nothing to prune", self.session(self.repo, "prune", "--apply"))
        self.assertEqual(self.git(self.repo, "symbolic-ref", self.archive_ref), target)
        self.assertTrue(self.worktree.is_dir())

    def test_prune_restores_checkout_if_default_rewinds_during_move(self):
        head = self.mark_landed()
        env = self.git_wrapper("""
if sys.argv[3:6] == ["worktree", "move", os.environ["SESSION_TEST_WORKTREE"]]:
    subprocess.run([real_git, "-C", sys.argv[2], "update-ref",
                    "refs/remotes/origin/master", "HEAD"], check=True)
""")
        result = self.session(self.repo, "prune", "--apply", status=1, **env)
        self.assertIn("no longer eligible", result)
        self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD"), head)
        self.assertEqual(self.git(self.repo, "for-each-ref", "refs/archive"), "")

    def test_prune_protects_checkout_with_undecodable_index_output(self):
        self.mark_landed()
        self.session(self.repo, "start", "another")
        env = self.git_wrapper("""
if sys.argv[2] == os.environ["SESSION_TEST_WORKTREE"] and sys.argv[-3:] == ["ls-files", "-v", "-z"]:
    sys.stdout.buffer.write(b"H " + bytes([255, 0]))
    sys.exit(0)
""")
        listing = self.session(self.repo, "list", **env)
        self.assertIn("could not verify checkout", listing)
        self.assertIn("repo-another", listing)
        self.assertIn("Nothing to prune", self.session(self.repo, "prune", "--apply", **env))
        self.assertTrue(self.worktree.is_dir())

    def test_prune_does_not_infer_default_from_one_tracking_branch(self):
        head = self.mark_landed()
        self.git(self.repo, "symbolic-ref", "-d", "refs/remotes/origin/HEAD")
        self.git(self.repo, "update-ref", "-d", "refs/remotes/origin/master")
        self.git(self.repo, "update-ref", "refs/remotes/origin/topic", head)
        self.assertIn("cannot verify origin/HEAD", self.session(self.repo, "prune", "--apply"))
        self.assertTrue(self.worktree.is_dir())

    def test_prune_keeps_checkout_when_status_warns(self):
        self.mark_landed()
        env = self.git_wrapper("""
if "status" in sys.argv and "--porcelain" in sys.argv:
    print("warning: could not open directory", file=sys.stderr)
    sys.exit(0)
""")
        self.assertIn("Git reported a warning", self.session(self.repo, "prune", "--apply", **env))
        self.assertTrue(self.worktree.is_dir())

    def test_prune_protects_checkout_with_invalid_archive_name(self):
        self.repo = self.repo.rename(self.root / "repo spaced")
        self.session(self.repo, "start", "spaced")
        self.worktree = self.root / "repo spaced-spaced"
        self.mark_landed()
        self.assertIn("invalid archive reference", self.session(self.repo, "list"))
        self.assertIn("Nothing to prune", self.session(self.repo, "prune", "--apply"))
        self.assertTrue(self.worktree.is_dir())

    def test_prune_does_not_resolve_missing_tracking_ref_through_tag(self):
        head = self.mark_landed()
        self.git(self.repo, "update-ref", "-d", "refs/remotes/origin/master")
        self.git(self.repo, "update-ref", "refs/tags/refs/remotes/origin/master", head)
        self.assertIn("cannot verify origin/HEAD", self.session(self.repo, "prune", "--apply"))
        self.assertTrue(self.worktree.is_dir())

    def test_prune_handles_non_utf8_lock_reason_on_another_worktree(self):
        self.mark_landed()
        other = self.root / "other"
        self.git(self.repo, "worktree", "add", "--detach", other, self.base)
        self.git(self.repo, "worktree", "lock", "--reason", bytes([255]), other)
        self.assertIn("locked worktree", self.session(self.repo, "list"))
        self.session(self.repo, "prune", "--apply")
        self.assertTrue(other.is_dir())
        self.assertFalse(self.worktree.exists())

    def test_prune_preserves_unresolved_notes_merge_metadata(self):
        from pathlib import Path

        self.mark_landed()
        metadata = Path(self.git(self.worktree, "rev-parse", "--absolute-git-dir"))
        for marker in ("NOTES_MERGE_PARTIAL", "NOTES_MERGE_REF", "NOTES_MERGE_WORKTREE"):
            with self.subTest(marker=marker):
                path = metadata / marker
                path.write_text("pending notes")
                self.assertIn("finish the Git operation", self.session(self.repo, "prune", "--apply"))
                self.assertEqual(path.read_text(), "pending notes")
                path.unlink()

    def test_prune_keeps_session_when_remote_head_is_undecodable(self):
        self.mark_landed()
        env = self.git_wrapper("""
if "symbolic-ref" in sys.argv and sys.argv[-1] == "refs/remotes/origin/HEAD":
    sys.stdout.buffer.write(b"refs/remotes/origin/" + bytes([255, 10]))
    sys.exit(0)
""")
        self.assertIn("cannot verify origin/HEAD", self.session(self.repo, "list", **env))
        self.assertIn("Nothing to prune", self.session(self.repo, "prune", "--apply", **env))
        self.assertTrue(self.worktree.is_dir())

    def test_prune_keeps_redirected_checkout(self):
        self.mark_landed()
        copy = self.root / "copy"
        self.git(self.repo, "worktree", "add", "--detach", copy, self.git(self.worktree, "rev-parse", "HEAD"))
        self.git(self.repo, "config", "extensions.worktreeConfig", "true")
        self.git(self.worktree, "config", "--worktree", "core.worktree", copy)
        private = self.worktree / "private.pass"
        private.write_text("fixture")
        self.assertIn("different checkout", self.session(self.repo, "prune", "--apply"))
        self.assertEqual(private.read_text(), "fixture")

    def test_prune_keeps_private_worktree_refs(self):
        self.mark_landed()
        self.git(self.worktree, "update-ref", "refs/worktree/keep", self.base)
        self.assertIn("additional worktree references", self.session(self.repo, "prune", "--apply"))
        self.assertEqual(self.git(self.worktree, "rev-parse", "refs/worktree/keep"), self.base)

    def test_prune_keeps_dangling_private_worktree_refs(self):
        self.mark_landed()
        target = "refs/heads/gone"
        self.git(self.worktree, "symbolic-ref", "refs/worktree/keep", target)
        self.assertIn("additional worktree references", self.session(self.repo, "prune", "--apply"))
        self.assertEqual(self.git(self.worktree, "symbolic-ref", "refs/worktree/keep"), target)

    def test_prune_keeps_custom_root_ref(self):
        head = self.mark_landed()
        saved = self.git(self.worktree, "commit-tree", f"{head}^{{tree}}", "-p", head, "-m", "saved")
        self.git(self.worktree, "update-ref", "SAVED_HEAD", saved)
        self.assertIn("additional worktree references", self.session(self.repo, "prune", "--apply"))
        self.assertEqual(self.git(self.worktree, "rev-parse", "SAVED_HEAD"), saved)

    def test_prune_restores_checkout_on_final_ancestry_warning(self):
        self.mark_landed()
        env = self.git_wrapper("""
if "merge-base" in sys.argv and not Path(os.environ["SESSION_TEST_WORKTREE"]).exists():
    print("warning: incomplete ancestry check", file=sys.stderr)
""")
        result = self.session(self.repo, "prune", "--apply", status=1, **env)
        self.assertIn("Git reported a warning", result)
        self.assertTrue((self.worktree / "session-change").is_file())
        self.assertEqual(self.git(self.repo, "for-each-ref", "refs/archive"), "")

    def test_prune_skips_busy_index_and_locks_before_move(self):
        from pathlib import Path

        self.mark_landed()
        lock = Path(self.git(self.worktree, "rev-parse", "--absolute-git-dir")) / "index.lock"
        lock.write_text("busy")
        self.assertIn("index is locked", self.session(self.repo, "list"))
        self.assertIn("Nothing to prune", self.session(self.repo, "prune", "--apply"))
        self.assertEqual(lock.read_text(), "busy")
        lock.unlink()
        env = self.git_wrapper("""
if sys.argv[3:6] == ["worktree", "move", os.environ["SESSION_TEST_WORKTREE"]]:
    assert Path(os.environ["SESSION_TEST_INDEX_LOCK"]).is_file()
""")
        self.session(self.repo, "prune", "--apply", SESSION_TEST_INDEX_LOCK=str(lock), **env)
        self.assertFalse(self.worktree.exists())
