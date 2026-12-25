package app

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
	"protonmailcli/internal/output"
	"protonmailcli/internal/store"
)

type App struct {
	loadState       func(write bool, operation string, keys ...string) error
	stateWriteError func() error
	checkpoint      func(model.State) error
	Stdout          io.Writer
	Stderr          io.Writer
	Stdin           io.Reader
}

type globalOptions struct {
	mode          output.Mode
	noInput       bool
	profile       string
	dryRun        bool
	showHelp      bool
	showVer       bool
	config        string
	statePath     string
	expectAccount string
}

type cliError struct {
	exit int
	code string
	msg  string
	hint string
}

func (e cliError) Error() string { return e.msg }

var readAllStdinFn = func() ([]byte, error) {
	return io.ReadAll(runtimeStdinReader)
}

var (
	runtimeStdinReader io.Reader = os.Stdin
	runtimeStdout      io.Writer = os.Stdout
	runtimeStderr      io.Writer = os.Stderr
	runtimeStdinIsTTY            = func() bool { return isTTY(os.Stdin) }
)

var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

func Run(args []string, in io.Reader, out io.Writer, errw io.Writer) int {
	a := App{Stdout: out, Stderr: errw, Stdin: in}
	return a.run(args)
}

func bindRuntimeIO(a App) func() {
	prevIn := runtimeStdinReader
	prevOut := runtimeStdout
	prevErr := runtimeStderr
	prevTTY := runtimeStdinIsTTY

	runtimeStdinReader = a.Stdin
	runtimeStdout = a.Stdout
	runtimeStderr = a.Stderr
	runtimeStdinIsTTY = func() bool {
		if f, ok := a.Stdin.(*os.File); ok {
			return isTTY(f)
		}
		return false
	}

	return func() {
		runtimeStdinReader = prevIn
		runtimeStdout = prevOut
		runtimeStderr = prevErr
		runtimeStdinIsTTY = prevTTY
	}
}

func (a App) runCommand(args []string) int {
	restoreIO := bindRuntimeIO(a)
	defer restoreIO()

	start := time.Now()
	requestID := fmt.Sprintf("req_%d", time.Now().UnixNano())
	g, rest, err := parseGlobal(args)
	if err != nil {
		mode := g.mode
		if mode == "" {
			mode = output.ModeHuman
		}
		_ = output.PrintError(a.Stdout, mode, "usage_error", err.Error(), "Use --help for usage", "usage", false, g.profile, requestID, start)
		return 2
	}
	if g.showVer {
		fmt.Fprintf(a.Stdout, "protonmailcli %s (%s) %s\n", Version, Commit, Date)
		return 0
	}
	if g.showHelp || len(rest) == 0 {
		printHelp(a.Stdout)
		return 0
	}

	leaf := leafCommand{args: rest}
	if data, handled, err := leaf.offlineHelp(g); handled {
		if err != nil {
			fmt.Fprintf(a.Stderr, "output: %v\n", err)
			return 1
		}
		if err := output.PrintSuccess(a.Stdout, fallbackMode(g.mode), data, g.profile, requestID, start); err != nil {
			fmt.Fprintf(a.Stderr, "output: %v\n", err)
			return 1
		}
		return 0
	}
	if err := leaf.validateArguments(); err != nil {
		return a.exitWithError(err, fallbackMode(g.mode), g.profile, requestID, start)
	}

	if g.expectAccount != "" {
		switch rest[0] {
		case "draft", "message", "search", "mailbox", "tag":
			if useLocalStateMode() {
				return a.exitWithError(cliError{exit: 2, code: "validation_error", msg: "--expect-account requires Bridge mode"}, fallbackMode(g.mode), g.profile, requestID, start)
			}
		default:
			return a.exitWithError(cliError{exit: 2, code: "usage_error", msg: "--expect-account applies to Bridge draft, message, search, mailbox and tag commands"}, fallbackMode(g.mode), g.profile, requestID, start)
		}
	}

	cfgPath := g.config
	if cfgPath == "" {
		cfgPath = config.DefaultConfigPath()
	}
	if g.statePath == "" {
		g.statePath = config.DefaultStatePath()
	}

	if rest[0] == "completion" {
		if err := cmdCompletion(a.Stdout, rest[1:]); err != nil {
			return a.exitWithError(err, fallbackMode(g.mode), g.profile, requestID, start)
		}
		return 0
	}

	if rest[0] == "setup" {
		if err := a.cmdSetup(rest[1:], g, cfgPath); err != nil {
			return a.exitWithError(err, fallbackMode(g.mode), g.profile, requestID, start)
		}
		_ = output.PrintSuccess(a.Stdout, fallbackMode(g.mode), setupResponse{Configured: !g.dryRun, ConfigPath: cfgPath, DryRun: g.dryRun}, g.profile, requestID, start)
		return 0
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		if os.IsNotExist(err) {
			return a.exitWithError(cliError{exit: 3, code: "config_missing", msg: "configuration not found", hint: "Run protonmailcli setup first"}, fallbackMode(g.mode), g.profile, requestID, start)
		}
		return a.exitWithError(cliError{exit: 3, code: "config_error", msg: "cannot load configuration: " + err.Error(), hint: "Check the configuration file and PMAIL_OUTPUT/PMAIL_TIMEOUT settings"}, fallbackMode(g.mode), g.profile, requestID, start)
	}
	g.config = cfgPath
	if g.profile == "" {
		g.profile = cfg.Profile
	}
	if g.mode == "" {
		g.mode = output.Mode(cfg.Output)
	}
	if g.mode == "" {
		g.mode = output.ModeHuman
	}

	data, err := a.dispatchWithState(rest, g, cfg)
	if err != nil {
		return a.exitWithError(err, g.mode, g.profile, requestID, start, data)
	}
	if g.dryRun {
		fmt.Fprintln(a.Stderr, "dry-run: no changes applied")
	}
	_ = output.PrintSuccess(a.Stdout, g.mode, data, g.profile, requestID, start)
	return normalizeExitCode(data)
}

func (a App) dispatchWithState(rest []string, g globalOptions, cfg config.Config) (any, error) {
	st := store.New(g.statePath)
	var err error
	var state model.State
	var writer *store.Writer
	var writeError error
	a.stateWriteError = func() error { return writeError }
	defer func() {
		if writer != nil {
			writer.Close()
		}
	}()
	a.loadState = func(write bool, operation string, keys ...string) error {
		if write && !g.dryRun {
			writer, err = st.LockWriter()
			if errors.Is(err, store.ErrBusy) {
				return cliError{exit: 6, code: "state_busy", msg: err.Error(), hint: "Retry when the other command finishes"}
			}
			if err != nil {
				writeError = cliError{exit: 1, code: "state_error", msg: err.Error()}
				if store.IsWritePermissionError(err) {
					// Reads, validation, and matching receipts need only a snapshot.
					// A fresh state change still requires the writer capability.
					if saved, readErr := st.Load(); readErr == nil {
						state = saved
						if err := g.checkExpectedAccount(cfg, &state); err != nil {
							return err
						}
						for _, key := range keys {
							if pending := pendingIdempotencyError(&saved, key, operation); pending != nil {
								return pending
							}
						}
						return nil
					}
				}
				return writeError
			}
			st = writer.Store
		}
		state, err = st.Load()
		if err != nil {
			return cliError{exit: 1, code: "state_error", msg: err.Error()}
		}
		return g.checkExpectedAccount(cfg, &state)
	}
	// These remote commands need their parsed receipt keys to select the lock and report recovery.
	remoteReceipts := !useLocalStateMode() && (rest[0] == "message" ||
		(rest[0] == "draft" && len(rest) > 1 && (rest[1] == "create" || rest[1] == "create-many")))
	if !remoteReceipts {
		if err := a.loadState(writesState(rest), ""); err != nil {
			return nil, err
		}
	}

	checkpoint := a.checkpoint
	a.checkpoint = func(saved model.State) error {
		if writeError != nil {
			return writeError
		}
		if checkpoint != nil {
			return checkpoint(saved)
		}
		return st.Save(saved)
	}
	data, changed, err := a.dispatch(rest, g, cfg, &state)
	if err != nil {
		return data, err
	}
	if changed && !g.dryRun {
		if writeError != nil {
			return nil, writeError
		}
		if err := st.Save(state); err != nil {
			return nil, cliError{exit: 1, code: "state_save_failed", msg: err.Error()}
		}
	}
	return data, nil
}

// These commands may save state or checkpoint a remote operation before dispatch completes.
func writesState(rest []string) bool {
	if len(rest) < 2 {
		return false
	}
	switch rest[0] + " " + rest[1] {
	case "auth login", "auth logout",
		"draft create", "draft create-many",
		"message send", "message send-many", "message follow-up",
		"filter create", "filter delete", "filter apply":
		return true
	case "draft update", "draft delete", "tag create", "tag add", "tag remove":
		return useLocalStateMode()
	case "bridge account":
		return len(rest) >= 3 && rest[2] == "use"
	}
	return false
}

func fallbackMode(m output.Mode) output.Mode {
	if m == "" {
		return output.ModeHuman
	}
	return m
}

func normalizeExitCode(data any) int {
	type exitCoder interface {
		ExitCode() int
	}
	if withExit, ok := data.(exitCoder); ok {
		if code := withExit.ExitCode(); code > 0 {
			return code
		}
	}
	m, ok := data.(map[string]any)
	if !ok {
		return 0
	}
	raw, exists := m["_exitCode"]
	if !exists {
		return 0
	}
	delete(m, "_exitCode")
	switch v := raw.(type) {
	case int:
		if v > 0 {
			return v
		}
	case float64:
		if v > 0 {
			return int(v)
		}
	}
	return 0
}

func (a App) exitWithError(err error, mode output.Mode, profile, requestID string, start time.Time, details ...any) int {
	var data any
	if len(details) != 0 {
		data = details[0]
	}
	var ce cliError
	if errors.As(err, &ce) {
		if ce.hint != "" {
			fmt.Fprintln(a.Stderr, ce.hint)
		}
		classified := classifyCLIError(ce.code, ce.exit)
		_ = output.PrintErrorWithData(a.Stdout, mode, ce.code, ce.msg, ce.hint, classified.Category, classified.Retryable, profile, requestID, start, data)
		return ce.exit
	}
	_ = output.PrintErrorWithData(a.Stdout, mode, "runtime_error", err.Error(), "", "runtime", false, profile, requestID, start, data)
	return 1
}

func parseGlobal(args []string) (globalOptions, []string, error) {
	g := globalOptions{}
	i := 0
	for i < len(args) {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			break
		}
		switch a {
		case "--json":
			g.mode = output.ModeJSON
		case "--plain":
			g.mode = output.ModePlain
		case "--no-input":
			g.noInput = true
		case "--dry-run", "-n":
			g.dryRun = true
		case "--help", "-h":
			g.showHelp = true
		case "--version":
			g.showVer = true
		case "--expect-account":
			i++
			if i >= len(args) || strings.TrimSpace(args[i]) == "" {
				return g, nil, fmt.Errorf("--expect-account requires a Bridge username")
			}
			g.expectAccount = args[i]
		case "--profile":
			i++
			if i >= len(args) {
				return g, nil, fmt.Errorf("missing value for --profile")
			}
			g.profile = args[i]
		case "--config":
			i++
			if i >= len(args) {
				return g, nil, fmt.Errorf("missing value for --config")
			}
			g.config = args[i]
		case "--state":
			i++
			if i >= len(args) {
				return g, nil, fmt.Errorf("missing value for --state")
			}
			g.statePath = args[i]
		default:
			return g, nil, fmt.Errorf("unknown global flag: %s", a)
		}
		i++
	}
	return g, args[i:], nil
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, `protonmailcli - Proton Mail Bridge CLI

Usage:
  protonmailcli [global flags] <resource> <action> [args]
  protonmailcli setup [flags]
  protonmailcli doctor
  protonmailcli completion <bash|zsh|fish>

Resources:
  setup
  bridge     account list|use
  auth       login|status|logout
  draft      create|create-many|update|get|list|delete
  message    send|send-many|get|follow-up
  search     messages|drafts
  mailbox    list|resolve
  tag        list|create|add|remove
  filter     list|create|delete|test|apply

Global flags:
  --json --plain --no-input --dry-run --profile <name> --config <path> --state <path>
  --expect-account <username>  Require this Bridge account for mail commands
  -h, --help  --version`)
}

// bufio.Reader can return a whole line before reporting an error from the same read.
type setupInputReader struct {
	reader  io.Reader
	failure error
}

func (r *setupInputReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		r.failure = err
	}
	return n, err
}

func validateSetupPort(protocol string, port int) error {
	if port < 1 || port > 65535 {
		return cliError{exit: 2, code: "validation_error", msg: "Bridge " + protocol + " port must be from 1 to 65535"}
	}
	return nil
}

func (a App) cmdSetup(args []string, g globalOptions, cfgPath string) error {
	fs, opts := newSetupFlags()
	if err := fs.Parse(args); err != nil {
		return cliError{exit: 2, code: "usage_error", msg: err.Error()}
	}
	if opts.interactive && (g.noInput || opts.nonInteractive) {
		return cliError{exit: 2, code: "usage_error", msg: "--interactive conflicts with --no-input and --non-interactive"}
	}
	if err := validateSetupPort("SMTP", opts.smtpPort); err != nil {
		return err
	}
	if err := validateSetupPort("IMAP", opts.imapPort); err != nil {
		return err
	}
	useInteractive := opts.interactive || (!opts.nonInteractive && !g.noInput && runtimeStdinIsTTY())
	cfg := config.Default()
	cfg.Profile = opts.profile
	cfg.Bridge.SMTPPort = opts.smtpPort
	cfg.Bridge.SMTPImplicitTLS = opts.smtpImplicitTLS
	cfg.Bridge.IMAPPort = opts.imapPort
	if useInteractive {
		input := &setupInputReader{reader: a.Stdin}
		r := bufio.NewReader(input)
		prompts := &commandOutput{writer: a.Stderr}
		var askErr error
		ask := func(prompt string, final bool) string {
			if askErr != nil {
				return ""
			}
			if _, err := fmt.Fprint(prompts, prompt); err != nil {
				askErr = fmt.Errorf("write setup prompt: %w", err)
				return ""
			}
			answer, err := r.ReadString('\n')
			if input.failure != nil {
				err = input.failure
			}
			answer = strings.TrimSpace(answer)
			if err != nil && !(final && errors.Is(err, io.EOF) && answer != "") {
				askErr = fmt.Errorf("read setup input: %w", err)
				return ""
			}
			return answer
		}
		if v := ask(fmt.Sprintf("Profile [%s]: ", cfg.Profile), false); v != "" {
			cfg.Profile = v
		}
		if v := ask("Bridge host [127.0.0.1]: ", false); v != "" {
			cfg.Bridge.Host = v
		}
		askPort := func(protocol string, port *int) {
			prompt := fmt.Sprintf("Bridge %s port [%d]", protocol, *port)
			if protocol == "SMTP" {
				mode := "starttls"
				if cfg.Bridge.SMTPImplicitTLS {
					mode = "implicit"
				}
				prompt += fmt.Sprintf(" (optional mode after port: starttls or implicit, default %s)", mode)
			}
			answer := ask(prompt+": ", false)
			if fields := strings.Fields(answer); protocol == "SMTP" && len(fields) == 2 {
				switch strings.ToLower(fields[1]) {
				case "implicit", "starttls":
					cfg.Bridge.SMTPImplicitTLS = strings.EqualFold(fields[1], "implicit")
					answer = fields[0]
				default:
					askErr = cliError{exit: 2, code: "validation_error", msg: "SMTP mode must be starttls or implicit"}
					return
				}
			}
			if answer == "" {
				return
			}
			value, err := strconv.Atoi(answer)
			if err != nil {
				askErr = cliError{exit: 2, code: "validation_error", msg: "Bridge " + protocol + " port must be a decimal integer from 1 to 65535"}
				return
			}
			askErr = validateSetupPort(protocol, value)
			*port = value
		}
		askPort("SMTP", &cfg.Bridge.SMTPPort)
		askPort("IMAP", &cfg.Bridge.IMAPPort)
		if v := ask("Bridge username/email: ", false); v != "" {
			cfg.Bridge.Username = v
		}
		if v := ask("SMTP password file path (optional): ", true); v != "" {
			cfg.Bridge.PasswordFile = v
		}
		if askErr != nil {
			return askErr
		}
	} else {
		cfg.Bridge.Host = opts.host
		cfg.Bridge.Username = opts.username
		cfg.Bridge.PasswordFile = opts.passwordFile
		if cfg.Bridge.Username == "" {
			return cliError{exit: 2, code: "validation_error", msg: "--username is required in non-interactive setup", hint: "Pass --username or use --interactive"}
		}
	}
	if g.dryRun {
		return nil
	}
	return config.Save(cfgPath, cfg)
}

func (a App) dispatch(rest []string, g globalOptions, cfg config.Config, state *model.State) (any, bool, error) {
	resource := rest[0]
	action := ""
	args := []string{}
	if len(rest) > 1 {
		action = rest[1]
		args = rest[2:]
	}

	switch resource {
	case "doctor":
		if action != "" {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: "doctor does not take an action"}
		}
		return cmdDoctor(cfg, state)
	case "auth":
		if action == "" {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: "auth action required"}
		}
		return cmdAuth(action, args, g, cfg, state)
	case "bridge":
		if action == "" {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: "bridge action required"}
		}
		return cmdBridge(action, args, cfg, state)
	case "mailbox":
		if action == "" {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: "mailbox action required"}
		}
		return dispatchMailbox(action, args, g, cfg, state)
	case "draft":
		if action == "" {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: "draft action required"}
		}
		return a.dispatchDraft(action, args, g, cfg, state)
	case "message":
		if action == "" {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: "message action required"}
		}
		return a.dispatchMessage(action, args, g, cfg, state)
	case "search":
		if action == "" {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: "search action required"}
		}
		return dispatchSearch(action, args, g, cfg, state)
	case "tag":
		if action == "" {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: "tag action required"}
		}
		return dispatchTag(action, args, g, cfg, state)
	case "filter":
		if action == "" {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: "filter action required"}
		}
		return cmdFilter(action, args, g, state)
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown resource: " + resource}
	}
}

func dispatchMailbox(action string, args []string, g globalOptions, cfg config.Config, state *model.State) (any, bool, error) {
	if useLocalStateMode() {
		return cmdMailbox(action, args, g, state)
	}
	return cmdMailboxIMAP(action, args, g, cfg, state)
}

func (a App) dispatchDraft(action string, args []string, g globalOptions, cfg config.Config, state *model.State) (any, bool, error) {
	if useLocalStateMode() {
		return cmdDraft(action, args, g, state)
	}
	return a.cmdDraftIMAP(action, args, g, cfg, state)
}

func (a App) dispatchMessage(action string, args []string, g globalOptions, cfg config.Config, state *model.State) (any, bool, error) {
	if useLocalStateMode() {
		return cmdMessage(action, args, g, cfg, state)
	}
	return a.cmdMessageIMAP(action, args, g, cfg, state)
}

func dispatchSearch(action string, args []string, g globalOptions, cfg config.Config, state *model.State) (any, bool, error) {
	if useLocalStateMode() {
		return cmdSearch(action, args, g, state)
	}
	return cmdSearchIMAP(action, args, g, cfg, state)
}

func dispatchTag(action string, args []string, g globalOptions, cfg config.Config, state *model.State) (any, bool, error) {
	if useLocalStateMode() {
		return cmdTag(action, args, g, state)
	}
	return cmdTagIMAP(action, args, g, cfg, state)
}

type sliceFlag []string

func (s *sliceFlag) String() string { return strings.Join(*s, ",") }
func (s *sliceFlag) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func cmdDoctor(cfg config.Config, st *model.State) (any, bool, error) {
	timeout := 3 * time.Second
	certFile := config.Expand(cfg.Bridge.TLSCertFile)
	checks, handshakes, certErr := bridge.CheckTransports(cfg.Bridge.Host, cfg.Bridge.SMTPPort, cfg.Bridge.IMAPPort, timeout, certFile, cfg.Bridge.SMTPImplicitTLS)
	bridgeOK := handshakes[0].OK && handshakes[1].OK
	authDetails, authOK := doctorAuthPrereqs(cfg, st)
	configDetails, configOK := doctorConfigPrereqs(cfg)
	if certErr != nil {
		configOK = false
		configDetails["ok"] = false
		configDetails["tlsCertFileError"] = certErr.Error()
	}
	ok := bridgeOK && authOK && configOK
	data := map[string]any{
		"ok":     ok,
		"checks": checks, // backwards-compatible top-level key
		"summary": map[string]any{
			"bridge":      bridgeOK,
			"authPrereqs": authOK,
			"config":      configOK,
		},
		"doctor": map[string]any{
			"bridge": map[string]any{"ok": bridgeOK, "checks": checks, "tls": handshakes},
			"auth":   authDetails,
			"config": configDetails,
		},
	}
	if !configOK || !authOK {
		hint := "Run setup and auth login, then retry doctor"
		if certErr != nil {
			hint = "Check bridge.tls_cert_file and retry doctor"
		}
		return data, false, cliError{
			exit: 3,
			code: "doctor_prereq_failed",
			msg:  "one or more doctor prerequisites are not satisfied",
			hint: hint,
		}
	}
	if !bridgeOK && checks[0].OK && checks[1].OK {
		return data, false, cliError{exit: 4, code: "bridge_unreachable", msg: "Bridge TLS negotiation failed", hint: "Inspect doctor.bridge.tls for certificate and transport settings"}
	}
	if !bridgeOK {
		return data, false, cliError{exit: 4, code: "bridge_unreachable", msg: "one or more bridge endpoints are unreachable", hint: "Check Proton Mail Bridge is running and ports match setup"}
	}
	return data, false, nil
}

func doctorConfigPrereqs(cfg config.Config) (map[string]any, bool) {
	missing := []string{}
	if strings.TrimSpace(cfg.Bridge.Host) == "" {
		missing = append(missing, "bridge.host")
	}
	if cfg.Bridge.IMAPPort <= 0 {
		missing = append(missing, "bridge.imap_port")
	}
	if cfg.Bridge.SMTPPort <= 0 {
		missing = append(missing, "bridge.smtp_port")
	}
	return map[string]any{
		"ok":      len(missing) == 0,
		"missing": missing,
	}, len(missing) == 0
}

func doctorAuthPrereqs(cfg config.Config, st *model.State) (map[string]any, bool) {
	username := effectiveBridgeUsername(cfg, st)
	passwordFromEnv := strings.TrimSpace(os.Getenv("PMAIL_SMTP_PASSWORD")) != ""
	passwordFile := firstNonEmpty(st.Auth.PasswordFile, cfg.Bridge.PasswordFile)
	passwordFileReadable := false
	if strings.TrimSpace(passwordFile) != "" {
		_, err := readPasswordFile(passwordFile)
		passwordFileReadable = err == nil
	}
	ok := strings.TrimSpace(username) != "" && (passwordFromEnv || passwordFileReadable)
	return map[string]any{
		"ok":                     ok,
		"usernameConfigured":     strings.TrimSpace(username) != "",
		"passwordFromEnv":        passwordFromEnv,
		"passwordFileConfigured": strings.TrimSpace(passwordFile) != "",
		"passwordFileReadable":   passwordFileReadable,
	}, ok
}

func cmdCompletion(w io.Writer, args []string) error {
	if len(args) < 1 {
		return cliError{exit: 2, code: "usage_error", msg: "completion shell required (bash|zsh|fish)"}
	}
	shell := args[0]
	switch shell {
	case "bash":
		_, err := fmt.Fprintln(w, bashCompletion())
		return err
	case "zsh":
		_, err := fmt.Fprintln(w, zshCompletion())
		return err
	case "fish":
		_, err := fmt.Fprintln(w, fishCompletion())
		return err
	default:
		return cliError{exit: 2, code: "usage_error", msg: "unsupported shell: " + shell}
	}
}

func loadBody(body, bodyFile string, stdinBody bool) (string, error) {
	if stdinBody {
		if strings.TrimSpace(body) != "" || strings.TrimSpace(bodyFile) != "" {
			return "", fmt.Errorf("provide only one of --body, --body-file, or --stdin")
		}
		b, err := readAllStdinFn()
		return string(b), err
	}
	if body != "" && bodyFile != "" {
		return "", fmt.Errorf("provide only one of --body, --body-file, or --stdin")
	}
	if body != "" {
		return body, nil
	}
	if bodyFile == "" {
		return "", fmt.Errorf("one of --body, --body-file, or --stdin is required")
	}
	if bodyFile == "-" {
		b, err := readAllStdinFn()
		return string(b), err
	}
	body, _, err := readOpenedBodyFile(bodyFile)
	return body, err
}

func contains(xs []string, x string) bool {
	for _, s := range xs {
		if s == x {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func coalesce(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func isTTY(r *os.File) bool {
	return term.IsTerminal(int(r.Fd()))
}

func bashCompletion() string {
	return `#!/usr/bin/env bash
_protonmailcli_completions() {
  local cur="${COMP_WORDS[COMP_CWORD]}" word i candidates
  local -a path=()
  COMPREPLY=()
  for ((i=1; i<COMP_CWORD; i++)); do
    word="${COMP_WORDS[i]}"
    if [[ ${#path[@]} -gt 0 && "$word" == -* ]]; then return; fi
    case "$word" in
      --profile|--config|--state|--expect-account) ((i++)); [[ $i -lt $COMP_CWORD ]] || return ;;
      --json|--plain|--no-input|--dry-run|-n) ;;
      -*) return ;;
      *) path+=("$word") ;;
    esac
  done
  case "${path[*]}" in
    "") candidates="setup doctor completion bridge auth draft message search mailbox tag filter" ;;
    "bridge") candidates="account" ;;
    "bridge account") candidates="list use" ;;
    "auth") candidates="login status logout" ;;
    "draft") candidates="create create-many update get list delete" ;;
    "message") candidates="send send-many get follow-up" ;;
    "search") candidates="messages drafts" ;;
    "mailbox") candidates="list resolve" ;;
    "tag") candidates="list create add remove" ;;
    "filter") candidates="list create delete test apply" ;;
    "completion") candidates="bash zsh fish" ;;
    *) return ;;
  esac
  COMPREPLY=( $(compgen -W "$candidates" -- "$cur") )
}
complete -F _protonmailcli_completions protonmailcli
`
}

func zshCompletion() string {
	return `#compdef protonmailcli
_arguments "1: :((setup doctor completion bridge auth draft message search mailbox tag filter))"`
}

func fishCompletion() string {
	return `complete -c protonmailcli -f -a "setup doctor completion bridge auth draft message search mailbox tag filter"`
}
