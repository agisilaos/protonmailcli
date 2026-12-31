package mailview

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var linkFields = map[string]func(*webLink) any{
	"position":       func(l *webLink) any { return l.position },
	"line":           func(l *webLink) any { return l.line },
	"column":         func(l *webLink) any { return l.column },
	"offset":         func(l *webLink) any { return l.offset },
	"length":         func(l *webLink) any { return len(l.raw) },
	"scheme":         func(l *webLink) any { return l.scheme },
	"host":           func(l *webLink) any { return l.host },
	"port":           func(l *webLink) any { return l.port },
	"effective-port": func(l *webLink) any { return l.effective },
	"authority":      func(l *webLink) any { return l.authority },
	"origin":         func(l *webLink) any { return l.origin },
	"path":           func(l *webLink) any { return l.path },
	"decoded-path":   func(l *webLink) any { return l.decoded },
	"depth":          func(l *webLink) any { return len(l.segments) },
	"segments":       func(l *webLink) any { return l.segments },
	"filename":       func(l *webLink) any { return l.filename },
	"stem":           func(l *webLink) any { return l.stem },
	"extension":      func(l *webLink) any { return l.extension },
	"query":          func(l *webLink) any { return l.query },
	"keys":           func(l *webLink) any { return sortedKeys(l.keys) },
	"values":         func(l *webLink) any { return l.values },
	"pairs":          func(l *webLink) any { return l.pairs },
	"query-count":    func(l *webLink) any { return len(l.pairs) },
	"fragment":       func(l *webLink) any { return l.fragment },
	"url":            func(l *webLink) any { return l.raw },
	"base":           func(l *webLink) any { return l.base },
	"directory":      func(l *webLink) any { return l.directory },
	"first-segment":  func(l *webLink) any { return first(l.segments) },
	"last-segment":   func(l *webLink) any { return l.lastSegment() },
	"quoted":         func(l *webLink) any { return l.quoted },
}

type linkTest func(*webLink) bool

var linkMarkers = map[string]linkTest{
	"https":         func(l *webLink) bool { return l.scheme == "https" },
	"http":          func(l *webLink) bool { return l.scheme == "http" },
	"ip":            func(l *webLink) bool { return l.ip.IsValid() },
	"ipv4":          func(l *webLink) bool { return l.ip.Is4() },
	"ipv6":          func(l *webLink) bool { return l.ip.Is6() },
	"explicit-port": func(l *webLink) bool { return l.port != "" },
	"custom-port":   func(l *webLink) bool { return l.effective != l.defaultPort() },
	"root":          func(l *webLink) bool { return l.path == "" || l.path == "/" },
	"directory":     func(l *webLink) bool { return len(l.path) > 1 && strings.HasSuffix(l.path, "/") },
	"extension":     func(l *webLink) bool { return l.extension != "" },
	"query":         func(l *webLink) bool { return l.query != "" },
	"fragment":      func(l *webLink) bool { return l.fragment != "" },
	"campaign":      func(l *webLink) bool { return l.keyPrefix("utm_") },
	"quoted":        func(l *webLink) bool { return l.quoted },
	"escaped-path":  func(l *webLink) bool { return strings.Contains(l.path, "%") },
	"escaped-query": func(l *webLink) bool { return strings.Contains(l.query, "%") },
	"repeated-key":  func(l *webLink) bool { return l.repeated },
	"empty-value":   func(l *webLink) bool { return l.empty },
	"multi-key":     func(l *webLink) bool { return len(l.keys) > 1 },
	"no-port":       func(l *webLink) bool { return l.port == "" },
}

const linkValues = "host domain host-prefix port path path-prefix path-contains extension-is filename query-key query-value fragment-is line min-depth min-length max-length regex segment key-prefix origin path-suffix host-contains max-depth min-params max-params after-line before-line stem first-segment param"

func compileLink(spec string) (linkTest, error) {
	k, v, set := strings.Cut(spec, "=")
	if f := linkMarkers[k]; f != nil {
		if set {
			return nil, fmt.Errorf("link marker %q takes no value", k)
		}
		return f, nil
	}
	if v == "" || !slices.Contains(strings.Fields(linkValues), k) {
		return nil, fmt.Errorf("unknown link condition or missing value for %q", k)
	}
	var n int
	switch k {
	case "port", "line", "min-depth", "max-depth", "min-length", "max-length", "min-params", "max-params", "before-line", "after-line":
		var err error
		n, err = decimalLine(v)
		if err != nil {
			return nil, fmt.Errorf("link %s: %w", k, err)
		}
	}
	folded := Fold(strings.ToLower(v))
	switch k {
	case "regex":
		re, err := regexp.Compile(v)
		if err != nil {
			return nil, fmt.Errorf("invalid link regex: %w", err)
		}
		return func(l *webLink) bool { return re.MatchString(l.raw) }, nil
	case "param":
		key, value, ok := strings.Cut(v, "=")
		if !ok || key == "" {
			return nil, fmt.Errorf("param requires name=value")
		}
		return func(l *webLink) bool { return slices.Contains(l.pairs, [2]string{key, value}) }, nil
	case "host":
		return func(l *webLink) bool { return Fold(l.host) == folded }, nil
	case "domain":
		return func(l *webLink) bool {
			return Fold(l.host) == folded || (!l.ip.IsValid() && strings.HasSuffix(Fold(l.host), "."+folded))
		}, nil
	case "host-prefix":
		return func(l *webLink) bool { return strings.HasPrefix(Fold(l.host), folded) }, nil
	case "port":
		if n == 0 || n > 65535 {
			return nil, fmt.Errorf("port must be 1 to 65535")
		}
		return func(l *webLink) bool { return l.effective == n }, nil
	case "path":
		return func(l *webLink) bool { return l.path == v }, nil
	case "path-prefix":
		return func(l *webLink) bool { return strings.HasPrefix(l.path, v) }, nil
	case "path-contains":
		return func(l *webLink) bool { return strings.Contains(l.path, v) }, nil
	case "extension-is":
		return func(l *webLink) bool { return Fold(l.extension) == folded }, nil
	case "filename":
		return func(l *webLink) bool { return l.filename == v }, nil
	case "query-key":
		return func(l *webLink) bool { return slices.Contains(l.keys, v) }, nil
	case "query-value":
		return func(l *webLink) bool { return slices.Contains(l.values, v) }, nil
	case "fragment-is":
		return func(l *webLink) bool { return l.fragment == v }, nil
	case "line":
		if n == 0 {
			return nil, fmt.Errorf("link line must be positive")
		}
		return func(l *webLink) bool { return l.line == n }, nil
	case "min-depth":
		return func(l *webLink) bool { return len(l.segments) >= n }, nil
	case "min-length":
		return func(l *webLink) bool { return len(l.raw) >= n }, nil
	case "max-length":
		return func(l *webLink) bool { return len(l.raw) <= n }, nil
	case "segment":
		return func(l *webLink) bool { return slices.Contains(l.segments, v) }, nil
	case "key-prefix":
		return func(l *webLink) bool { return l.keyPrefix(v) }, nil
	case "origin":
		return func(l *webLink) bool { return Fold(l.origin) == folded }, nil
	case "path-suffix":
		return func(l *webLink) bool { return strings.HasSuffix(l.path, v) }, nil
	case "host-contains":
		return func(l *webLink) bool { return strings.Contains(Fold(l.host), folded) }, nil
	case "max-depth":
		return func(l *webLink) bool { return len(l.segments) <= n }, nil
	case "min-params":
		return func(l *webLink) bool { return len(l.pairs) >= n }, nil
	case "max-params":
		return func(l *webLink) bool { return len(l.pairs) <= n }, nil
	case "after-line":
		if n == 0 {
			return nil, fmt.Errorf("link line must be positive")
		}
		return func(l *webLink) bool { return l.line > n }, nil
	case "before-line":
		if n == 0 {
			return nil, fmt.Errorf("link line must be positive")
		}
		return func(l *webLink) bool { return l.line < n }, nil
	case "stem":
		return func(l *webLink) bool { return l.stem == v }, nil
	case "first-segment":
		return func(l *webLink) bool { return first(l.segments) == v }, nil
	}
	return nil, fmt.Errorf("unknown link condition %q", k)
}

func sortedKeys(keys []string) []string {
	out := slices.Clone(keys)
	slices.Sort(out)
	return out
}
