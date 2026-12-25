package app

import (
	"golang.org/x/sys/unix"
	"golang.org/x/text/unicode/norm"
	"strings"
)

func pathComparisonKey(dir string) func(string) string {
	const pcCaseSensitive = 11 // Darwin sys/unistd.h, _PC_CASE_SENSITIVE
	sensitive, err := unix.Pathconf(dir, pcCaseSensitive)
	return func(path string) string {
		if err == nil && sensitive == 0 {
			path = strings.ToLower(path)
		}
		return norm.NFD.String(path)
	}
}
