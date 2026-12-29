package eml

import (
	"flag"
	"fmt"
	"net/mail"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type token struct {
	start int
	value string
}

func angleValues(s string) []string {
	values := []string{}
	for _, t := range outerTokens(s, false) {
		values = append(values, strings.ReplaceAll(strings.ReplaceAll(t.value, " ", ""), "\t", ""))
	}
	return values
}

var replyPrefix = regexp.MustCompile("(?i)^(?:(?:re|fw|fwd):[[:space:]]*)+")

const atom = "[A-Za-z0-9!#$%&'*+/=?^_`{|}~-]+"
const dotAtom = atom + "(?:\\." + atom + ")*"

var quotedLocal = regexp.MustCompile("^\"(?:[^\"\\\\]|\\\\.)*\"[ \\t]*@")

const idDomain = "(?:" + dotAtom + "|\\[[\\x21-\\x5a\\x5e-\\x7e]*\\])"

var messageID = regexp.MustCompile("^" + dotAtom + "@" + idDomain + "$")
var quotedPart = regexp.MustCompile("^\"(?:[^\"\\\\]|\\\\.)*\"")
var domainEnd = regexp.MustCompile("^" + idDomain)

func quotedIDEnd(s string, i int, ends []int) int {
	local := quotedPart.FindString(s[i:])
	if local == "" {
		return 0
	}
	at := skipListSpace(s, i+len(local), ends)
	if at == len(s) || s[at] != '@' {
		return 0
	}
	domain := skipListSpace(s, at+1, ends)
	if tail := domainEnd.FindString(s[domain:]); tail != "" {
		end := skipListSpace(s, domain+len(tail), ends)
		if end < len(s) && s[end] == '>' {
			// A malformed reference can end before a comment that
			// contains a quote. Never skip across that comment boundary.
			if pos := strings.IndexByte(local, '>'); pos >= 0 {
				for j := i + pos + 1; j < i+len(local); j++ {
					if s[j] == '(' && ends[j] > end {
						if !inLaterIdentifier(s, end+1, ends[j], ends) {
							return 0
						}
						break
					}
				}
			}
			return end + 1
		}
	}
	return 0
}

// A parenthesis inside a later quoted local part or domain literal is data, not
// the end of a comment from a previous identifier.
var referenceLocal = regexp.MustCompile("^" + dotAtom)

func inLaterIdentifier(s string, start, close int, ends []int) bool {
	for j := start; j < close; j++ {
		if s[j] != '<' {
			continue
		}
		k := skipListSpace(s, j+1, ends)
		if k >= close {
			continue
		}
		local := quotedPart.FindString(s[k:])
		if local == "" {
			local = referenceLocal.FindString(s[k:])
		}
		if local == "" {
			continue
		}
		at := skipListSpace(s, k+len(local), ends)
		if at >= len(s) || s[at] != '@' {
			continue
		}
		domain := skipListSpace(s, at+1, ends)
		tail := domainEnd.FindString(s[domain:])
		if tail == "" {
			continue
		}
		end := skipListSpace(s, domain+len(tail), ends)
		if end < len(s) && s[end] == '>' && (close < k+len(local) || domain <= close && close < domain+len(tail)) {
			return true
		}
	}
	return false
}

// Only complete outer tokens participate in threading. A domain literal
// can contain angle brackets and quotes that are not delimiters.
func ids(value string) []string {
	out := []string{}
	for _, t := range outerTokens(value, true) {
		if messageID.MatchString(t.value) {
			out = append(out, t.value)
		}
	}
	return out
}

// Recognize complete URLs only at an actual target opener, outside
// comments and quotes. Punctuation inside the URL is literal.
func listTargetLength(s string) int {
	n := strings.IndexAny(s, "<>\\\"\r\n")
	if n <= 0 || s[n] != '>' {
		return 0
	}
	raw := strings.ReplaceAll(strings.ReplaceAll(s[:n], " ", ""), "\t", "")
	u, err := parseListURL(raw)
	if err != nil {
		return 0
	}
	valid := (u.Scheme == "http" || u.Scheme == "https") && validWebTarget(u)
	if u.Scheme == "mailto" {
		_, _, valid = mailTarget(u)
	}
	if valid {
		return n
	}
	return 0
}

// Index balanced pairs once so malformed list entries can be skipped
// without rescanning the rest of the field at each potential separator.
func commentEnds(s string) []int {
	if !strings.Contains(s, "(") {
		return nil
	}
	ends := make([]int, len(s))
	stack := []int{}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '(':
			stack = append(stack, i)
		case ')':
			if len(stack) > 0 {
				j := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				ends[j] = i
			}
		}
	}
	return ends
}

func skipListSpace(s string, next int, ends []int) int {
	for next < len(s) {
		if s[next] == ' ' || s[next] == '\t' {
			next++
			continue
		}
		if s[next] == '(' && ends[next] > 0 {
			next = ends[next] + 1
			continue
		}
		break
	}
	return next
}

// Quote recovery is ambiguous when a description ends in a comma.
// Prefer balanced descriptions. Only abandon an earlier unmatched opener
// if the remaining field contains a complete pair. Compute suffix parity
// once so a long field with many descriptions stays linear.
func oddQuotes(s string, ends []int) []bool {
	odd := make([]bool, len(s)+1)
	// Keep distinct suffix states for text inside and outside quotes.
	// Inside a description only backslash and a closing quote matter.
	inside, following := true, true
	for i := len(s) - 1; i >= 0; i-- {
		odd[i] = odd[i+1]
		current := inside
		switch s[i] {
		case '\\':
			current = following
		case '"':
			odd[i], current = inside, odd[i+1]
		case '(':
			if ends[i] > 0 {
				odd[i] = odd[ends[i]+1]
			}
		case '<':
			if n := listTargetLength(s[i+1:]); n > 0 {
				odd[i] = odd[i+n+2]
			}
		}
		inside, following = current, inside
	}
	return odd
}

func hasClosingQuote(s string, start int, ends []int, odd []bool) bool {
	afterEntry, separator := false, false
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
			continue
		case '"':
			if !separator || !odd[i+1] {
				return true
			}
			// Only recover if this is itself a complete description.
			// A later unfinished entry cannot invalidate a closed one.
			desc := quotedPart.FindString(s[i:])
			if desc == "" {
				return true
			}
			// A separator before both quotes places the second
			// quote at the start of a different list entry.
			if strings.HasSuffix(strings.TrimRight(desc[1:len(desc)-1], " \t"), ",") {
				return true
			}
			next := skipListSpace(s, i+len(desc), ends)
			return next < len(s) && s[next] != ',' && s[next] != '<'
		case ' ', '\t':
			continue
		case '(':
			if afterEntry && ends[i] > 0 && !endsInsideTarget(s, i, ends[i]) {
				// Only the first unescaped quote can end the current
				// description. Later comments can have quotes of their own.
				for j := i + 1; j < ends[i]; j++ {
					if s[j] == '\\' {
						j++
						continue
					}
					if s[j] == '"' {
						k := skipListSpace(s, j+1, ends)
						if k == len(s) || s[k] == ',' || s[k] == '<' {
							return true
						}
						break
					}
				}
				i = ends[i]
				continue
			}
		}
		separator = s[i] == ','
		afterEntry = separator || s[i] == '>'
	}
	return false
}

// A parenthesis in a malformed entry cannot be closed by URL data
// inside a subsequent well-formed target.
func endsInsideTarget(s string, start, end int) bool {
	span := s[start:end]
	last := strings.LastIndexAny(span, "<>")
	if last < 0 || span[last] != '<' {
		return false
	}
	pos := start + last + 1
	return pos+listTargetLength(s[pos:]) > end
}

func outerTokens(clean string, allowLiteral bool) []token {
	out := []token{}
	depth, start, comment := 0, 0, 0
	afterComma := false

	ends := commentEnds(clean)
	var odd []bool
	if !allowLiteral {

		if strings.Contains(clean, "\x22") {
			odd = oddQuotes(clean, ends)
		}
	}
	quoted, escaped, literal := false, false, false
	for i := 0; i < len(clean); i++ {
		c := clean[i]
		if literal {
			if c == ']' {
				literal = false
			}
			continue
		}
		if escaped {
			escaped = false
			continue
		}
		// Consume comments in the same pass so an unterminated comment
		// never erases a complete target and URL punctuation stays literal.
		if comment > 0 {
			switch c {
			case '\\':
				escaped = true
			case '(':
				comment++
			case ')':
				comment--
			}
			continue
		}
		// A balanced comment in a malformed target may contain angle
		// brackets of its own. Preserve literal parentheses in complete URLs.
		if !quoted && c == '(' {
			if depth == 0 || allowLiteral {
				comment = 1
				continue
			}
			if ends[i] > 0 && !endsInsideTarget(clean, i, ends[i]) {
				i = ends[i]
				continue
			}
		}
		if quoted && c == '\\' {
			escaped = true
			continue
		}
		if !quoted && c == '"' && afterComma && !allowLiteral {
			depth = 0
			afterComma = false
		}
		if !allowLiteral && depth > 0 && c == '"' && hasClosingQuote(clean, i+1, ends, odd) {
			if desc := quotedPart.FindString(clean[i:]); desc != "" {
				i += len(desc) - 1
				continue
			}
		}
		if c == '"' && depth == 0 {
			if !quoted && !allowLiteral && !hasClosingQuote(clean, i+1, ends, odd) {
				// Discard the malformed entry up to the next list separator.
				comma := strings.IndexByte(clean[i+1:], ',')
				if comma < 0 {
					break
				}
				i += comma
				continue
			}
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		if allowLiteral && c == '[' && depth > 0 && clean[i-1] == '@' {
			// RFC 5322 dtext excludes whitespace, '[' and backslash.
			for j := i + 1; j < len(clean); j++ {
				b := clean[j]
				if b == ']' {
					literal = j+1 < len(clean) && clean[j+1] == '>'
					break
				}
				if b < 33 || b > 126 || b == '[' || b == '\\' {
					break
				}
			}
			continue
		}
		if afterComma && (c == ' ' || c == '\t') {
			continue
		}
		recoverEntry := afterComma
		afterComma = !allowLiteral && c == ','
		switch c {
		case '<':
			// A comma and optional comments before a new opener separate
			// list entries even if the previous URL lacks a closing bracket.
			if recoverEntry {
				depth = 0
			}
			if depth == 0 {
				start = i + 1
				if allowLiteral {
					// Unsupported quoted local parts are opaque, including
					// leading comments and folding whitespace.
					if end := quotedIDEnd(clean, skipListSpace(clean, start, ends), ends); end > 0 {
						i = end - 1
						continue
					}
				} else {
					if n := listTargetLength(clean[start:]); n > 0 {
						i += n
					}
				}
			}
			depth++
		case '>':
			if depth == 0 {
				continue
			}
			depth--
			if depth == 0 && (i+1 == len(clean) || clean[i+1] != '>') && i > start && (allowLiteral || !strings.ContainsAny(clean[start:i], "<>\\\"\r\n")) {
				out = append(out, token{start - 1, clean[start:i]})
			}
		}
	}
	return out
}

var mailZones = map[string]string{"UT": "+0000", "UTC": "+0000", "GMT": "+0000", "EST": "-0500", "EDT": "-0400", "CST": "-0600", "CDT": "-0500", "MST": "-0700", "MDT": "-0600", "PST": "-0800", "PDT": "-0700"}

var dateShape = regexp.MustCompile("(?i)^(?:(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun), ?)?[0-9]{1,2} [a-z]{3} (?:[0-9]{2}|[0-9]{4}) [0-9]{2}:[0-9]{2}(?::[0-9]{2})? [+-][0-9]{4}$")
var mailOffset = regexp.MustCompile("^[+-][0-9]{4}$")

// Resolve obsolete mail zones without depending on the machine's time zone.
func mailDate(raw string) (time.Time, error) {
	fields := strings.Fields(withoutComments(raw))
	if len(fields) < 5 {
		return time.Time{}, fmt.Errorf("invalid mail date")
	}
	{
		zone := strings.ToUpper(fields[len(fields)-1])
		if replacement, ok := mailZones[zone]; ok {
			fields[len(fields)-1] = replacement
		} else if !mailOffset.MatchString(zone) || zone[1:3] > "23" || zone[3:] > "59" {
			return time.Time{}, fmt.Errorf("unsupported mail zone")
		}
	}
	normalized := strings.Join(fields, " ")
	if !dateShape.MatchString(normalized) {
		return time.Time{}, fmt.Errorf("invalid mail date")
	}
	year := len(fields) - 3
	if len(fields[year]) == 2 {
		prefix := "19"
		if fields[year] < "50" {
			prefix = "20"
		}
		fields[year] = prefix + fields[year]
	}
	value := strings.Join(fields, " ")
	if weekday, rest, found := strings.Cut(value, ","); found {
		value = weekday + ", " + strings.TrimSpace(rest)
	}
	return mail.ParseDate(value)
}

func thread(fs *flag.FlagSet) (action, func() error) {
	id := fs.String("id", "", "test for a message ID in this chain")
	var key string
	validate := func() error {
		key = *id
		if key == "" {
			return nil
		}
		if strings.HasPrefix(key, "<") && strings.HasSuffix(key, ">") {
			key = key[1 : len(key)-1]
		}
		if !messageID.MatchString(key) {
			return fmt.Errorf("invalid message ID selector")
		}
		return nil
	}
	return func(m *message) (report, error) {
		topic := replyPrefix.ReplaceAllString(strings.TrimSpace(decode(m.h.Get("Subject"))), "")
		current := ""
		if list := ids(m.h.Get("Message-ID")); len(list) > 0 {
			current = list[0]
		}
		refs := []string{}
		parent := ""
		for _, field := range []string{"References", "In-Reply-To"} {
			for _, value := range m.h[field] {
				list := ids(value)
				if field == "In-Reply-To" && len(list) > 0 {
					parent = list[len(list)-1]
				}
				refs = append(refs, list...)
			}
		}
		if parent == "" && len(refs) > 0 {
			parent = refs[len(refs)-1]
		}
		seen := map[string]bool{}
		chain := []string{}
		for _, v := range refs {
			if !seen[v] && v != current {
				chain = append(chain, v)
			}
			seen[v] = true
		}
		ancestors := len(chain)
		if current != "" {
			chain = append(chain, current)
		}
		root := ""
		if len(chain) > 0 {
			root = chain[0]
		}
		out := report{"topic": topic, "replySubject": strings.TrimSpace("Re: " + topic), "id": current, "parent": parent, "root": root, "selfReference": seen[current], "ancestors": ancestors, "replyReferences": chain}
		if key != "" {
			out["matches"] = current == key || seen[key]
		}
		if date, err := mailDate(m.h.Get("Date")); err == nil {
			out["sentUTC"] = date.UTC().Format(time.RFC3339)
			out["unix"] = date.Unix()
		}
		return out, nil
	}, validate
}

const listActions = "unsubscribe subscribe help archive post owner"

func validRecipients(value string) bool {
	if strings.ContainsAny(value, "\r\n\x00") {
		return false
	}
	quoted, escaped := false, false
	start := 0
	for i := 0; i <= len(value); i++ {
		if i == len(value) || (!quoted && value[i] == ',') {
			item := value[start:i]
			if addr, err := mail.ParseAddress(item); err != nil || addr.Name != "" || mailbox(addr.Address) != item {
				return false
			}
			start = i + 1
			continue
		}
		if escaped {
			escaped = false
			continue
		}
		if value[i] == '\\' && quoted {
			escaped = true
		}
		if value[i] == '"' {
			quoted = !quoted
		}
	}
	return !quoted
}

func mailComponent(s string) bool {
	for _, c := range s {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-._~%!$'()*+,;:@", c) {
			continue
		}
		return false
	}
	return true
}
func parseListURL(raw string) (*url.URL, error) {
	// url.Parse drops a trailing empty fragment.
	if len(raw) >= 7 && strings.EqualFold(raw[:7], "mailto:") && strings.Contains(raw, "#") {
		return nil, fmt.Errorf("unexpected mailto fragment")
	}
	return url.Parse(raw)
}

func mailTarget(u *url.URL) (string, string, bool) {
	if u.Host != "" || u.Path != "" || u.Fragment != "" {
		return "", "", false
	}
	recipients := []string{}
	if u.Opaque != "" {
		if !mailComponent(u.Opaque) {
			return "", "", false
		}
		address, err := url.PathUnescape(u.Opaque)
		if err != nil {
			return "", "", false
		}
		recipients = append(recipients, address)
	}
	subject := ""
	if u.RawQuery != "" || u.ForceQuery {
		for pair := range strings.SplitSeq(u.RawQuery, "&") {
			name, value, ok := strings.Cut(pair, "=")
			key, err := url.PathUnescape(name)
			if !ok || err != nil || !validField(key) || !mailComponent(name) || !mailComponent(value) {
				return "", "", false
			}
			v, err := url.PathUnescape(value)
			if err != nil || !utf8.ValidString(v) || strings.ContainsRune(v, 0) || (!strings.EqualFold(key, "body") && strings.ContainsAny(v, "\r\n")) {
				return "", "", false
			}
			switch strings.ToLower(key) {
			case "sender", "resent-sender":
				if _, err := mail.ParseAddress(v); err != nil || !validRecipients(v) {
					return "", "", false
				}
			case "cc", "bcc", "reply-to", "from", "resent-to", "resent-cc", "resent-bcc", "resent-from":
				if !validRecipients(v) {
					return "", "", false
				}
			}
			if strings.EqualFold(key, "to") {
				recipients = append(recipients, v)
			}
			if strings.EqualFold(key, "subject") && subject == "" {
				subject = v
			}
		}
	}
	for _, value := range recipients {
		if !utf8.ValidString(value) || !validRecipients(value) {
			return "", "", false
		}
	}
	return strings.Join(recipients, ","), subject, len(recipients) > 0
}
func validWebTarget(u *url.URL) bool {
	host := u.Hostname()
	if host == "" || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return false
		}
	}
	if strings.HasPrefix(u.Host, "[") {
		addr, err := netip.ParseAddr(host)
		return err == nil && addr.Is6()
	}
	host = strings.TrimSuffix(host, ".")
	if len(host) > 253 {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if r != '-' && !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) {
				return false
			}
		}
	}
	return true
}

func lists(fs *flag.FlagSet) (action, func() error) {
	act := fs.String("action", "", listActions)
	scheme := fs.String("scheme", "", "https, http or mailto")
	return func(m *message) (report, error) {
			value := withoutComments(m.h.Get("List-Id"))
			name, id := "", ""
			if targets := outerTokens(value, false); len(targets) == 1 && !strings.ContainsAny(targets[0].value, " \t") {
				name = decode(strings.TrimSpace(value[:targets[0].start]))
				id = targets[0].value
			}
			links := []report{}
			secure := false
			for _, a := range strings.Fields(listActions) {
				for _, v := range m.h["List-"+strings.ToUpper(a[:1])+a[1:]] {
					for _, match := range angleValues(v) {
						if decoded, err := url.PathUnescape(match); err != nil || !utf8.ValidString(match) || strings.ContainsRune(decoded, 0) || strings.HasPrefix(strings.ToLower(match), "mailto://") {
							continue
						}
						u, err := parseListURL(match)
						if err != nil || u.Scheme == "" || !choice(u.Scheme, "https http mailto") {
							continue
						}
						if u.Scheme != "mailto" && !validWebTarget(u) {
							continue
						}
						if a == "unsubscribe" && u.Scheme == "https" {
							secure = true
						}
						if (*act != "" && *act != a) || (*scheme != "" && *scheme != u.Scheme) {
							continue
						}
						link := report{"action": a, "scheme": u.Scheme, "target": match}
						if u.Scheme == "mailto" {
							address, subject, ok := mailTarget(u)
							if !ok {
								continue
							}
							link["mailbox"] = address
							link["subject"] = subject
						}
						links = append(links, link)
					}
				}
			}
			return report{"name": name, "id": id, "links": links, "total": len(links), "postingDisabled": strings.EqualFold(withoutComments(m.h.Get("List-Post")), "NO"), "oneClick": secure && strings.EqualFold(m.h.Get("List-Unsubscribe-Post"), "List-Unsubscribe=One-Click")}, nil
		}, func() error {
			if !choice(*act, listActions) || !choice(*scheme, "https http mailto") {
				return fmt.Errorf("invalid list action or scheme")
			}
			return nil
		}
}
