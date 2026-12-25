# Scope macOS Keychain credentials to a Bridge account and its endpoints

New interactive macOS setups default to Keychain so people can use the CLI without managing a password file. Scope credentials to the exact Bridge username and configured endpoints, since switching accounts or changing the destination must never silently reuse another connection's password.

## Consequences

- Check port reachability, prompt for the Bridge password without echoing it and verify IMAP login before saving the credential and configuration.
- Preserve existing file and environment workflows. An explicit `auth migrate --to keychain` verifies the file credential, saves it and checks retrieval before switching the configuration. Leave the original file untouched.
- Under `--no-input`, use Keychain only when access requires no interaction. If authorization is required, report the failure without prompting or silently switching sources.
- Use the native macOS Security framework and adapt the macOS release build accordingly. Keep the existing credential mechanisms on Linux and Windows.
- Manage only local, non-synchronizing items created by protonmailcli. Leave other applications' credentials alone.
- For a Keychain account, an inherited environment variable cannot override the saved credential. Require an explicit choice to use a different source. Preserve existing source precedence for legacy configurations.
- Interactive commands may request macOS authorization. If access fails, explain the failure without trying a different source.
- To rotate a Bridge password, use `auth login` to prompt for and verify the replacement before updating the saved item. Keep the previous item if verification fails.

## Logout

For a Keychain-backed account, `auth logout` deletes the CLI-owned item for the effective Bridge username and configured endpoints. This gives logout a concrete effect without a separate suspension flag or `auth forget` command. Account switching keeps saved credentials.

Keep the account configuration, other accounts, externally managed password files and Bridge itself untouched. Subsequent use of that Keychain account requires a new login. Never fall back to another source just because the item is gone.

Show the effective username before logout and require confirmation or an explicit `--yes`. A dry run identifies the target without deleting anything. Status reports credential availability without requesting authorization or claiming that Bridge accepted a login. During setup offer to reuse a matching item, then verify the login before saving settings.
