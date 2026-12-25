//go:build !darwin

package app

import (
	"runtime"
	"strings"
)

func pathComparisonKey(string) func(string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower
	}
	return func(path string) string { return path }
}
