class SessionPushCases:
    def test_transport_change_during_qualification_refuses_push(self):
        self.change(self.worktree, "session-change")
        self.assertIn("origin's transport settings changed during qualification", self.session(
            self.worktree, "land", status=1, SESSION_TEST_CHANGE_TRANSPORT="1",
        ))
        self.assertEqual(self.remote_tip(), self.base)

    def test_landing_pins_the_original_remote_when_push_url_changes(self):
        head = self.change(self.worktree, "session-change")
        fork = self.root / "fork.git"
        self.git(self.repo, "clone", "--quiet", "--bare", self.remote, fork)
        self.session(self.worktree, "land", SESSION_TEST_SWAP_PUSHURL=str(fork))
        self.assertEqual(self.remote_tip(), head)
        self.assertEqual(self.git(fork, "rev-parse", "refs/heads/master"), self.base)

    def test_push_ignores_a_new_url_rewrite(self):
        head = self.change(self.worktree, "session-change")
        fork = self.root / "fork.git"
        self.git(self.repo, "clone", "--quiet", "--bare", self.remote, fork)
        config_hook = self.root / "configured-hook"
        config_hook.write_text('#!/bin/sh\ntouch "$SESSION_TEST_CONFIG_HOOK"\n')
        config_hook.chmod(0o755)
        self.git(self.repo, "config", "hook.fixture.event", "pre-push")
        self.git(self.repo, "config", "hook.fixture.command", config_hook)
        self.git(self.repo, "config", "hook.pre-push.enabled", "false")
        marker = self.root / "configured-hook-ran"
        self.session(
            self.worktree, "land", SESSION_TEST_REWRITE_PUSHURL=str(fork),
            SESSION_TEST_CONFIG_HOOK=str(marker),
        )
        self.assertFalse(marker.exists())
        self.assertEqual(self.remote_tip(), head)
        self.assertEqual(self.git(fork, "rev-parse", "refs/heads/master"), self.base)

    def test_rehearsal_skips_hooks_enabled_by_the_temporary_push_remote(self):
        self.change(self.worktree, "session-change")
        alias = self.root / "alias.git"
        self.git(self.repo, "remote", "set-url", "origin", alias)
        self.git(self.repo, "config", f"url.{self.remote}.insteadOf", alias)
        hook = self.root / "conditional-pre-push"
        hook.write_text('#!/bin/sh\ntouch "$SESSION_TEST_CONDITIONAL_HOOK"\nexit 17\n')
        hook.chmod(0o755)
        config = self.root / "gitconfig"
        included = self.root / "conditional-gitconfig"
        self.git(self.repo, "config", "--file", included, "hook.fixture-conditional.event", "pre-push")
        self.git(self.repo, "config", "--file", included, "hook.fixture-conditional.command", hook)
        self.git(self.repo, "config", "--file", config,
                 f"includeIf.hasconfig:remote.*.url:{self.remote}.path", included)
        marker = self.root / "conditional-pre-push-ran"
        env = self.git_wrapper("""
if "push" in sys.argv[3:] and any(arg.startswith("core.hooksPath=") for arg in sys.argv[3:]):
    git_dir = next(arg for arg in sys.argv if arg.startswith("--git-dir="))
    result = subprocess.run(
        [real_git, "-C", sys.argv[2], git_dir, "config", "--get", "hook.fixture-conditional.event"],
        text=True, stdout=subprocess.PIPE,
    )
    assert result.returncode == 1 and not result.stdout
""")
        self.session(
            self.worktree, "land", "--dry-run", GIT_CONFIG_GLOBAL=str(config),
            SESSION_TEST_CONDITIONAL_HOOK=str(marker), **env,
        )
        self.assertFalse(marker.exists())

    def test_push_does_not_load_transport_changes_enabled_by_the_temporary_remote(self):
        head = self.change(self.worktree, "session-change")
        alias = self.root / "alias.git"
        self.git(self.repo, "remote", "set-url", "origin", alias)
        self.git(self.repo, "config", f"url.{self.remote}.insteadOf", alias)
        config = self.root / "gitconfig"
        included = self.root / "conditional-gitconfig"
        self.git(self.repo, "config", "--file", included, "core.sshCommand", "ssh -F fixture")
        self.git(self.repo, "config", "--file", config,
                 f"includeIf.hasconfig:remote.*.url:{self.remote}.path", included)
        env = self.git_wrapper("""
if "push" in sys.argv[3:] and any(arg.startswith("core.hooksPath=") for arg in sys.argv[3:]):
    git_dir = next(arg for arg in sys.argv if arg.startswith("--git-dir="))
    result = subprocess.run(
        [real_git, "-C", sys.argv[2], git_dir, "config", "--get", "core.sshCommand"],
        text=True, stdout=subprocess.PIPE,
    )
    assert result.returncode == 1 and not result.stdout
""")
        self.session(self.worktree, "land", GIT_CONFIG_GLOBAL=str(config), **env)
        self.assertEqual(self.remote_tip(), head)

    def test_rebase_does_not_follow_a_second_url_rewrite(self):
        self.change(self.worktree, "session-change")
        fork = self.root / "fork.git"
        self.git(self.repo, "clone", "--quiet", "--bare", self.remote, fork)
        expected_base = self.change(self.repo, "remote-change")
        self.git(self.repo, "push", "--quiet", "origin", "master")
        alias = self.root / "alias.git"
        self.git(self.repo, "remote", "set-url", "origin", alias)
        self.git(self.repo, "config", f"url.{self.remote}.insteadOf", alias)
        self.git(self.repo, "config", f"url.{fork}.insteadOf", self.remote)

        self.session(self.worktree, "land")
        self.assertEqual(self.git(self.worktree, "rev-parse", "HEAD^"), expected_base)
        self.assertEqual(self.remote_tip(), self.git(self.worktree, "rev-parse", "HEAD"))
        self.assertEqual(self.git(fork, "rev-parse", "refs/heads/master"), self.base)

    def test_push_refuses_a_default_change_in_the_configured_hook(self):
        self.change(self.worktree, "session-change")
        self.git(self.remote, "update-ref", "refs/heads/main", self.base)
        fork = self.root / "fork.git"
        self.git(self.repo, "clone", "--quiet", "--bare", self.remote, fork)
        hook = self.repo / ".git/hooks/pre-push"
        hook.write_text("""#!/bin/sh
set -e
git --git-dir="$SESSION_TEST_REMOTE" symbolic-ref HEAD refs/heads/main
git config "url.$SESSION_TEST_FORK.insteadOf" "$SESSION_TEST_REMOTE"
""")
        hook.chmod(0o755)
        self.assertIn("default branch changed before the push", self.session(
            self.worktree, "land", status=1, SESSION_TEST_FORK=str(fork),
        ))
        self.assertEqual(self.remote_tip(), self.base)
        self.assertEqual(self.git(self.remote, "rev-parse", "refs/heads/main"), self.base)
        self.assertEqual(self.git(fork, "rev-parse", "refs/heads/master"), self.base)

    def test_final_remote_lookup_preserves_configured_authentication(self):
        head = self.change(self.worktree, "session-change")
        self.git(self.repo, "config", "http.https://fixture.invalid.extraHeader", "Authorization: fixture")
        self.git(self.repo, "config", "core.askPass", "/fixture/git-askpass")
        self.git(self.repo, "config", "remote.origin.proxy", "")
        self.git(self.repo, "config", "remote.origin.proxyAuthMethod", "basic")
        for helper in ("first", "", "last"):
            self.git(self.repo, "config", "--add", "credential.helper", helper)
        hook = self.repo / ".git/hooks/pre-push"
        hook.write_text("""#!/bin/sh
set -e
git config remote.origin.proxyAuthMethod digest
git config core.askPass /fixture/changed-askpass
""")
        hook.chmod(0o755)
        marker = self.root / "transport-checked"
        env = self.git_wrapper("""
if "push" in sys.argv[3:] and any(arg.startswith("core.hooksPath=") for arg in sys.argv[3:]):
    settings = {
        os.environ[f"GIT_CONFIG_KEY_{index}"]: os.environ[f"GIT_CONFIG_VALUE_{index}"]
        for index in range(int(os.environ["GIT_CONFIG_COUNT"]))
    }
    prefix = next(key.rsplit(".", 1)[0] for key in settings if key.endswith(".url"))
    assert settings[f"{prefix}.proxy"] == ""
    assert settings[f"{prefix}.proxyauthmethod"] == "basic"
if sys.argv[1:3] == ["--git-dir=/dev/null", "ls-remote"]:
    def config(*args):
        return subprocess.check_output([real_git, "--git-dir=/dev/null", "config", *args], text=True)
    assert config("--get", "http.https://fixture.invalid.extraHeader") == "Authorization: fixture\\n"
    assert config("--get-all", "credential.helper").splitlines() == ["first", "", "last"]
    assert config("--get", "core.askPass") == "/fixture/git-askpass\\n"
    assert config("--get", "remote.protonmailcli-endpoint.proxy") == "\\n"
    assert config("--get", "remote.protonmailcli-endpoint.proxyAuthMethod") == "basic\\n"
    Path(os.environ["SESSION_TEST_TRANSPORT_CHECK"]).touch()
""")
        self.session(self.worktree, "land", SESSION_TEST_TRANSPORT_CHECK=str(marker), **env)
        self.assertTrue(marker.is_file())
        self.assertEqual(self.git(self.repo, "config", "--get", "remote.origin.proxyAuthMethod"), "digest")
        self.assertEqual(self.remote_tip(), head)

    def test_isolated_push_preserves_push_option_order_and_resets(self):
        head = self.change(self.worktree, "session-change")
        self.git(self.remote, "config", "receive.advertisePushOptions", "true")
        hook = self.remote / "hooks/pre-receive"
        hook.write_text("""#!/bin/sh
printf '%s\\n' "$GIT_PUSH_OPTION_COUNT" "$GIT_PUSH_OPTION_0" "$GIT_PUSH_OPTION_1" > "$SESSION_TEST_PUSH_OPTIONS"
""")
        hook.chmod(0o755)
        for option in ("discard", "", "workflow=fixture", "order=second"):
            self.git(self.repo, "config", "--add", "push.pushOption", option)
        options = self.root / "push-options"
        self.session(self.worktree, "land", SESSION_TEST_PUSH_OPTIONS=str(options))
        self.assertEqual(options.read_text().splitlines(), ["2", "workflow=fixture", "order=second"])
        self.assertEqual(self.remote_tip(), head)

    def test_isolated_push_preserves_required_push_signing(self):
        self.change(self.worktree, "session-change")
        self.git(self.repo, "config", "push.gpgSign", "true")
        self.assertIn("does not support --signed push", self.session(self.worktree, "land", status=1))
        self.assertEqual(self.remote_tip(), self.base)

    def test_landing_does_not_recreate_a_branch_deleted_just_before_push(self):
        self.change(self.worktree, "session-change")
        env = self.git_wrapper("""
if "push" in sys.argv[3:] and any(arg.startswith("core.hooksPath=") for arg in sys.argv[3:]):
    subprocess.run(
        [real_git, "-C", os.environ["SESSION_TEST_REMOTE"], "update-ref", "-d", "refs/heads/master"],
        check=True,
    )
""")
        self.session(self.worktree, "land", status=1, **env)
        self.assertEqual(self.git(self.remote, "for-each-ref", "refs/heads/master"), "")
