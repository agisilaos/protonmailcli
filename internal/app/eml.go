package app

import (
	"bytes"
	"fmt"
	"strings"
	"time"
	"unicode"

	"protonmailcli/internal/output"
)

func (a App) runEML(cmd *leafCommand, g globalOptions, requestID string, start time.Time) int {
	mode := fallbackMode(g.mode)
	if cmd.eml == nil {
		return a.exitWithError(cliError{exit: 2, code: "usage_error", msg: "choose an action from eml --help"}, mode, g.profile, requestID, start)
	}
	data, err := cmd.eml.Run(a.Stdin)
	if err != nil {
		return a.exitWithError(cliError{exit: 2, code: "validation_error", msg: err.Error()}, mode, g.profile, requestID, start)
	}
	// Keep JSON escapes intact and make direction overrides visible in every mode.
	var buf bytes.Buffer
	err = output.PrintSuccess(&buf, mode, data, g.profile, requestID, start)
	if err == nil {
		_, err = fmt.Fprint(a.Stdout, escapeMailControls(buf.String()))
	}
	if err != nil {
		fmt.Fprintf(a.Stderr, "output: %v\n", err)
		return 1
	}
	return 0
}

func escapeMailControls(s string) string {
	var out strings.Builder
	for _, r := range s {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control)) {
			fmt.Fprintf(&out, "\\u%04x", r)
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}
