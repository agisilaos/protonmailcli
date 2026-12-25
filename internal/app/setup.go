package app

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"protonmailcli/internal/config"
)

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
	useInteractive := opts.interactive || (!opts.nonInteractive && !g.noInput && a.stdinIsTTY())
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
				switch mode := strings.ToLower(fields[1]); mode {
				case "implicit", "starttls":
					cfg.Bridge.SMTPImplicitTLS = mode == "implicit"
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
