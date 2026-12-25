class SessionRebaseCases:
    def test_branch_switch_during_fetch_stops_before_rebase(self):
        original = self.change(self.worktree, "session-change")
        advance = self.change(self.repo, "remote-change")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        env = self.git_wrapper("""
if sys.argv[3:4] == ["fetch"]:
    subprocess.run(
        [real_git, "-C", os.environ["SESSION_TEST_WORKTREE"], "switch", "--quiet", "-c", "fix/other"],
        check=True,
    )
""")
        self.session(self.worktree, "land", status=1, **env)
        self.assertEqual(self.git(self.worktree, "rev-parse", "fix/other"), original)
        self.assertEqual(self.git(self.worktree, "rev-parse", "fix/mailbox-preview"), original)
        self.assertEqual(self.remote_tip(), advance)

    def test_rebase_install_does_not_overwrite_an_ignored_file_created_late(self):
        original = self.change(self.worktree, "session-change")
        (self.repo / "fixture.pass").write_text("tracked upstream")
        self.git(self.repo, "add", "-f", "fixture.pass")
        self.git(self.repo, "commit", "--quiet", "-m", "Add fixture upstream")
        advance = self.git(self.repo, "rev-parse", "HEAD")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        env = self.git_wrapper("""
if "checkout" in sys.argv[3:] and "--no-overwrite-ignore" in sys.argv[3:]:
    Path(os.environ["SESSION_TEST_WORKTREE"], "fixture.pass").write_text("preserve")
""")
        self.assertIn("would be overwritten", self.session(
            self.worktree, "land", status=1, TMPDIR=str(self.root), **env,
        ))
        self.assertEqual((self.worktree / "fixture.pass").read_text(), "preserve")
        self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD"), original)
        self.assertEqual(self.git(self.worktree, "rev-parse", "refs/worktree/protonmailcli/session-base"),
                         self.base)
        self.assertEqual(self.remote_tip(), advance)
        self.git(self.remote, "update-ref", "refs/heads/master", self.base)
        (self.worktree / "fixture.pass").unlink()
        self.session(self.worktree, "land")
        self.assertEqual(self.remote_tip(), original)

    def test_rebase_install_preserves_a_commit_made_just_before_checkout(self):
        self.change(self.worktree, "session-change")
        advance = self.change(self.repo, "remote-change")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        env = self.git_wrapper("""
if sys.argv[3:] == ["rev-parse", "--path-format=absolute", "--git-path", "index"]:
    worktree = Path(os.environ["SESSION_TEST_WORKTREE"])
    (worktree / "concurrent-change").write_text("preserve")
    subprocess.run([real_git, "-C", str(worktree), "add", "concurrent-change"], check=True)
    subprocess.run(
        [real_git, "-C", str(worktree), "commit", "--quiet", "-m", "Concurrent commit"], check=True,
    )
""")
        self.assertIn("session changed before applying the candidate", self.session(
            self.worktree, "land", status=1, **env,
        ))
        self.assertEqual(self.git(self.worktree, "branch", "--show-current"), "fix/mailbox-preview")
        self.assertEqual(self.git(self.worktree, "log", "-1", "--format=%s"), "Concurrent commit")
        self.assertEqual((self.worktree / "concurrent-change").read_text(), "preserve")
        self.assertEqual(self.git(self.worktree, "rev-parse", "refs/worktree/protonmailcli/session-base"),
                         self.base)
        self.assertEqual(self.remote_tip(), advance)

    def test_rebase_install_preserves_an_edit_staged_just_before_the_index_lock(self):
        original = self.change(self.worktree, "session-change")
        advance = self.change(self.repo, "remote-change")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        env = self.git_wrapper("""
if sys.argv[3:] == ["rev-parse", "--path-format=absolute", "--git-path", "index"]:
    worktree = Path(os.environ["SESSION_TEST_WORKTREE"])
    (worktree / "remote-change").write_text("remote-change")
    subprocess.run([real_git, "-C", str(worktree), "add", "remote-change"], check=True)
""")
        self.assertIn("session index or files changed before applying the candidate", self.session(
            self.worktree, "land", status=1, **env,
        ))
        self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD"), original)
        self.assertEqual(self.git(self.worktree, "status", "--porcelain"), "A  remote-change")
        self.assertEqual((self.worktree / "remote-change").read_text(), "remote-change")
        self.assertEqual(self.remote_tip(), advance)

    def test_rebase_rollback_preserves_the_pre_installation_files_after_a_soft_reset(self):
        self.change(self.worktree, "session-change")
        advance = self.change(self.repo, "remote-change")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        env = self.git_wrapper("""
if "update-ref" in sys.argv[3:] and "--stdin" in sys.argv[3:]:
    subprocess.run(
        [real_git, "-C", os.environ["SESSION_TEST_WORKTREE"], "reset", "--soft",
         os.environ["SESSION_TEST_SOFT_RESET"]],
        check=True,
    )
""")
        self.session(
            self.worktree, "land", status=1, TMPDIR=str(self.root),
            SESSION_TEST_SOFT_RESET=self.base, **env,
        )
        self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD"), self.base)
        self.assertEqual((self.worktree / "session-change").read_text(), "session-change")
        self.assertEqual(self.git(self.worktree, "status", "--porcelain"), "A  session-change")
        self.assertFalse((self.worktree / "remote-change").exists())
        self.assertEqual(self.remote_tip(), advance)

    def test_matching_head_without_a_transaction_receipt_does_not_publish_the_candidate_index(self):
        self.change(self.worktree, "session-change")
        advance = self.change(self.repo, "remote-change")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        env = self.git_wrapper("""
if "update-ref" in sys.argv[3:] and "--stdin" in sys.argv[3:]:
    updates = sys.stdin.read()
    candidate = updates.splitlines()[0].split()[2]
    subprocess.run(
        [real_git, "-C", os.environ["SESSION_TEST_WORKTREE"], "reset", "--soft", candidate],
        check=True,
    )
    sys.exit(subprocess.run([real_git, *sys.argv[1:]], input=updates, text=True).returncode)
""")
        self.assertIn("recovery files retained", self.session(
            self.worktree, "land", status=1, TMPDIR=str(self.root), **env,
        ))
        self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD^"), advance)
        self.assertFalse((self.worktree / "remote-change").exists())
        self.assertEqual(self.git(self.worktree, "status", "--porcelain"), "D  remote-change")
        self.assertEqual(self.remote_tip(), advance)

    def test_partial_ref_transaction_retains_the_candidate_recovery_files(self):
        self.change(self.worktree, "session-change")
        advance = self.change(self.repo, "remote-change")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        env = self.git_wrapper("""
if "update-ref" in sys.argv[3:] and "--stdin" in sys.argv[3:]:
    updates = sys.stdin.read().splitlines()
    worktree = os.environ["SESSION_TEST_WORKTREE"]
    for update in updates[:2]:
        action, ref, new, old = update.split()
        assert action == "update"
        subprocess.run([real_git, "-C", worktree, "update-ref", ref, new, old], check=True)
    sys.exit(17)
""")
        self.assertIn("recovery files retained", self.session(
            self.worktree, "land", status=1, TMPDIR=str(self.root), **env,
        ))
        self.assertTrue(list(self.root.glob("protonmailcli-rebase-*/installation-index")))
        self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD^"), advance)
        self.assertFalse((self.worktree / "remote-change").exists())
        self.assertEqual(self.remote_tip(), advance)

    def test_partial_installation_retains_recovery_files_after_a_signal_or_checkout_error(self):
        original = self.change(self.worktree, "session-change")
        self.change(self.repo, "remote-change")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        env = self.git_wrapper("""
if "checkout" in sys.argv[3:] and "--no-overwrite-ignore" in sys.argv[3:]:
    import signal
    Path(os.environ["SESSION_TEST_WORKTREE"], "partial-candidate").write_text("partial")
    if os.environ["SESSION_TEST_INSTALL_FAILURE"] == "signal":
        os.kill(os.getppid(), signal.SIGTERM)
    sys.exit(17)
""")
        partial = self.worktree / "partial-candidate"
        for count, failure in enumerate(("signal", "error"), 1):
            with self.subTest(failure=failure):
                self.assertIn("recovery files retained", self.session(
                    self.worktree, "land", status=1, TMPDIR=str(self.root),
                    SESSION_TEST_INSTALL_FAILURE=failure, **env,
                ))
                self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD"), original)
                self.assertEqual(len(list(self.root.glob("protonmailcli-rebase-*/installation-index"))), count)
                self.assertEqual(partial.read_text(), "partial")
                partial.unlink()

    def test_rebase_install_locks_the_live_index_against_concurrent_commits(self):
        self.change(self.worktree, "session-change")
        advance = self.change(self.repo, "remote-change")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        marker = self.root / "index-lock"
        env = self.git_wrapper("""
if "update-ref" in sys.argv[3:] and "--stdin" in sys.argv[3:]:
    worktree = os.environ["SESSION_TEST_WORKTREE"]
    result = subprocess.run(
        [real_git, "-C", worktree, "commit", "--quiet", "--allow-empty", "-m", "Concurrent commit"],
        stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
    )
    assert result.returncode and "index.lock" in result.stderr
    Path(os.environ["SESSION_TEST_INDEX_LOCK"]).touch()
""")
        self.session(self.worktree, "land", SESSION_TEST_INDEX_LOCK=str(marker), **env)
        self.assertTrue(marker.is_file())
        self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD^"), advance)
        self.assertEqual(self.git(self.worktree, "status", "--porcelain"), "")

    def test_rebase_install_keeps_the_session_branch_reserved(self):
        self.change(self.worktree, "session-change")
        advance = self.change(self.repo, "remote-change")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        marker = self.root / "branch-reservation"
        env = self.git_wrapper("""
if "update-ref" in sys.argv[3:] and "--stdin" in sys.argv[3:]:
    repo = Path(os.environ["SESSION_TEST_PRIMARY"])
    other = repo.parent / "other"
    result = subprocess.run(
        [real_git, "-C", str(repo), "worktree", "add", str(other), "fix/mailbox-preview"],
        stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
    )
    assert result.returncode and not other.exists()
    Path(os.environ["SESSION_TEST_RESERVATION"]).touch()
""")
        self.session(self.worktree, "land", SESSION_TEST_RESERVATION=str(marker), **env)
        self.assertTrue(marker.is_file())
        self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD^"), advance)
        self.assertEqual(self.remote_tip(), self.git(self.worktree, "rev-parse", "HEAD"))

    def test_install_transaction_rejects_switching_to_another_branch_at_the_same_commit(self):
        original = self.change(self.worktree, "session-change")
        advance = self.change(self.repo, "remote-change")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        env = self.git_wrapper("""
if "update-ref" in sys.argv[3:] and "--stdin" in sys.argv[3:]:
    worktree = os.environ["SESSION_TEST_WORKTREE"]
    subprocess.run(
        [real_git, "-C", worktree, "branch", "fix/other"],
        check=True,
    )
    subprocess.run(
        [real_git, "-C", worktree, "symbolic-ref", "HEAD", "refs/heads/fix/other"],
        check=True,
    )
""")
        self.assertIn("checked-out branch changed during installation", self.session(
            self.worktree, "land", status=1, **env,
        ))
        self.assertEqual(self.git(self.worktree, "branch", "--show-current"), "fix/other")
        self.assertEqual(self.git(self.worktree, "rev-parse", "fix/mailbox-preview"), original)
        self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD"), original)
        self.assertEqual(self.git(self.worktree, "status", "--porcelain"), "")
        self.assertEqual(self.remote_tip(), advance)

    def test_land_refuses_a_split_index(self):
        self.git(self.worktree, "update-index", "--split-index")
        self.assertIn("disable the split index", self.session(self.worktree, "land", status=1))

    def test_rehearsal_skips_hooks_configured_only_for_candidate_metadata(self):
        self.change(self.worktree, "session-change")
        self.change(self.repo, "remote-change")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        hook = self.root / "candidate-hook"
        hook.write_text('#!/bin/sh\ntouch "$SESSION_TEST_CANDIDATE_HOOK"\nexit 17\n')
        hook.chmod(0o755)
        config = self.root / "gitconfig"
        included = self.root / "conditional-gitconfig"
        self.git(self.repo, "config", "--file", included, "hook.fixture-candidate.event", "post-checkout")
        self.git(self.repo, "config", "--file", included, "hook.fixture-candidate.command", hook)
        self.git(self.repo, "config", "--file", config,
                 "includeIf.gitdir:**/worktrees/checkout.path", included)
        marker = self.root / "candidate-hook-ran"
        self.session(
            self.worktree, "land", "--dry-run", GIT_CONFIG_GLOBAL=str(config),
            SESSION_TEST_CANDIDATE_HOOK=str(marker),
        )
        self.assertFalse(marker.exists())

    def test_rewind_after_an_attempt_preserves_the_remote_rewrite(self):
        self.change(self.worktree, "session-change")
        prior_tip = self.change(self.repo, "remote-change")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        self.session(self.worktree, "land", status=1, SESSION_TEST_GATE_EXIT="17")
        self.git(self.remote, "update-ref", "refs/heads/master", self.base)
        self.git(self.repo, "replace", "--graft", self.base, prior_tip)
        self.assertIn("no longer descends", self.session(self.worktree, "land", status=1))
        self.assertEqual(self.remote_tip(), self.base)

    def test_rebase_reapplies_a_patch_previously_reverted_on_the_remote(self):
        self.change(self.worktree, "session-change")
        (self.repo / "session-change").write_text("session-change")
        self.git(self.repo, "add", "session-change")
        self.git(self.repo, "commit", "--quiet", "-m", "Apply the same patch upstream")
        self.git(self.repo, "revert", "--no-edit", "HEAD")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        self.session(self.worktree, "land")
        self.assertEqual(self.git(self.remote, "show", "refs/heads/master:session-change"), "session-change")

    def test_merge_commits_are_preserved_on_refusal(self):
        self.change(self.worktree, "session-change")
        self.git(self.repo, "switch", "--quiet", "-c", "side")
        self.change(self.repo, "side-change")
        self.git(self.worktree, "merge", "--quiet", "--no-ff", "-m", "Merge side", "side")
        merge = self.git(self.worktree, "rev-parse", "HEAD")
        self.assertIn("contains merge commits", self.session(self.worktree, "land", status=1))
        self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD"), merge)
        self.assertEqual(self.remote_tip(), self.base)

    def test_rebase_conflict_reports_the_base_and_leaves_the_session_untouched(self):
        original = self.change(self.worktree, "conflict")
        (self.repo / "conflict").write_text("upstream")
        self.git(self.repo, "add", "conflict")
        self.git(self.repo, "commit", "--quiet", "-m", "Add a conflicting upstream file")
        base = self.git(self.repo, "rev-parse", "HEAD")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        self.assertIn(f"rebase onto {base} did not complete", self.session(
            self.worktree, "land", status=1,
        ))
        self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD"), original)
        self.assertEqual(self.git(self.worktree, "status", "--porcelain"), "")
        self.assertEqual((self.worktree / "conflict").read_text(), "conflict")
        self.assertEqual(self.remote_tip(), base)

    def test_rebase_refuses_different_worktree_checkout_conversions(self):
        original = self.change(self.worktree, "session-change")
        base = self.change(self.repo, "remote-change")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        metadata = self.git(self.worktree, "rev-parse", "--absolute-git-dir")
        config = self.root / "gitconfig"
        included = self.root / "conditional-gitconfig"
        self.git(self.repo, "config", "--file", config, f"includeIf.gitdir:{metadata}.path", included)
        for setting in ("autocrlf = true", "symlinks = false"):
            with self.subTest(setting=setting):
                included.write_text(f"[core]\n    {setting}\n")
                self.assertIn("checkout conversion settings differ", self.session(
                    self.worktree, "land", status=1, TMPDIR=str(self.root), GIT_CONFIG_GLOBAL=str(config),
                ))
        self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD"), original)
        self.assertFalse((self.worktree / "remote-change").exists())
        self.assertFalse(list(self.root.glob("protonmailcli-rebase-*")))
        self.assertEqual(self.remote_tip(), base)
