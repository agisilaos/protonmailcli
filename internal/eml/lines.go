package eml

import (
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const lineLimit = 100000

type lineOptions struct {
	text                                                                                           textFilter
	onlyQuotes, noBlank, afterSignature, trim, collapse, unquote, number, reverse, unique, longest bool
	from, to, minimum, maximum, skip                                                               int
}

func bindLines(fs *flag.FlagSet) *lineOptions {
	o := &lineOptions{text: bindText(fs, "regex", "line")}
	fs.BoolVar(&o.onlyQuotes, "only-quotes", false, "only quoted lines")
	fs.BoolVar(&o.noBlank, "no-blank", false, "omit whitespace-only lines")
	fs.BoolVar(&o.afterSignature, "after-signature", false, "only lines after the standard signature separator")
	fs.BoolVar(&o.trim, "trim-lines", false, "trim whitespace on each line")
	fs.BoolVar(&o.collapse, "collapse-space", false, "join words with single spaces")
	fs.BoolVar(&o.unquote, "unquote", false, "strip one leading quote marker")
	fs.BoolVar(&o.number, "number", false, "prefix original line numbers")
	fs.BoolVar(&o.reverse, "reverse", false, "reverse selected lines before paging")
	fs.BoolVar(&o.unique, "unique", false, "keep first occurrence of transformed lines")
	fs.BoolVar(&o.longest, "longest", false, "only the first longest transformed line")
	fs.IntVar(&o.from, "from-line", 1, "first source line (one-based)")
	fs.IntVar(&o.to, "to-line", 0, "last source line (inclusive)")
	fs.IntVar(&o.minimum, "min-length", 0, "minimum original line length in characters")
	fs.IntVar(&o.maximum, "max-length", 0, "maximum original line length in characters")
	fs.IntVar(&o.skip, "skip", 0, "skip this many matches before head or tail")
	return o
}

func extendedLines(fs *flag.FlagSet) bool {
	enabled := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "stdin", "file", "format", "part", "chars", "head", "tail", "no-quotes", "no-signature", "contains", "quote", "stats":
		default:
			if v, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !v.IsBoolFlag() || f.Value.String() == "true" {
				enabled = true
			}
		}
	})
	return enabled
}

func (o *lineOptions) validate(fs *flag.FlagSet, noQuotes, noSignature bool) error {
	o.to = upperBound(fs, "to-line", o.to)
	o.maximum = upperBound(fs, "max-length", o.maximum)
	if o.skip < 0 || o.from < 1 || o.to < o.from || o.minimum < 0 || o.maximum < o.minimum {
		return fmt.Errorf("invalid body line range")
	}
	if o.onlyQuotes && noQuotes || o.afterSignature && noSignature {
		return fmt.Errorf("conflicting body selections")
	}
	return validatePatterns(o.text.pattern)
}

type bodyLine struct {
	number int
	text   string
}

func (o *lineOptions) transform(line string) string {
	if o.unquote {
		trimmed := strings.TrimLeftFunc(line, unicode.IsSpace)
		if strings.HasPrefix(trimmed, ">") {
			line = strings.TrimPrefix(trimmed[1:], " ")
		}
	}
	if o.collapse {
		var b strings.Builder
		for word := range strings.FieldsSeq(line) {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(word)
		}
		return b.String()
	}
	if o.trim {
		return strings.TrimSpace(line)
	}
	return line
}

func (o *lineOptions) render(s string, matches func(string) bool, noQuotes, noSignature, quote bool, head, tail int) (string, error) {
	textMatches := o.text.matcher()
	var rows []bodyLine
	seen := map[string]bool{}
	signature := false
	n := 0
	longest := -1
	for line := range strings.SplitSeq(strings.TrimSuffix(s, "\n"), "\n") {
		n++
		if n > o.to {
			break
		}
		if line == "-- " && !signature {
			if noSignature {
				break
			}
			signature = true
			if o.afterSignature {
				continue
			}
		}
		if n < o.from || o.afterSignature && !signature {
			continue
		}
		trimmed := strings.TrimSpace(line)
		quoted := strings.HasPrefix(trimmed, ">")
		if noQuotes && quoted || o.onlyQuotes && !quoted || o.noBlank && trimmed == "" {
			continue
		}
		size := utf8.RuneCountInString(line)
		if size < o.minimum || size > o.maximum || !matches(line) || !textMatches(line) {
			continue
		}
		line = o.transform(line)
		if o.longest {
			length := utf8.RuneCountInString(line)
			if length <= longest {
				continue
			}
			longest = length
			rows = rows[:0]
		} else if o.unique {
			if seen[line] {
				continue
			}
			seen[line] = true
		}
		if len(rows) >= lineLimit {
			return "", fmt.Errorf("more than %d matching body lines, narrow the range", lineLimit)
		}
		rows = append(rows, bodyLine{n, line})
	}
	if o.reverse {
		slices.Reverse(rows)
	}
	rows = rows[min(o.skip, len(rows)):]
	if head > 0 {
		rows = rows[:min(head, len(rows))]
	}
	if tail > 0 && tail < len(rows) {
		rows = rows[len(rows)-tail:]
	}
	var b strings.Builder
	for i, row := range rows {
		if i > 0 {
			b.WriteByte('\n')
		}
		if quote {
			b.WriteString("> ")
		}
		if o.number {
			b.WriteString(strconv.Itoa(row.number))
			b.WriteString(": ")
		}
		b.WriteString(row.text)
	}
	return b.String(), nil
}
