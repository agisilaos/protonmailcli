package app

import (
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/term"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
	"protonmailcli/internal/output"
)

type App struct {
	loadState       func(write bool, operation string, keys ...string) error
	stateWriteError func() error
	checkpoint      func(model.State) error
	Stdout          io.Writer
	Stderr          io.Writer
	Stdin           io.Reader
}

var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

func Run(args []string, in io.Reader, out io.Writer, errw io.Writer) int {
	a := App{Stdout: out, Stderr: errw, Stdin: in}
	return a.run(args)
}

func (a App) runCommand(args []string) int {
	start := time.Now()
	requestID := fmt.Sprintf("req_%d", time.Now().UnixNano())
	g, rest, err := parseGlobal(args)
	if err != nil {
		_ = output.PrintError(a.Stdout, fallbackMode(g.mode), "usage_error", err.Error(), "Use --help for usage", "usage", false, g.profile, requestID, start)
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
	if data, handled, err := leaf.offlineHelp(g, a.Stdout); handled {
		if err == nil {
			err = output.PrintSuccess(a.Stdout, fallbackMode(g.mode), data, g.profile, requestID, start)
		}
		if err != nil {
			fmt.Fprintf(a.Stderr, "output: %v\n", err)
			return 1
		}
		return 0
	}
	if err := leaf.validateArguments(); err != nil {
		return a.exitWithError(err, fallbackMode(g.mode), g.profile, requestID, start)
	}

	local := useLocalStateMode()
	if err := g.validateAccountScope(rest[0], local); err != nil {
		return a.exitWithError(err, fallbackMode(g.mode), g.profile, requestID, start)
	}

	if rest[0] == "completion" {
		if err := cmdCompletion(a.Stdout, rest[1:]); err != nil {
			return a.exitWithError(err, fallbackMode(g.mode), g.profile, requestID, start)
		}
		return 0
	}

	return a.runConfigured(rest, g, local, requestID, start)
}

func (a App) runConfigured(rest []string, g globalOptions, local bool, requestID string, start time.Time) int {
	if g.config == "" {
		g.config = config.DefaultConfigPath()
	}
	if g.statePath == "" {
		g.statePath = config.DefaultStatePath()
	}
	if rest[0] == "setup" {
		if err := a.cmdSetup(rest[1:], g, g.config); err != nil {
			return a.exitWithError(err, fallbackMode(g.mode), g.profile, requestID, start)
		}
		_ = output.PrintSuccess(a.Stdout, fallbackMode(g.mode), setupResponse{Configured: !g.dryRun, ConfigPath: g.config, DryRun: g.dryRun}, g.profile, requestID, start)
		return 0
	}

	cfg, err := g.loadConfig()
	if err != nil {
		return a.exitWithError(err, fallbackMode(g.mode), g.profile, requestID, start)
	}
	route := commandRoute{resource: rest[0], local: local}
	if len(rest) > 1 {
		route.action, route.args = rest[1], rest[2:]
	}
	data, err := a.dispatchWithState(route, g, cfg)
	if err != nil {
		return a.exitWithError(err, g.mode, g.profile, requestID, start, data)
	}
	if g.dryRun {
		fmt.Fprintln(a.Stderr, "dry-run: no changes applied")
	}
	_ = output.PrintSuccess(a.Stdout, g.mode, data, g.profile, requestID, start)
	return normalizeExitCode(data)
}

func (a App) stdinIsTTY() bool {
	f, ok := a.Stdin.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}
