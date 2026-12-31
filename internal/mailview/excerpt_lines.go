package mailview

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Index offsets in the decoded body, before stripping CRLF or modifying
// displayed text. A terminal newline does not create another line.
type lineIndex struct {
	body       string
	offsets    []int
	paragraphs []int
	signature  int
	copies     map[string]occurrence
}
type occurrence struct{ first, count int }

func indexBody(body string) *lineIndex {
	n := strings.Count(body, "\n")
	if body != "" && !strings.HasSuffix(body, "\n") {
		n++
	}
	d := &lineIndex{body: body, offsets: make([]int, 0, n), paragraphs: make([]int, 0, n)}
	paragraph := 0
	blank := true
	for start := 0; start < len(body); {
		raw, _, lf := strings.Cut(body[start:], "\n")
		d.offsets = append(d.offsets, start)
		start += len(raw) + 1
		if lf {
			raw = strings.TrimSuffix(raw, "\r")
		}
		if raw == "-- " && d.signature == 0 {
			d.signature = len(d.offsets)
		}
		if strings.TrimSpace(raw) == "" {
			blank = true
			d.paragraphs = append(d.paragraphs, 0)
		} else {
			if blank {
				paragraph++
			}
			blank = false
			d.paragraphs = append(d.paragraphs, paragraph)
		}
	}
	return d
}

type bodyLine struct {
	doc         *lineIndex
	i           int
	raw, ending string
}

func (d *lineIndex) at(i int) bodyLine {
	start := d.offsets[i]
	end := len(d.body)
	if i+1 < len(d.offsets) {
		end = d.offsets[i+1]
	}
	raw := d.body[start:end]
	ending := "none"
	if strings.HasSuffix(raw, "\r\n") {
		ending = "crlf"
		raw = raw[:len(raw)-2]
	} else if strings.HasSuffix(raw, "\n") {
		ending = "lf"
		raw = raw[:len(raw)-1]
	}
	return bodyLine{d, i, raw, ending}
}

func (l bodyLine) copies() occurrence {
	d := l.doc
	if d.copies == nil {
		d.copies = map[string]occurrence{}
		for i := range d.offsets {
			raw := d.at(i).raw
			v := d.copies[raw]
			if v.count == 0 {
				v.first = i + 1
			}
			v.count++
			d.copies[raw] = v
		}
	}
	return d.copies[l.raw]
}

func (l bodyLine) trim() string   { return strings.TrimSpace(l.raw) }
func (l bodyLine) depth() int     { return len(l.raw) - len(strings.TrimLeft(l.raw, ">")) }
func (l bodyLine) clean() string  { return strings.TrimSpace(l.raw[l.depth():]) }
func (l bodyLine) indent() int    { return len(l.raw) - len(strings.TrimLeft(l.raw, " \t")) }
func (l bodyLine) trailing() int  { return len(l.raw) - len(strings.TrimRight(l.raw, " \t")) }
func (l bodyLine) paragraph() int { return l.doc.paragraphs[l.i] }
func (l bodyLine) chars() int     { return utf8.RuneCountInString(l.raw) }
func (l bodyLine) words() int     { return wordCount(l.raw) }
func (l bodyLine) neighbor(delta int) string {
	j := l.i + delta
	if j < 0 || j >= len(l.doc.offsets) {
		return ""
	}
	return l.doc.at(j).raw
}

type listItem struct{ kind, marker, text string }

func (l bodyLine) item() listItem {
	s := l.trim()
	if len(s) > 2 && strings.ContainsAny(s[:1], "-+*") && s[1] == ' ' {
		marker, rest := s[:1], strings.TrimSpace(s[2:])
		if len(rest) >= 3 && (len(rest) == 3 || rest[3] == ' ') {
			kind := ""
			switch rest[:3] {
			case "[ ]":
				kind = "unchecked"
			case "[X]", "[x]":
				kind = "checked"
			}
			if kind != "" {
				return listItem{kind, marker + " " + rest[:3], strings.TrimSpace(rest[3:])}
			}
		}
		return listItem{"bullet", marker, rest}
	}
	digits := len(s) - len(strings.TrimLeft(s, "0123456789"))
	if digits > 0 && strings.HasPrefix(s[digits:], ". ") {
		return listItem{"numbered", s[:digits+1], strings.TrimSpace(s[digits+2:])}
	}
	return listItem{}
}

func (l bodyLine) label() (string, string) {
	name, value, ok := strings.Cut(l.trim(), ":")
	if !ok || name == "" || !strings.HasPrefix(value, " ") {
		return "", ""
	}
	for _, c := range name {
		if !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '-' && c != '_' {
			return "", ""
		}
	}
	return name, strings.TrimSpace(value)
}

func (l bodyLine) token(last bool) string {
	var result string
	for token := range strings.FieldsSeq(l.raw) {
		result = token
		if !last {
			break
		}
	}
	return result
}

func (l bodyLine) digits() int {
	n := 0
	for _, c := range l.raw {
		if unicode.IsDigit(c) {
			n++
		}
	}
	return n
}

var excerptFields = map[string]func(bodyLine) any{
	"number":     func(l bodyLine) any { return l.i + 1 },
	"text":       func(l bodyLine) any { return l.raw },
	"trimmed":    func(l bodyLine) any { return l.trim() },
	"clean":      func(l bodyLine) any { return l.clean() },
	"compact":    func(l bodyLine) any { return strings.Join(strings.Fields(l.raw), " ") },
	"item":       func(l bodyLine) any { return l.item().text },
	"marker":     func(l bodyLine) any { return l.item().marker },
	"label":      func(l bodyLine) any { k, _ := l.label(); return k },
	"value":      func(l bodyLine) any { _, v := l.label(); return v },
	"first-word": func(l bodyLine) any { return l.token(false) },
	"last-word":  func(l bodyLine) any { return l.token(true) },
	"words":      func(l bodyLine) any { return l.words() },
	"characters": func(l bodyLine) any { return l.chars() },
	"bytes":      func(l bodyLine) any { return len(l.raw) },
	"offset":     func(l bodyLine) any { return l.doc.offsets[l.i] },
	"ending":     func(l bodyLine) any { return l.ending },
	"paragraph":  func(l bodyLine) any { return l.paragraph() },
	"depth":      func(l bodyLine) any { return l.depth() },
	"indent":     func(l bodyLine) any { return l.indent() },
	"trailing":   func(l bodyLine) any { return l.trailing() },
	"questions":  func(l bodyLine) any { return strings.Count(l.raw, "?") },
	"digits":     func(l bodyLine) any { return l.digits() },
	"longest-word": func(l bodyLine) any {
		n := 0
		for s := range strings.FieldsSeq(l.raw) {
			n = max(n, utf8.RuneCountInString(s))
		}
		return n
	},
	"occurrences":  func(l bodyLine) any { return l.copies().count },
	"first-number": func(l bodyLine) any { return l.copies().first },
}
