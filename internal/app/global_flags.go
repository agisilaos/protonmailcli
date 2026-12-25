package app

import (
	"fmt"
	"os"
	"strings"

	"protonmailcli/internal/config"
	"protonmailcli/internal/output"
	"protonmailcli/internal/store"
)

type globalOptions struct {
	authWriter    *store.Writer
	publication   *authPublication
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
		case "--profile", "--config", "--state":
			i++
			if i >= len(args) {
				return g, nil, fmt.Errorf("missing value for %s", a)
			}
			switch a {
			case "--profile":
				g.profile = args[i]
			case "--config":
				g.config = args[i]
			case "--state":
				g.statePath = args[i]
			}
		default:
			return g, nil, fmt.Errorf("unknown global flag: %s", a)
		}
		i++
	}
	return g, args[i:], nil
}

func (g globalOptions) validateAccountScope(rest []string, local bool) error {
	if g.expectAccount == "" {
		return nil
	}
	switch {
	case rest[0] == "auth" && len(rest) > 1 && (rest[1] == "logout" || rest[1] == "migrate"),
		rest[0] == "draft" || rest[0] == "message" || rest[0] == "search" || rest[0] == "mailbox" || rest[0] == "tag":
		if local {
			return cliError{exit: 2, code: "validation_error", msg: "--expect-account requires Bridge mode"}
		}
		return nil
	default:
		return cliError{exit: 2, code: "usage_error", msg: "--expect-account applies to Bridge mail commands, auth logout and auth migrate"}
	}
}

func (g *globalOptions) loadConfig() (config.Config, error) {
	cfg, err := config.Load(g.config)
	if os.IsNotExist(err) {
		return cfg, cliError{exit: 3, code: "config_missing", msg: "configuration not found", hint: "Run protonmailcli setup first"}
	}
	if err != nil {
		return cfg, cliError{exit: 3, code: "config_error", msg: "cannot load configuration: " + err.Error(), hint: "Check the configuration file and PMAIL_OUTPUT/PMAIL_TIMEOUT settings"}
	}
	if g.profile == "" {
		g.profile = cfg.Profile
	}
	if g.mode == "" {
		g.mode = fallbackMode(output.Mode(cfg.Output))
	}
	return cfg, nil
}
