package mailview

import (
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type webLink struct {
	raw, scheme, host, port, authority, origin, base                     string
	path, decoded, filename, directory, stem, extension, query, fragment string
	effective, position, line, column, offset                            int
	quoted                                                               bool
	ip                                                                   netip.Addr
	segments, keys, values                                               []string
	pairs                                                                [][2]string
	repeated, empty                                                      bool
}

var webStart = regexp.MustCompile(`[hH][tT][tT][pP][sS]?://`)

func linkBreak(c rune) bool { return unicode.IsSpace(c) || strings.ContainsRune("<>\"'`", c) }

// Scan the decoded body as text. Never resolve a host or follow a reference.
// Consume each token once, including nested URLs in parameter values.
func scanLinks(body string, visit func(*webLink) bool) {
	position, offset, line := 0, 0, 0
	for text := range strings.SplitSeq(body, "\n") {
		line++
		column := 1
		for start := 0; start < len(text); {
			loc := webStart.FindStringIndex(text[start:])
			if loc == nil {
				break
			}
			i := start + loc[0]
			column += utf8.RuneCountInString(text[start:i])
			end := strings.IndexFunc(text[i:], linkBreak)
			if end < 0 {
				end = len(text) - i
			}
			token := text[i : i+end]
			if i == 0 || linkBoundary(text[:i]) {
				if l := parseWebLink(trimProse(token)); l != nil {
					position++
					l.position, l.line, l.column, l.offset = position, line, column, offset+i
					l.quoted = strings.HasPrefix(text, ">")
					if visit(l) {
						return
					}
				}
			}
			start = i + end
			column += utf8.RuneCountInString(token)
		}
		offset += len(text) + 1
	}
}

func linkBoundary(prefix string) bool {
	c, _ := utf8.DecodeLastRuneInString(prefix)
	return linkBreak(c) || strings.ContainsRune("([{=:*", c)
}

func trimProse(s string) string {
	extra := map[byte]int{}
	for _, pair := range []string{"()", "[]", "{}"} {
		extra[pair[1]] = strings.Count(s, pair[1:]) - strings.Count(s, pair[:1])
	}
	for len(s) > 0 {
		c := s[len(s)-1]
		if c != '.' && c != ',' && extra[c] <= 0 {
			break
		}
		extra[c]--
		s = s[:len(s)-1]
	}
	return s
}

func parseWebLink(raw string) *webLink {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") || strings.ContainsAny(u.Host, "%\\") {
		return nil
	}
	l := &webLink{raw: raw, scheme: u.Scheme, host: strings.ToLower(u.Hostname()), authority: strings.ToLower(u.Host), port: u.Port(), query: u.RawQuery, fragment: u.Fragment, decoded: u.Path}
	l.ip, _ = netip.ParseAddr(l.host)
	if strings.HasPrefix(u.Host, "[") != l.ip.Is6() || (!l.ip.Is6() && strings.ContainsAny(l.host, ":[]")) {
		return nil
	}
	l.origin = l.scheme + "://" + l.authority
	def := l.defaultPort()
	l.effective = def
	if l.port != "" {
		n, err := strconv.ParseUint(l.port, 10, 16)
		if err != nil || n == 0 {
			return nil
		}
		l.effective = int(n)
	}
	l.base, _, _ = strings.Cut(raw, "#")
	l.base, _, _ = strings.Cut(l.base, "?")
	authority, _, _ := strings.Cut(l.base[len(u.Scheme)+3:], "/")
	if authority != u.Host {
		return nil
	}
	l.path = l.base[len(u.Scheme)+3+len(authority):]
	l.segments = []string{}
	for s := range strings.SplitSeq(l.path, "/") {
		if s != "" {
			l.segments = append(l.segments, s)
		}
	}
	split := strings.LastIndexByte(l.path, '/') + 1
	l.directory, l.filename = l.path[:split], l.path[split:]
	l.stem = l.filename
	if dot := strings.LastIndexByte(l.filename, '.'); dot > 0 && dot+1 < len(l.filename) {
		l.stem = l.filename[:dot]
		l.extension = strings.ToLower(l.filename[dot+1:])
	}
	l.keys, l.values, l.pairs = []string{}, []string{}, [][2]string{}
	seen := map[string]bool{}
	for part := range strings.SplitSeq(l.query, "&") {
		if part == "" {
			continue
		}
		k, v, _ := strings.Cut(part, "=")
		key, e := url.QueryUnescape(k)
		value, f := url.QueryUnescape(v)
		if e != nil || f != nil {
			return nil
		}
		if seen[key] {
			l.repeated = true
		} else {
			seen[key] = true
			l.keys = append(l.keys, key)
		}
		l.empty = l.empty || value == ""
		l.values = append(l.values, value)
		l.pairs = append(l.pairs, [2]string{key, value})
	}
	return l
}
func (l *webLink) defaultPort() int {
	if l.scheme == "https" {
		return 443
	}
	return 80
}
func (l *webLink) keyPrefix(v string) bool {
	for _, k := range l.keys {
		if strings.HasPrefix(k, v) {
			return true
		}
	}
	return false
}
func (l *webLink) lastSegment() string {
	if len(l.segments) == 0 {
		return ""
	}
	return l.segments[len(l.segments)-1]
}
