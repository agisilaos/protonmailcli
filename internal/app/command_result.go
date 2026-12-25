package app

import (
	"errors"
	"fmt"
	"time"

	"protonmailcli/internal/output"
)

type cliError struct {
	exit int
	code string
	msg  string
	hint string
}

func (e cliError) Error() string { return e.msg }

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
