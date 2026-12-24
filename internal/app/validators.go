package app

import (
	"fmt"
	"strings"
	"time"
)

func parseRequiredUID(raw, flagName string) (string, error) {
	uid, err := parseUID(raw)
	if err != nil {
		return "", fmt.Errorf("%s required", flagName)
	}
	return uid, nil
}

func parseDateInput(s string) (time.Time, bool, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false, nil
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, true, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true, nil
	}
	return time.Time{}, false, fmt.Errorf("invalid date %q (expected YYYY-MM-DD or RFC3339)", s)
}
