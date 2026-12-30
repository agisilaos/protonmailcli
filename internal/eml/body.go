package eml

import (
	"flag"
	"fmt"
	"strings"
	"unicode/utf8"
)

func body(fs *flag.FlagSet) (action, func() error) {
	lineOpts := bindLines(fs)
	partID := fs.String("part", "", "exact body leaf path, compatible with --format")
	format := fs.String("format", "auto", "auto (plain first), plain or html source")
	chars := fs.Int("chars", 0, "maximum Unicode characters, zero for all")
	head := fs.Int("head", 0, "first N lines")
	tail := fs.Int("tail", 0, "last N lines")
	quotes := fs.Bool("no-quotes", false, "omit lines starting with >")
	sig := fs.Bool("no-signature", false, "stop at the standard -- signature line")
	search := fs.String("contains", "", "keep matching lines")
	quote := fs.Bool("quote", false, "prefix each line with >")
	stats := fs.Bool("stats", false, "count lines, words and characters only")
	return func(m *message) (report, error) {
			matches := substring(*search)
			var selected *part
			for i, p := range m.parts {
				if p.Kind != "body" || *partID != "" && p.ID != *partID || *format != "auto" && p.Type != "text/"+*format {
					continue
				}
				if selected == nil || p.Type == "text/plain" {
					selected = &m.parts[i]
				}
				if p.Type == "text/plain" {
					break
				}
			}
			if selected == nil {
				return nil, fmt.Errorf("no matching message body")
			}
			s, err := textOf(*selected)
			if err != nil {
				return nil, err
			}
			if s != "" && extendedLines(fs) {
				s, err = lineOpts.render(s, matches, *quotes, *sig, *quote, *head, *tail)
				if err != nil {
					return nil, err
				}
			} else if s != "" && (*quotes || *sig || *search != "" || *head > 0 || *tail > 0 || *quote) {
				var b strings.Builder
				lines := 0
				for line := range strings.SplitSeq(strings.TrimSuffix(s, "\n"), "\n") {
					if *sig && line == "-- " {
						break
					}
					if *quotes && strings.HasPrefix(strings.TrimSpace(line), ">") || !matches(line) {
						continue
					}
					if lines > 0 {
						b.WriteByte('\n')
					}
					if *quote {
						b.WriteString("> ")
					}
					b.WriteString(line)
					lines++
					if lines == *head {
						break
					}
				}
				s = b.String()
				for lines > *tail && *tail > 0 {
					_, s, _ = strings.Cut(s, "\n")
					lines--
				}
			}
			if *chars > 0 {
				n := 0
				for i := range s {
					if n == *chars {
						s = s[:i]
						break
					}
					n++
				}
			}
			out := report{"part": selected.ID, "type": selected.Type, "charset": selected.Charset}
			if *stats {
				lines := strings.Count(s, "\n")
				if s != "" && !strings.HasSuffix(s, "\n") {
					lines++
				}
				words := 0
				for range strings.FieldsSeq(s) {
					words++
				}
				out["lines"] = lines
				out["words"] = words
				out["characters"] = utf8.RuneCountInString(s)
			} else {
				out["text"] = s
			}
			return out, nil
		}, func() error {
			if *format == "" || !choice(*format, "auto plain html") || *head < 0 || *tail < 0 || *chars < 0 || *head > 0 && *tail > 0 {
				return fmt.Errorf("invalid body format or preview range")
			}
			if *partID != "" && !partPath.MatchString(*partID) {
				return fmt.Errorf("invalid body part path")
			}
			return lineOpts.validate(fs, *quotes, *sig)
		}
}
