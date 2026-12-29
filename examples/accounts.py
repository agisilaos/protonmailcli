"""Starting a local session and isolating its settings."""

from sandbox import OTHER, OWNER, TO, check, lesson


@lesson("Bootstrap", "Diagnose an absent configuration and recover with local setup.")
def ex01(s):
    s.call("draft", "list", status=3, error="config_missing")
    s.setup()
    check(s.call("draft", "list")["count"], 0)


@lesson("Preview setup", "Verify setup previews leave a new config path absent.")
def ex02(s):
    check(s.setup(dry=True)["dryRun"], True)
    check(s.config.exists(), False)
    check(s.state.exists(), False)


@lesson("Saved profile", "Persist a nondefault profile and read it from later JSON metadata.")
def ex03(s):
    s.setup(profile="lab")
    s.call("auth", "status")
    check(s.meta["profile"], "lab")


@lesson("Invocation override", "Override the profile for a single call without changing the saved default.")
def ex04(s):
    s.setup(profile="team")
    s.call("--profile", "personal", "mailbox", "list")
    check(s.meta["profile"], "personal")
    s.call("mailbox", "list")
    check(s.meta["profile"], "team")


@lesson("Unattended setup", "Catch a missing username without opening an interactive prompt.")
def ex05(s):
    problem = s.call("setup", "--credential-store", "file", status=2, error="validation_error")
    check("--username" in problem["message"], True)
    check(s.config.exists(), False)


@lesson("Port validation", "Preserve valid settings after a failed port change.")
def ex06(s):
    s.setup()
    before = s.config.read_bytes()
    problem = s.call("setup", "--non-interactive", "--credential-store", "file",
                     "--username", OTHER, "--bridge-imap-port", "65536",
                     status=2, error="validation_error")
    check("IMAP port" in problem["message"], True)
    check(s.config.read_bytes() == before, True)
    check(s.call("auth", "status")["username"], OWNER)


def login(s):
    s.write("synthetic.txt", "example only\n", private=True)
    s.call("auth", "login", "--username", OTHER, "--password-file", "synthetic.txt")


@lesson("File session", "Use a synthetic private file for login and verify the saved session status.")
def ex07(s):
    s.setup()
    check(s.call("auth", "status")["loggedIn"], False)
    login(s)
    status = s.call("auth", "status")
    check(status["loggedIn"], True)
    check(status["username"], OTHER)


@lesson("Logout boundary", "Observe the retained file path after logging out of a simulated session.")
def ex08(s):
    s.setup()
    login(s)
    check(s.call("auth", "logout")["loggedIn"], False)
    status = s.call("auth", "status")
    check(status["loggedIn"], False)
    check(status["passwordFile"], "synthetic.txt")


@lesson("Account selection", "Select a second username and inspect both active and inactive entries.")
def ex09(s):
    s.setup()
    s.call("bridge", "account", "use", "--username", OTHER)
    accounts = s.call("bridge", "account", "list")
    check(accounts["active"], OTHER)
    check({a["username"]: a["active"] for a in accounts["accounts"]}, {OWNER: False, OTHER: True})


@lesson("State isolation", "Keep two independent draft collections under the same settings.")
def ex10(s):
    s.setup()
    for name in ("personal", "work"):
        s.call("draft", "create", "--to", TO, "--body", name, state=name + ".json")
    for name in ("personal", "work"):
        results = s.call("draft", "list", state=name + ".json")
        check([d["body"] for d in results["drafts"]], [name])
