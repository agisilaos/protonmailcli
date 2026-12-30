package eml

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"slices"
	"strings"
)

const partSelections = "named unnamed has-cid no-cid duplicate-digest duplicate-name"

type partRow struct {
	part
	SHA256    string `json:"sha256,omitempty"`
	WireBytes *int   `json:"wireBytes,omitempty"`
}

func digestOf(p part) string {
	sum := sha256.Sum256(p.data)
	return hex.EncodeToString(sum[:])
}

func partGroup(p part, group string) string {
	switch group {
	case "type":
		return p.Type
	case "encoding":
		return p.Encoding
	case "charset":
		return p.Charset
	case "extension":
		if i := strings.LastIndexByte(p.Name, '.'); i > 0 {
			return strings.ToLower(p.Name[i+1:])
		}
		return ""
	}
	return p.Kind
}

func parts(fs *flag.FlagSet) (action, func() error) {
	kind := fs.String("kind", "", "body, inline or attachment")
	typ := fs.String("type", "", "media type or family such as text/*")
	name := fs.String("name", "", "filename substring")
	ext := fs.String("ext", "", "filename extension")
	cid := fs.String("cid", "", "exact Content-ID without brackets")
	charset := fs.String("charset", "", "character set")
	enc := fs.String("encoding", "", "transfer encoding")
	minSize := fs.Int("min-bytes", 0, "minimum decoded size")
	maxSize := fs.Int("max-bytes", maxBytes, "maximum decoded size")
	order := fs.String("sort", "", "size descending or name ascending")
	limit := fs.Int("limit", 0, "maximum results, zero for all")
	group := fs.String("group", "", "counts only by type, kind, extension, encoding or charset")
	selectBy := fs.String("select", "", partSelections)
	nameRE := bindPattern(fs, "name-regex", "decoded filename")
	exact := fs.String("name-is", "", "exact decoded filename")
	prefix := fs.String("name-prefix", "", "filename prefix ignoring case")
	disposition := fs.String("disposition", "", "explicit MIME disposition token")
	under := fs.String("under", "", "part path or subtree")
	minimum := fs.Int("min-depth", 1, "shallowest dotted path depth")
	maximum := fs.Int("max-depth", 0, "deepest dotted path depth")
	digest := fs.String("sha256", "", "exact decoded SHA-256 in hexadecimal")
	digests := fs.Bool("digests", false, "include decoded SHA-256 per part")
	wire := fs.Bool("wire-sizes", false, "include transfer payload sizes per part")
	ids := fs.Bool("ids", false, "only return part IDs and totals")
	return func(m *message) (report, error) {
			matches := substring(*name)
			rows := []part{}
			media := strings.ToLower(*typ)
			foldedPrefix := foldKey(*prefix)
			freq := map[string]int{}
			if *selectBy == "duplicate-digest" || *selectBy == "duplicate-name" {
				for _, p := range m.parts {
					if *selectBy == "duplicate-name" {
						freq[foldKey(p.Name)]++
					} else {
						freq[digestOf(p)]++
					}
				}
			}
			for _, p := range m.parts {
				if *kind != "" && p.Kind != *kind || *cid != "" && p.CID != *cid || p.Bytes < *minSize || p.Bytes > *maxSize {
					continue
				}
				if media != "" && media != p.Type && !(strings.HasSuffix(media, "/*") && strings.HasPrefix(p.Type, strings.TrimSuffix(media, "*"))) {
					continue
				}
				if !matches(p.Name) || *ext != "" && !strings.HasSuffix(strings.ToLower(p.Name), "."+strings.ToLower(strings.TrimPrefix(*ext, "."))) {
					continue
				}
				if *charset != "" && !strings.EqualFold(*charset, p.Charset) || *enc != "" && !strings.EqualFold(*enc, p.Encoding) {
					continue
				}
				depth := strings.Count(p.ID, ".") + 1
				if depth < *minimum || depth > *maximum || *under != "" && p.ID != *under && !strings.HasPrefix(p.ID, *under+".") {
					continue
				}
				if *disposition != "" && !strings.EqualFold(*disposition, p.disposition) || *exact != "" && p.Name != *exact || !nameRE.matches(p.Name) || foldedPrefix != "" && !strings.HasPrefix(foldKey(p.Name), foldedPrefix) {
					continue
				}
				if *digest != "" && !strings.EqualFold(digestOf(p), *digest) {
					continue
				}
				switch *selectBy {
				case "named":
					if p.Name == "" {
						continue
					}
				case "unnamed":
					if p.Name != "" {
						continue
					}
				case "has-cid":
					if p.CID == "" {
						continue
					}
				case "no-cid":
					if p.CID != "" {
						continue
					}
				case "duplicate-name":
					if p.Name == "" || freq[foldKey(p.Name)] < 2 {
						continue
					}
				case "duplicate-digest":
					if freq[digestOf(p)] < 2 {
						continue
					}
				}
				rows = append(rows, p)
			}
			switch *order {
			case "size":
				slices.SortStableFunc(rows, func(a, b part) int { return cmp.Compare(b.Bytes, a.Bytes) })
			case "name":
				slices.SortStableFunc(rows, func(a, b part) int { return cmp.Compare(a.Name, b.Name) })
			}
			if *limit > 0 && len(rows) > *limit {
				rows = rows[:*limit]
			}
			size := 0
			counts := map[string]int{}
			for _, p := range rows {
				size += p.Bytes
				if *group != "" {
					counts[partGroup(p, *group)]++
				}
			}
			out := report{"bytes": size, "total": len(rows)}
			if *group != "" {
				out["counts"] = counts
			} else if *ids {
				paths := make([]string, len(rows))
				for i, p := range rows {
					paths[i] = p.ID
				}
				out["ids"] = paths
			} else if *wire || *digests {
				details := make([]partRow, len(rows))
				for i, p := range rows {
					details[i].part = p
					if *digests {
						details[i].SHA256 = digestOf(p)
					}
					if *wire {
						n := len(p.raw)
						details[i].WireBytes = &n
					}
				}
				out["parts"] = details
			} else {
				out["parts"] = rows
			}
			return out, nil
		}, func() error {
			if !choice(*kind, "body attachment inline") || !choice(*order, "name size") || !choice(*group, "kind type extension encoding charset") || !choice(*selectBy, partSelections) {
				return fmt.Errorf("invalid part kind, sort or grouping")
			}
			if conflict(*ids, *group != "", *wire || *digests) {
				return fmt.Errorf("choose part details, grouping or IDs")
			}
			*maximum = upperBound(fs, "max-depth", *maximum)
			if *minimum < 1 || *maximum < *minimum || *under != "" && !partPath.MatchString(*under) {
				return fmt.Errorf("invalid part depth or path")
			}
			if *digest != "" {
				if len(*digest) != 64 {
					return fmt.Errorf("--sha256 requires 64 hex digits")
				}
				if _, err := hex.DecodeString(*digest); err != nil {
					return fmt.Errorf("invalid hexadecimal SHA-256")
				}
			}
			if err := validatePatterns(nameRE); err != nil {
				return err
			}
			if *minSize < 0 || *maxSize < *minSize || *limit < 0 {
				return fmt.Errorf("invalid size range or limit")
			}
			return nil
		}
}

func extract(fs *flag.FlagSet) (action, func() error) {
	id := fs.String("part", "", "exact part number from eml parts")
	name := fs.String("name", "", "exact decoded filename")
	cid := fs.String("cid", "", "exact Content-ID without brackets")
	text := fs.Bool("text", false, "decode a text part as UTF-8")
	encoded := fs.Bool("encoded", false, "use original transfer-encoded payload")
	digest := fs.Bool("digest", false, "return SHA-256 instead of content")
	offset := fs.Int("offset", 0, "start byte")
	length := fs.Int("length", 0, "maximum bytes, zero for remainder")
	return func(m *message) (report, error) {
			if *cid != "" {
				matches := 0
				for _, ref := range m.contentIDs {
					if ref.cid == *cid {
						matches++
					}
				}
				if matches > 1 {
					return nil, fmt.Errorf("ambiguous content ID, use --part")
				}
			}
			var match *part
			for i, p := range m.parts {
				if p.ID == *id || *name != "" && p.Name == *name || *cid != "" && p.CID == *cid {
					if match != nil {
						return nil, fmt.Errorf("ambiguous part, use --part")
					}
					match = &m.parts[i]
				}
			}
			if match == nil {
				return nil, fmt.Errorf("no matching part")
			}
			out := report{"part": match.ID, "type": match.Type}
			if *text {
				if !strings.HasPrefix(match.Type, "text/") {
					return nil, fmt.Errorf("--text requires a text part")
				}
				s, err := decodeText(*match)
				if err != nil {
					return nil, err
				}
				out["text"] = s
				return out, nil
			}
			b := match.data
			if *encoded {
				b = match.raw
			}
			if *offset > len(b) {
				return nil, fmt.Errorf("offset exceeds part size")
			}
			b = b[*offset:]
			if *length > 0 && *length < len(b) {
				b = b[:*length]
			}
			out["bytes"] = len(b)
			if *digest {
				out["sha256"] = fmt.Sprintf("%x", sha256.Sum256(b))
			} else {
				out["base64"] = b
			}
			return out, nil
		}, func() error {
			n := 0
			for _, v := range []string{*id, *name, *cid} {
				if v != "" {
					n++
				}
			}
			if n != 1 {
				return fmt.Errorf("select one of --part, --name or --cid")
			}
			if *offset < 0 || *length < 0 || *text && (*encoded || *digest || *offset != 0 || *length != 0) {
				return fmt.Errorf("invalid range or --text combination")
			}
			return nil
		}
}
