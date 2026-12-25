package app

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/output"
	"protonmailcli/internal/store"
)

// Keep follow-up commands on the same configuration and state files.
func (g globalOptions) setupCLI() string {
	cmd := "protonmailcli"
	if g.config != "" && g.config != config.DefaultConfigPath() {
		cmd += " --config " + shellQuoteArgument(g.config)
	}
	if g.statePath != "" && g.statePath != config.DefaultStatePath() {
		cmd += " --state " + shellQuoteArgument(g.statePath)
	}
	return cmd
}

func (g globalOptions) setupHint() string {
	if g.noInput || g.mode == output.ModeJSON || g.mode == output.ModePlain {
		return "Run " + g.setupCLI() + " --no-input setup --username user@example.invalid --smtp-password-file /path/to/bridge-password with your Bridge details."
	}
	return "Run " + g.setupCLI() + " setup --interactive using the mailbox details in Proton Mail Bridge."
}

func missingConfiguration(g globalOptions, doctor bool, path string) (cliError, any) {
	issue := cliError{exit: 3, code: "config_missing", msg: "configuration not found", hint: g.setupHint()}
	if fallbackMode(g.mode) == output.ModeHuman {
		issue.msg += fmt.Sprintf(" at %q", path)
	}
	if !doctor {
		return issue, nil
	}

	// No configured endpoint or account yet. Never read credentials or state here.
	checks, reachable := checkBridgePorts(config.Default().Bridge)
	if !reachable {
		issue.hint = "Start Proton Mail Bridge or check its port settings. " + issue.hint
	}
	if fallbackMode(g.mode) == output.ModeHuman {
		issue.msg += "\nDefault local ports (TCP only, no login)"
		for _, check := range checks {
			status := "unreachable"
			if check.OK {
				status = "reachable"
			}
			issue.msg += fmt.Sprintf("\n  %-4s  %-16s  %s", strings.ToUpper(check.Name), check.Addr, status)
		}
		return issue, nil
	}
	return issue, map[string]any{"ok": false, "configPath": path, "checks": checks, "usingDefaults": true}
}

func checkBridgePorts(b config.Bridge) ([]bridge.HealthStatus, bool) {
	const timeout = 3 * time.Second
	smtp := bridge.CheckTCP(b.Host, b.SMTPPort, timeout, "smtp")
	imap := bridge.CheckTCP(b.Host, b.IMAPPort, timeout, "imap")
	return []bridge.HealthStatus{smtp, imap}, smtp.OK && imap.OK
}

func (a App) printSetupSummary(g globalOptions, path string, cfg config.Config) {
	if !g.dryRun {
		if cfg.Bridge.CredentialStore == "keychain" {
			fmt.Fprintf(a.Stdout, "Verified IMAP login for %q using macOS Keychain.\n", cfg.Bridge.Username)
		}
		fmt.Fprintf(a.Stdout, "Saved configuration to %q.\nCheck Bridge ports and credential settings with %s doctor.\n", path, g.setupCLI())
		return
	}
	fmt.Fprintf(a.Stdout, "Preview only. No configuration written to %q.\n", path)
	b := cfg.Bridge
	fmt.Fprintf(a.Stdout, "  Profile        %q\n  Bridge host    %q\n  Ports          IMAP %d, SMTP %d\n", cfg.Profile, b.Host, b.IMAPPort, b.SMTPPort)
	if b.Username == "" {
		fmt.Fprintln(a.Stdout, "  Username       not set")
	} else {
		fmt.Fprintf(a.Stdout, "  Username       %q\n", b.Username)
	}
	if b.CredentialStore == "keychain" {
		fmt.Fprintln(a.Stdout, "  Credentials    macOS Keychain (unchecked)")
		return
	}
	file := "not set"
	if b.PasswordFile != "" {
		file = "path supplied (unchecked)"
	}
	fmt.Fprintln(a.Stdout, "  Password file ", file)
}

// Setup can wait for answers while another process changes the credential
// store. Coordinate writers by configuration path, independent of --state.
func lockConfiguration(path string) (*store.ConfigurationLock, error) {
	return configurationWriter(path, false)
}

func configurationWriter(path string, stateOnly bool) (*store.ConfigurationLock, error) {
	// Coordinate by pathname without treating the TOML file as replaceable JSON state.
	lockBase := config.Expand(path) + ".credentials"
	writer, err := store.LockConfiguration(config.Expand(path))
	// A shared configuration can have a private lock from before it was
	// shared. Only file auth may fall back to revalidation without a lock.
	if stateOnly && store.IsWritePermissionError(err) {
		if info, statErr := os.Lstat(lockBase + ".lock"); os.IsNotExist(statErr) || statErr == nil && info.Mode().IsRegular() {
			return nil, nil
		}
	}
	if errors.Is(err, store.ErrBusy) {
		return nil, cliError{exit: 6, code: "state_busy", msg: "another command is updating this configuration"}
	}
	if err != nil {
		return nil, cliError{exit: 3, code: "config_error", msg: "cannot lock configuration", hint: "Check the configuration path and directory permissions."}
	}
	return writer, nil
}

type configurationSnapshot struct {
	existing map[string]os.FileInfo
	missing  []string
	ancestor string
	parent   os.FileInfo
	info     os.FileInfo
	content  []byte
}

func readConfigurationSnapshot(path string) (configurationSnapshot, error) {
	path = config.Expand(path)
	dir, _ := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	var missing []string
	parent, statErr := os.Stat(dir)
	for os.IsNotExist(statErr) {
		component := dir
		for len(component) > len(filepath.VolumeName(dir)) && os.IsPathSeparator(component[len(component)-1]) {
			component = component[:len(component)-1]
		}
		missing = append(missing, component)
		next, _ := filepath.Split(component)
		if next == "" {
			next = "."
		}
		if next == dir {
			break
		}
		dir = next
		parent, statErr = os.Stat(dir)
	}
	if statErr != nil {
		return configurationSnapshot{}, statErr
	}
	// Once a missing directory has been created, ".." may expose a
	// pre-existing alias. Snapshot each reachable component independently.
	existing := map[string]os.FileInfo{}
	candidate, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return configurationSnapshot{}, err
	}
	for i := len(missing) - 1; i >= 0; i-- {
		candidate = filepath.Join(candidate, filepath.Base(missing[i]))
		missing[i] = candidate
		if real, e := filepath.EvalSymlinks(candidate); e == nil {
			entry, e := os.Stat(real)
			if e != nil {
				return configurationSnapshot{}, e
			}
			existing[candidate] = entry
			candidate = real
		}
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return configurationSnapshot{existing: existing, missing: missing, ancestor: dir, parent: parent}, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return configurationSnapshot{}, cliError{exit: 3, code: "config_error", msg: "setup requires a regular configuration file"}
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return configurationSnapshot{}, cliError{exit: 3, code: "config_error", msg: "cannot read existing configuration"}
	}
	return configurationSnapshot{existing, missing, dir, parent, info, content}, nil
}

func configurationChanged() error {
	return cliError{exit: 6, code: "config_changed", msg: "configuration changed during this command", hint: "Review the current settings and retry."}
}
func (s configurationSnapshot) check(path string) error {
	for i := len(s.missing) - 1; i >= 0; i-- {
		if prior := s.existing[s.missing[i]]; prior != nil {
			current, err := os.Stat(s.missing[i])
			if err != nil || !os.SameFile(prior, current) {
				return configurationChanged()
			}
			continue
		}
		info, err := os.Lstat(s.missing[i])
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.IsDir() {
			return configurationChanged()
		}
	}
	now, err := readConfigurationSnapshot(path)
	if err != nil {
		return configurationChanged()
	}
	if current, err := os.Stat(s.ancestor); err != nil || !os.SameFile(s.parent, current) {
		return configurationChanged()
	}
	if (s.info == nil) != (now.info == nil) || s.info != nil && !config.SameFileAccess(s.info, now.info) || !bytes.Equal(s.content, now.content) {
		return configurationChanged()
	}
	return nil
}

func (s configurationSnapshot) checkFileAuth(source, path string, lock *store.ConfigurationLock) error {
	if err := s.check(path); err != nil {
		return err
	}
	current, err := filepath.EvalSymlinks(config.Expand(source))
	if err != nil || current != path || lock != nil && !lock.Valid() {
		return configurationChanged()
	}
	return nil
}

// Keep each directory required during provisioning, even when a later
// ".." backs out of it. Resolve existing symlinks before joining the rest.
type setupDestination struct {
	physical string
	file     string
	dirs     []string
}

func prospectiveDestination(path string) setupDestination {
	parent, name := filepath.Split(path)
	if parent == "" {
		parent = "."
	}
	var missing []string
	for {
		if resolved, err := filepath.EvalSymlinks(parent); err == nil {
			if absolute, err := filepath.Abs(resolved); err == nil {
				key := pathComparisonKey(absolute)
				result := setupDestination{}
				for i := len(missing) - 1; i >= 0; i-- {
					absolute = filepath.Join(absolute, missing[i])
					// A parent traversal can return to an existing tree. Resolve
					// aliases there before processing the next component.
					if real, err := filepath.EvalSymlinks(absolute); err == nil {
						absolute = real
						key = pathComparisonKey(real)
					}
					result.dirs = append(result.dirs, key(absolute))
				}
				result.physical = filepath.Join(absolute, name)
				result.file = key(result.physical)
				return result
			}
		}
		clean := parent
		for len(clean) > len(filepath.VolumeName(parent)) && os.IsPathSeparator(clean[len(clean)-1]) {
			clean = clean[:len(clean)-1]
		}
		next, part := filepath.Split(clean)
		if part == "" || parent == next || parent == "." {
			return setupDestination{file: filepath.Clean(path), physical: path}
		}
		if next == "" {
			next = "."
		}
		missing = append(missing, part)
		parent = next
	}
}

func setupPathsOverlap(configPath, statePath string) bool {
	configPath = config.Expand(configPath)
	if configPath == statePath {
		return true
	}
	cfgDest, stateDest := prospectiveDestination(configPath), prospectiveDestination(statePath)
	for _, c := range []string{cfgDest.file, cfgDest.file + ".credentials.lock"} {
		for _, s := range []string{stateDest.file, stateDest.file + ".lock"} {
			if c == s || strings.HasPrefix(c, s+string(os.PathSeparator)) || strings.HasPrefix(s, c+string(os.PathSeparator)) ||
				slices.Contains(cfgDest.dirs, s) || slices.Contains(stateDest.dirs, c) {
				return true
			}
		}
	}
	for _, c := range []string{cfgDest.physical, cfgDest.physical + ".credentials.lock"} {
		cfg, err := os.Stat(c)
		if err != nil {
			continue
		}
		for _, s := range []string{stateDest.physical, stateDest.physical + ".lock"} {
			if state, err := os.Stat(s); err == nil && os.SameFile(cfg, state) {
				return true
			}
		}
	}
	cfgDir, cfgName := filepath.Split(configPath)
	stateDir, stateName := filepath.Split(statePath)
	if cfgDir == "" {
		cfgDir = "."
	}
	if stateDir == "" {
		stateDir = "."
	}
	left, lerr := os.Stat(cfgDir)
	right, rerr := os.Stat(stateDir)
	if lerr != nil || rerr != nil || !os.SameFile(left, right) {
		return false
	}
	// The lock files exist before setup writes anything. Probe their names
	// without creating temporary files in previews or assuming a volume type.
	same := func(a, b string) bool {
		if a == b {
			return true
		}
		for _, suffix := range []string{"", ".lock", ".credentials.lock"} {
			x, ex := os.Stat(cfgDir + string(os.PathSeparator) + a + suffix)
			y, ey := os.Stat(stateDir + string(os.PathSeparator) + b + suffix)
			if ex == nil && ey == nil && os.SameFile(x, y) {
				return true
			}
		}
		return false
	}
	return same(cfgName, stateName) || same(cfgName, stateName+".lock") ||
		same(cfgName+".credentials.lock", stateName) || same(cfgName+".credentials.lock", stateName+".lock")
}
