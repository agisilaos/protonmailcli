package app

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"protonmailcli/internal/output"
)

func parseFlagSetWithHelp(fs *flag.FlagSet, args []string, g globalOptions, helpName string, stdout io.Writer) (any, bool, error) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return renderFlagHelp(fs, g, helpName, stdout)
		}
		return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
	}
	return nil, false, nil
}

func loadDraftUpdateBody(stdin io.Reader, fs *flag.FlagSet, opts *draftUpdateFlags) (string, error) {
	if flagWasSet(fs, "body") {
		if opts.bodyFile != "" || opts.stdinBody {
			return "", fmt.Errorf("provide only one of --body, --body-file, or --stdin")
		}
		return opts.body, nil
	}
	return loadBody(stdin, opts.body, opts.bodyFile, opts.stdinBody)
}

func renderFlagHelp(fs *flag.FlagSet, g globalOptions, name string, stdout io.Writer) (any, bool, error) {
	usage := usageForFlagSet(fs, name)
	if g.mode == output.ModeJSON || g.mode == output.ModePlain {
		return map[string]any{"help": name, "usage": usage}, true, nil
	}
	if _, err := fmt.Fprintln(stdout, usage); err != nil {
		return nil, true, err
	}
	return nil, true, nil
}

func flagWasSet(fs *flag.FlagSet, name string) bool {
	found := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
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
