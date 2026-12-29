package eml

import (
	"cmp"
	"crypto/sha256"
	"flag"
	"fmt"
	"slices"
	"strings"
)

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
	group := fs.String("group", "", "counts only by type or kind")
	return func(m *message) (report, error) {
			matches := substring(*name)
			rows := []part{}
			media := strings.ToLower(*typ)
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
				if *group == "type" {
					counts[p.Type]++
				} else {
					counts[p.Kind]++
				}
			}
			out := report{"bytes": size, "total": len(rows)}
			if *group != "" {
				out["counts"] = counts
			} else {
				out["parts"] = rows
			}
			return out, nil
		}, func() error {
			if !choice(*kind, "body attachment inline") || !choice(*order, "name size") || !choice(*group, "kind type") {
				return fmt.Errorf("invalid part kind, sort or grouping")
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
