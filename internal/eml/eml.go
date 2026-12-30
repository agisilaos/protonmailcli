// Package eml inspects a single saved message without account or transport access.
package eml

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"mime"
	"net/mail"
	"net/textproto"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/ianaindex"
	"golang.org/x/text/encoding/unicode"
)

type report = map[string]any
type message struct {
	h          mail.Header
	unfolded   []string
	folded     []bool
	body       io.Reader
	order      []string
	parts      []part
	contentIDs []contentRef
}
type action func(*message) (report, error)
type Options struct {
	flags    *flag.FlagSet
	file     string
	stdin    bool
	run      action
	validate func() error
	mime     bool
}

const Actions = "headers contacts thread lists parts body extract check"

func Bind(fs *flag.FlagSet, name string) *Options {
	o := &Options{flags: fs}
	switch name {
	case "headers":
		o.run, o.validate = headers(fs)
	case "contacts":
		o.run, o.validate = contacts(fs)
	case "thread":
		o.run, o.validate = thread(fs)
	case "lists":
		o.run, o.validate = lists(fs)
	case "parts":
		o.run, o.validate = parts(fs)
		o.mime = true
	case "body":
		o.run, o.validate = body(fs)
		o.mime = true
	case "extract":
		o.run, o.validate = extract(fs)
		o.mime = true
	case "check":
		o.run, o.validate = check(fs)
		o.mime = true
	default:
		return nil
	}
	fs.StringVar(&o.file, "file", "", "read a regular .eml file (16 MiB maximum)")
	fs.BoolVar(&o.stdin, "stdin", false, "read one message from stdin (16 MiB maximum)")
	return o
}

type onceFlag struct {
	flag.Value
	seen bool
}

func (v *onceFlag) Set(value string) error {
	if v.seen {
		return fmt.Errorf("repeated option")
	}
	v.seen = true
	return v.Value.Set(value)
}
func (v *onceFlag) IsBoolFlag() bool {
	b, ok := v.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

// Restore the original values for help rendering and post-parse validation.
func (o *Options) Parse(args []string) error {
	o.flags.VisitAll(func(f *flag.Flag) { f.Value = &onceFlag{Value: f.Value} })
	defer o.flags.VisitAll(func(f *flag.Flag) { f.Value = f.Value.(*onceFlag).Value })
	return o.flags.Parse(args)
}

const maxBytes = 16 << 20

func (o *Options) Run(in io.Reader) (report, error) {
	var blank string
	o.flags.Visit(func(f *flag.Flag) {
		if f.Value.String() == "" {
			blank = f.Name
		}
	})
	if blank != "" {
		return nil, fmt.Errorf("--%s cannot be empty", blank)
	}
	if o.stdin == (o.file != "") {
		return nil, fmt.Errorf("choose exactly one of --file or --stdin")
	}
	if o.validate != nil {
		if err := o.validate(); err != nil {
			return nil, err
		}
	}
	if !o.stdin {
		info, err := os.Stat(o.file)
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("--file requires a readable regular file")
		}
		f, err := os.Open(o.file)
		if err != nil {
			return nil, fmt.Errorf("cannot open message")
		}
		defer f.Close()
		in = f
	}
	if in == nil {
		return nil, fmt.Errorf("no message input")
	}
	raw, err := io.ReadAll(io.LimitReader(in, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("cannot read message")
	}
	if len(raw) > maxBytes {
		return nil, fmt.Errorf("message exceeds 16 MiB")
	}
	start := bytes.Index(raw, []byte("\n\n"))
	if cr := bytes.Index(raw, []byte("\n\r\n")); cr >= 0 && (start < 0 || cr < start) {
		start = cr
	}
	if start > 0 && raw[start-1] == '\r' {
		start--
	}
	if start < 1 || start > 1<<20 {
		return nil, fmt.Errorf("expected headers up to 1 MiB followed by a blank line")
	}
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil || len(msg.Header) == 0 {
		return nil, fmt.Errorf("invalid message headers")
	}
	// net/mail collapses continuation whitespace. Reconstruct the validated
	// fields with only the line break removed, preserving quoted local parts.
	m := &message{h: make(mail.Header), body: msg.Body}
	var unfolded strings.Builder
	finish := func() {
		if len(m.order) > 0 {
			key := m.order[len(m.order)-1]
			m.unfolded = append(m.unfolded, unfolded.String())
			m.h[key] = append(m.h[key], strings.Trim(unfolded.String(), " \t"))
			unfolded.Reset()
		}
	}
	for line := range strings.SplitSeq(string(raw[:start]), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if len(m.order) == 0 {
				return nil, fmt.Errorf("unexpected header continuation")
			}
			m.folded[len(m.order)-1] = true
			unfolded.WriteString(line)
			continue
		}
		finish()
		name, value, found := strings.Cut(line, ":")
		unfolded.WriteString(strings.TrimLeft(value, " \t"))
		if !found || !validField(name) {
			return nil, fmt.Errorf("invalid header name")
		}
		m.order = append(m.order, canonicalField(name))
		m.folded = append(m.folded, false)
		if len(m.order) > 4096 {
			return nil, fmt.Errorf("too many headers")
		}
	}
	finish()
	if o.mime {
		if err := m.walk(textproto.MIMEHeader(m.h), m.body, "", 0, false); err != nil {
			return nil, err
		}
	}
	return o.run(m)
}

// Apply the MIME capitalization convention to the wider set of RFC 5322 field names.
func canonicalField(name string) string {
	b := []byte(strings.ToLower(name))
	for i, c := range b {
		if (i == 0 || b[i-1] == '-') && c >= 'a' && c <= 'z' {
			b[i] -= 'a' - 'A'
		}
	}
	return string(b)
}
func validField(name string) bool {
	return name != "" && strings.IndexFunc(name, func(r rune) bool { return r < 33 || r > 126 || r == ':' }) < 0
}
func charsetReader(charset string, in io.Reader) (io.Reader, error) {
	enc, err := ianaindex.MIME.Encoding(charset)
	if err != nil || enc == nil {
		return nil, fmt.Errorf("unsupported charset")
	}
	return enc.NewDecoder().Reader(in), nil
}

var decoder = mime.WordDecoder{CharsetReader: charsetReader}

func decode(s string) string {
	v, err := decoder.DecodeHeader(s)
	if err != nil {
		return s
	}
	return v
}
func textOf(p part) (string, error) {
	value, err := decodeText(p)
	return strings.ReplaceAll(value, "\r\n", "\n"), err
}
func decodeText(p part) (string, error) {
	b := p.data
	switch strings.ToLower(p.Charset) {
	case "", "utf-8", "utf8":
		if !utf8.Valid(b) {
			return "", fmt.Errorf("invalid UTF-8 text")
		}
	case "us-ascii", "ascii":
		for _, c := range b {
			if c >= 128 {
				return "", fmt.Errorf("invalid ASCII text")
			}
		}
	default:
		r, err := charsetReader(p.Charset, bytes.NewReader(b))
		if err != nil {
			return "", err
		}
		b, err = io.ReadAll(io.LimitReader(r, 3*maxBytes+1))
		if err != nil || len(b) > 3*maxBytes {
			return "", fmt.Errorf("cannot decode text")
		}
		if bytes.Contains(b, []byte(string(utf8.RuneError))) {
			enc, err := ianaindex.MIME.Encoding(p.Charset)
			if err != nil || enc == nil {
				return "", fmt.Errorf("unknown charset")
			}
			if name, _ := ianaindex.MIME.Name(enc); strings.EqualFold(name, "UTF-16") {
				switch {
				case bytes.HasPrefix(p.data, []byte{0xff, 0xfe}):
					enc = unicode.UTF16(unicode.LittleEndian, unicode.UseBOM)
				case !bytes.HasPrefix(p.data, []byte{0xfe, 0xff}):
					enc = unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM)
				}
			}
			encoded, err := enc.NewEncoder().Bytes(b)
			if err != nil || !bytes.Equal(encoded, p.data) {
				return "", fmt.Errorf("invalid bytes for charset")
			}
		}
	}
	return string(b), nil
}
func substring(term string) func(string) bool {
	needle := foldKey(term)
	return func(value string) bool { return needle == "" || strings.Contains(foldKey(value), needle) }
}
func choice(value, choices string) bool {
	return value == "" || (!strings.Contains(value, " ") && strings.Contains(" "+choices+" ", " "+value+" "))
}
