package mailview

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const urlReports = "url-host url-origin url-scheme url-port url-extension url-filename url-key url-section url-host-kind url-volume url-sources url-host-count"
const lineReports = "line-label heading-level quote-level task-status open-tasks list-style code-fence line-repeat"
const lineTotals = "exclamation link address placeholder todo numbered unchecked checked heading fence signature after-signature postscript nested quote-empty quote-start indented tab trailing crlf unterminated non-ascii caps label parentheses brackets repeated repeat-copy adjacent-repeat number"
const urlTotals = "urls url-hosts url-params url-repeats max-urls max-url-hosts max-url-depth max-url-params"
const linePeaks = "max-open-tasks max-line-repeat"

func bodyColumns() []string {
	names := strings.Fields(urlTotals + " " + linePeaks)
	for _, key := range strings.Fields(lineTotals) {
		names = append(names, "line-"+key)
	}
	for key := range linkMarkers {
		names = append(names, "url-"+key)
	}
	return names
}

// Scan only requested sources and compute contributions once per message,
// before the message is assigned to any of its distinct report keys.
type bodyReport struct {
	report            string
	scanWeb, scanText bool
	urls, lines       bool
	columns           map[string]int
	urlTests          map[int]linkTest
	lineTests         map[int]lineTest
}

func compileBodyReport(report string, fields []string) bodyReport {
	b := bodyReport{report: report, urls: slices.Contains(strings.Fields(urlReports), report), lines: slices.Contains(strings.Fields(lineReports), report)}
	for i, k := range fields {
		switch {
		case strings.HasPrefix(k, "url-") && linkMarkers[k[4:]] != nil:
			if b.urlTests == nil {
				b.urlTests = map[int]linkTest{}
			}
			b.urlTests[i] = linkMarkers[k[4:]]
		case strings.HasPrefix(k, "line-") && lineMarkers[k[5:]] != nil:
			if b.lineTests == nil {
				b.lineTests = map[int]lineTest{}
			}
			b.lineTests[i] = lineMarkers[k[5:]]
		case slices.Contains(strings.Fields(urlTotals+" "+linePeaks), k):
			if b.columns == nil {
				b.columns = map[string]int{}
			}
			b.columns[k] = i
		}
	}
	b.scanWeb = b.urls || len(b.urlTests) > 0 || slices.ContainsFunc(strings.Fields(urlTotals), b.needs)
	b.scanText = b.lines || len(b.lineTests) > 0 || b.needs("max-open-tasks") || b.needs("max-line-repeat")
	return b
}

func (b bodyReport) needs(key string) bool { _, ok := b.columns[key]; return ok }

func (b bodyReport) set(values []contribution, key string, n int) {
	if i, ok := b.columns[key]; ok {
		values[i].number = int64(n)
	}
}

type reportKeys map[string]bool

func (keys reportKeys) add(key string) {
	if key != "" && utf8.ValidString(key) {
		keys[key] = true
	}
}

func (b bodyReport) keys(r *Record, values []contribution) reportKeys {
	keys := reportKeys{}
	if b.scanWeb {
		b.scanURLs(r.Body, values, keys)
	}
	if b.scanText {
		b.scanLines(r.Body, values, keys)
	}
	if !b.urls && !b.lines {
		for _, key := range r.groupKeys(b.report) {
			if key != "" {
				keys[key] = true
			}
		}
	}
	return keys
}

func (b bodyReport) scanURLs(body string, values []contribution, keys reportKeys) {
	hosts, seen := map[string]bool{}, map[string]bool{}
	needHosts := b.report == "url-host-count" || b.needs("url-hosts") || b.needs("max-url-hosts")
	count, params, repeats, depth, peak := 0, 0, 0, 0, 0
	scanLinks(body, func(l *webLink) bool {
		count++
		params += len(l.pairs)
		depth = max(depth, len(l.segments))
		peak = max(peak, len(l.pairs))
		// Inspect the original authority before lowercasing can replace invalid
		// bytes. A malformed path does not disqualify an otherwise usable host.
		validHost := utf8.ValidString(l.base[:len(l.base)-len(l.path)])
		if needHosts && validHost {
			hosts[Fold(l.host)] = true
		}
		if b.needs("url-repeats") {
			if seen[l.raw] {
				repeats++
			}
			seen[l.raw] = true
		}
		for i, f := range b.urlTests {
			if f(l) {
				values[i].number++
			}
		}
		switch b.report {
		case "url-host":
			if validHost {
				keys.add(Fold(l.host))
			}
		case "url-origin":
			if validHost {
				keys.add(Fold(l.origin))
			}
		case "url-scheme":
			keys.add(l.scheme)
		case "url-port":
			keys.add(strconv.Itoa(l.effective))
		case "url-extension":
			if l.extension != "" && utf8.ValidString(l.filename[len(l.stem)+1:]) {
				keys.add(Fold(l.extension))
			}
		case "url-filename":
			keys.add(l.filename)
		case "url-key":
			for _, key := range l.keys {
				keys.add(key)
			}
		case "url-section":
			keys.add(first(l.segments))
		case "url-host-kind":
			kind := "name"
			if l.ip.Is4() {
				kind = "ipv4"
			} else if l.ip.Is6() {
				kind = "ipv6"
			}
			keys.add(kind)
		case "url-sources":
			source := "current"
			if l.quoted {
				source = "quoted"
			}
			keys.add(source)
		}
		return false
	})
	b.set(values, "urls", count)
	b.set(values, "max-urls", count)
	b.set(values, "url-hosts", len(hosts))
	b.set(values, "max-url-hosts", len(hosts))
	b.set(values, "url-params", params)
	b.set(values, "url-repeats", repeats)
	b.set(values, "max-url-depth", depth)
	b.set(values, "max-url-params", peak)
	switch b.report {
	case "url-volume":
		if count == 1 {
			keys.add("1")
			return
		}
		if count >= 2 && count <= 5 {
			keys.add("2-5")
			return
		}
		keys.add(band(count, 5, 10))
		return
	case "url-host-count":
		keys.add(strconv.Itoa(len(hosts)))
		return
	}
}

func (b bodyReport) scanLines(body string, values []contribution, keys reportKeys) {
	d := indexBody(body)

	open, closed, peak := 0, 0, 0
	repeat := "none"
	tasks := b.report == "task-status" || b.report == "open-tasks" || b.needs("max-open-tasks")
	copies := b.report == "line-repeat" || b.needs("max-line-repeat")
	for i := range d.offsets {
		l := d.at(i)
		for j, f := range b.lineTests {
			if f(l) {
				values[j].number++
			}
		}
		if tasks {
			switch l.item().kind {
			case "unchecked":
				open++
			case "checked":
				closed++
			}
		}
		if copies && l.paragraph() != 0 {
			peak = max(peak, l.copies().count)
			if l.neighbor(-1) == l.raw {
				repeat = "adjacent"
			} else if peak > 1 && repeat == "none" {
				repeat = "separated"
			}
		}
		switch b.report {
		case "line-label":
			if label, _ := l.label(); label != "" {
				keys.add(label)
			}
		case "heading-level":
			if lineMarkers["heading"](l) {
				s := l.trim()
				keys.add(strconv.Itoa(len(s) - len(strings.TrimLeft(s, "#"))))
			}
		case "quote-level":
			if n := l.depth(); n > 0 {
				keys.add(strconv.Itoa(n))
			}
		case "list-style":
			if lineMarkers["bullet"](l) {
				keys.add("bullet")
			} else if lineMarkers["numbered"](l) {
				keys.add("numbered")
			}
		case "code-fence":
			if lineMarkers["fence"](l) {
				kind := "backtick"
				if strings.HasPrefix(l.trim(), "~") {
					kind = "tilde"
				}
				keys.add(kind)
			}
		}
	}
	b.set(values, "max-open-tasks", open)
	b.set(values, "max-line-repeat", peak)
	switch b.report {
	case "line-repeat":
		keys.add(repeat)
	case "open-tasks":
		keys.add(strconv.Itoa(open))
	case "task-status":
		switch {
		case open > 0 && closed > 0:
			keys.add("mixed")
		case open > 0:
			keys.add("open")
		case closed > 0:
			keys.add("closed")
		default:
			keys.add("none")
		}
	}
}
