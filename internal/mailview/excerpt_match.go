package mailview

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

type lineTest func(bodyLine) bool

var lineMarkers = map[string]lineTest{
	"question":    func(l bodyLine) bool { return strings.Contains(l.raw, "?") },
	"exclamation": func(l bodyLine) bool { return strings.Contains(l.raw, "!") },
	"link": func(l bodyLine) bool {
		s := Fold(l.raw)
		return strings.Contains(s, "http://") || strings.Contains(s, "https://")
	},
	"address":     func(l bodyLine) bool { return strings.Contains(l.raw, "@") },
	"placeholder": func(l bodyLine) bool { return strings.Contains(l.raw, "{{") },
	"todo": func(l bodyLine) bool {
		s := l.trim()
		if item := l.item(); item.kind != "" {
			s = item.text
		}
		return strings.HasPrefix(Fold(s), "todo:")
	},
	"bullet":    func(l bodyLine) bool { k := l.item().kind; return k != "" && k != "numbered" },
	"numbered":  func(l bodyLine) bool { return l.item().kind == "numbered" },
	"unchecked": func(l bodyLine) bool { return l.item().kind == "unchecked" },
	"checked":   func(l bodyLine) bool { return l.item().kind == "checked" },
	"heading": func(l bodyLine) bool {
		s := l.trim()
		rest := strings.TrimLeft(s, "#")
		n := len(s) - len(rest)
		return n >= 1 && n <= 6 && strings.HasPrefix(rest, " ")
	},
	"fence": func(l bodyLine) bool {
		s := l.trim()
		return strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~")
	},
	"signature":       func(l bodyLine) bool { return l.raw == "-- " },
	"after-signature": func(l bodyLine) bool { return l.doc.signature > 0 && l.i >= l.doc.signature },
	"postscript": func(l bodyLine) bool {
		s := Fold(l.trim())
		return strings.HasPrefix(s, "p.s.") || strings.HasPrefix(s, "ps:")
	},
	"quoted":          func(l bodyLine) bool { return l.depth() > 0 },
	"nested":          func(l bodyLine) bool { return l.depth() > 1 },
	"quote-empty":     func(l bodyLine) bool { return l.depth() > 0 && l.clean() == "" },
	"quote-start":     func(l bodyLine) bool { return l.depth() > 0 && !strings.HasPrefix(l.neighbor(-1), ">") },
	"quote-end":       func(l bodyLine) bool { return l.depth() > 0 && !strings.HasPrefix(l.neighbor(1), ">") },
	"blank":           func(l bodyLine) bool { return l.paragraph() == 0 },
	"first":           func(l bodyLine) bool { return l.i == 0 },
	"last":            func(l bodyLine) bool { return l.i+1 == len(l.doc.offsets) },
	"paragraph-start": func(l bodyLine) bool { return l.paragraph() != 0 && (l.i == 0 || l.doc.paragraphs[l.i-1] == 0) },
	"paragraph-end": func(l bodyLine) bool {
		return l.paragraph() != 0 && (l.i+1 == len(l.doc.offsets) || l.doc.paragraphs[l.i+1] == 0)
	},
	"indented":     func(l bodyLine) bool { return l.indent() > 0 },
	"tab":          func(l bodyLine) bool { return strings.Contains(l.raw, "\t") },
	"trailing":     func(l bodyLine) bool { return l.raw != "-- " && l.trailing() > 0 },
	"crlf":         func(l bodyLine) bool { return l.ending == "crlf" },
	"unterminated": func(l bodyLine) bool { return l.ending == "none" },
	"non-ascii":    func(l bodyLine) bool { return nonASCII(l.raw) },
	"number":       func(l bodyLine) bool { return l.digits() > 0 },
	"caps": func(l bodyLine) bool {
		return strings.IndexFunc(l.raw, unicode.IsUpper) >= 0 && strings.IndexFunc(l.raw, unicode.IsLower) < 0
	},
	"label":      func(l bodyLine) bool { k, _ := l.label(); return k != "" },
	"comma-list": func(l bodyLine) bool { return strings.Count(l.raw, ",") >= 2 },
	"parentheses": func(l bodyLine) bool {
		return strings.IndexByte(l.raw, '(') >= 0 && strings.IndexByte(l.raw, '(') < strings.LastIndexByte(l.raw, ')')
	},
	"brackets": func(l bodyLine) bool {
		return strings.IndexByte(l.raw, '[') >= 0 && strings.IndexByte(l.raw, '[') < strings.LastIndexByte(l.raw, ']')
	},
	"repeated":        func(l bodyLine) bool { return l.paragraph() != 0 && l.copies().count > 1 },
	"repeat-copy":     func(l bodyLine) bool { return l.paragraph() != 0 && l.copies().first < l.i+1 },
	"adjacent-repeat": func(l bodyLine) bool { return l.paragraph() != 0 && l.neighbor(-1) == l.raw },
}

const lineValues = "contains exact prefix suffix word regex clean-prefix clean-exact item-prefix at range tail paragraph depth indent min-words max-words min-chars max-chars min-bytes"

func decimalLine(s string) (int, error) {
	n, err := strconv.ParseUint(s, 10, 31)
	if err != nil {
		return 0, fmt.Errorf("expected a nonnegative decimal integer up to 2147483647")
	}
	return int(n), nil
}

func compileLine(spec string) (lineTest, error) {
	k, value, set := strings.Cut(spec, "=")
	if f := lineMarkers[k]; f != nil {
		if set {
			return nil, fmt.Errorf("line marker %q takes no value", k)
		}
		return f, nil
	}
	if value == "" {
		return nil, fmt.Errorf("unknown line marker or missing value for %q", k)
	}
	if !slices.Contains(strings.Fields(lineValues), k) {
		return nil, fmt.Errorf("unknown line condition %q", k)
	}
	v := Fold(value)
	switch k {
	case "contains":
		return func(l bodyLine) bool { return strings.Contains(Fold(l.raw), v) }, nil
	case "exact":
		return func(l bodyLine) bool { return strings.EqualFold(l.raw, value) }, nil
	case "prefix":
		return func(l bodyLine) bool { return strings.HasPrefix(Fold(l.raw), v) }, nil
	case "suffix":
		return func(l bodyLine) bool { return strings.HasSuffix(Fold(l.raw), v) }, nil
	case "word":
		if strings.IndexFunc(value, unicode.IsSpace) >= 0 {
			return nil, fmt.Errorf("word requires one token")
		}
		return func(l bodyLine) bool {
			for s := range strings.FieldsSeq(l.raw) {
				if strings.EqualFold(s, value) {
					return true
				}
			}
			return false
		}, nil
	case "regex":
		re, err := regexp.Compile(value)
		if err != nil {
			return nil, fmt.Errorf("invalid line regex: %w", err)
		}
		return func(l bodyLine) bool { return re.MatchString(l.raw) }, nil
	case "clean-prefix":
		return func(l bodyLine) bool { return strings.HasPrefix(Fold(l.clean()), v) }, nil
	case "clean-exact":
		return func(l bodyLine) bool { return strings.EqualFold(l.clean(), value) }, nil
	case "item-prefix":
		return func(l bodyLine) bool { return strings.HasPrefix(Fold(l.item().text), v) }, nil
	case "range":
		a, b, _ := strings.Cut(value, "-")
		low, e := decimalLine(a)
		high, f := decimalLine(b)
		if e != nil || f != nil || low < 1 || high < low {
			return nil, fmt.Errorf("line range needs positive inclusive bounds, e.g. 2-5")
		}
		return func(l bodyLine) bool { return low <= l.i+1 && l.i+1 <= high }, nil
	}
	n, err := decimalLine(value)
	if err != nil {
		return nil, fmt.Errorf("line %s: %w", k, err)
	}
	if n == 0 && (k == "at" || k == "tail" || k == "paragraph") {
		return nil, fmt.Errorf("line %s requires a positive number", k)
	}
	switch k {
	case "at":
		return func(l bodyLine) bool { return l.i+1 == n }, nil
	case "tail":
		return func(l bodyLine) bool { return len(l.doc.offsets)-l.i <= n }, nil
	case "paragraph":
		return func(l bodyLine) bool { return l.paragraph() == n }, nil
	case "depth":
		return func(l bodyLine) bool { return l.depth() == n }, nil
	case "indent":
		return func(l bodyLine) bool { return l.indent() == n }, nil
	case "min-words":
		return func(l bodyLine) bool { return l.words() >= n }, nil
	case "max-words":
		return func(l bodyLine) bool { return l.words() <= n }, nil
	case "min-chars":
		return func(l bodyLine) bool { return l.chars() >= n }, nil
	case "max-chars":
		return func(l bodyLine) bool { return l.chars() <= n }, nil
	case "min-bytes":
		return func(l bodyLine) bool { return len(l.raw) >= n }, nil
	}
	return nil, fmt.Errorf("unknown line condition %q", k)
}
