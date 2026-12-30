package eml

import (
	"flag"
	"fmt"
	"math"
	"regexp"
	"strings"
)

type pattern struct {
	name string
	expr *string
	re   *regexp.Regexp
}

func bindPattern(fs *flag.FlagSet, name, what string) *pattern {
	return &pattern{name: name, expr: fs.String(name, "", "Go regular expression for "+what+" (4096 bytes maximum)")}
}

func validatePatterns(patterns ...*pattern) error {
	for _, p := range patterns {
		if *p.expr == "" {
			continue
		}
		if len(*p.expr) > 4096 {
			return fmt.Errorf("--%s exceeds 4096 bytes", p.name)
		}
		re, err := regexp.Compile(*p.expr)
		if err != nil {
			return fmt.Errorf("invalid --%s regular expression", p.name)
		}
		p.re = re
	}
	return nil
}

func (p *pattern) matches(s string) bool { return p.re == nil || p.re.MatchString(s) }

func conflict(flags ...bool) bool {
	seen := false
	for _, on := range flags {
		if on && seen {
			return true
		}
		seen = seen || on
	}
	return false
}

type textFilter struct {
	prefix, suffix, without *string
	pattern                 *pattern
}

func bindText(fs *flag.FlagSet, key, what string) textFilter {
	return textFilter{fs.String("starts-with", "", what+" prefix"), fs.String("ends-with", "", what+" suffix"), fs.String("without", "", "exclude "+what+" containing this text"), bindPattern(fs, key, what)}
}

func (f textFilter) matcher() func(string) bool {
	prefix, suffix, without := foldKey(*f.prefix), foldKey(*f.suffix), foldKey(*f.without)
	if prefix == "" && suffix == "" && without == "" {
		return f.pattern.matches
	}
	return func(s string) bool {
		if !f.pattern.matches(s) {
			return false
		}
		value := foldKey(s)
		return strings.HasPrefix(value, prefix) && strings.HasSuffix(value, suffix) && (without == "" || !strings.Contains(value, without))
	}
}

// A zero supplied by the user is a real upper bound. Only omission
// means unlimited, even when the lower bound exceeds the input size.
func upperBound(fs *flag.FlagSet, name string, value int) int {
	bound := math.MaxInt
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			bound = value
		}
	})
	return bound
}

var partPath = regexp.MustCompile("^[1-9][0-9]*(?:[.][1-9][0-9]*)*$")
