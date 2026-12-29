package eml

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strconv"
	"strings"
	"unicode/utf8"
)

type contentRef struct{ id, cid string }

type part struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Type        string `json:"type"`
	Charset     string `json:"charset,omitempty"`
	Encoding    string `json:"encoding"`
	Name        string `json:"name,omitempty"`
	CID         string `json:"cid,omitempty"`
	Bytes       int    `json:"bytes"`
	disposition string
	names       []string
	raw, data   []byte
}

func contentID(raw string) string {
	s, ok := normalizeComments(raw, true)
	if !ok {
		return ""
	}
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">") {
		s = s[1 : len(s)-1]
	}
	if !utf8.ValidString(s) || strings.ContainsAny(s, "\r\n\x00") {
		return ""
	}
	if strings.HasPrefix(s, "\"") {
		escaped := false
		for i := 1; i < len(s); i++ {
			if escaped {
				escaped = false
				continue
			}
			if s[i] == '\\' {
				escaped = true
				continue
			}
			if s[i] == '"' {
				if i+1 >= len(s) || s[i+1] != '@' {
					return ""
				}
				break
			}
		}
		addr, err := mail.ParseAddress(s)
		if err != nil || addr.Name != "" {
			return ""
		}
		return s
	}
	if strings.ContainsAny(s, "<> \t\"") && !messageID.MatchString(s) {
		return ""
	}
	return s
}
func (m *message) walk(h textproto.MIMEHeader, r io.Reader, id string, depth int, digest bool) error {
	if depth > 12 {
		return fmt.Errorf("MIME depth exceeds 12")
	}
	for key := range h {
		if !validField(key) {
			return fmt.Errorf("invalid MIME header name")
		}
	}
	for _, key := range []string{"Content-Type", "Content-Disposition", "Content-Transfer-Encoding", "Content-Id"} {
		if len(h[key]) > 1 {
			return fmt.Errorf("duplicate MIME field %s", key)
		}
	}
	cid := contentID(h.Get("Content-ID"))
	if len(h["Content-Id"]) > 0 && cid == "" {
		return fmt.Errorf("invalid content ID")
	}
	if cid != "" {
		path := id
		if path == "" {
			path = "root"
		}
		m.contentIDs = append(m.contentIDs, contentRef{path, cid})
	}
	value := h.Get("Content-Type")
	if len(h["Content-Type"]) == 0 {
		value = "text/plain"
		if digest {
			value = "message/rfc822"
		}
	}
	var names []string
	typ, params, err := mediaType(value, "name", &names)
	if err != nil || !strings.Contains(typ, "/") {
		return fmt.Errorf("invalid content type")
	}
	disp := ""
	name := params["name"]
	if v := h.Get("Content-Disposition"); len(h["Content-Disposition"]) > 0 {
		var attrs map[string]string
		disp, attrs, err = mediaType(v, "filename", &names)
		if err != nil || strings.Contains(disp, "/") {
			return fmt.Errorf("invalid content disposition")
		}
		if attrs["filename"] != "" {
			name = attrs["filename"]
		}
	}
	enc := strings.ToLower(strings.TrimSpace(withoutComments(h.Get("Content-Transfer-Encoding"))))
	if enc == "" && len(h["Content-Transfer-Encoding"]) != 0 {
		return fmt.Errorf("empty or malformed transfer encoding")
	}
	if enc == "" {
		enc = "7bit"
	}
	if strings.HasPrefix(typ, "multipart/") && (disp == "" || disp == "inline") && name == "" {
		if params["boundary"] == "" || len(params["boundary"]) > 70 || !choice(enc, "7bit 8bit binary") {
			return fmt.Errorf("invalid multipart boundary or encoding")
		}
		related := typ == "multipart/related"
		start := contentID(params["start"])
		if _, set := params["start"]; related && set && strings.TrimSpace(start) == "" {
			return fmt.Errorf("empty multipart root identifier")
		}
		foundRoot := false
		stream := unfoldParts(r, params["boundary"])
		reader := multipart.NewReader(stream, params["boundary"])
		for i := 1; ; i++ {
			child, err := reader.NextRawPart()
			if err == io.EOF && i > 1 && stream.closed {
				if related && !foundRoot {
					return fmt.Errorf("missing related root")
				}
				return nil
			}
			if err != nil {
				return fmt.Errorf("invalid multipart message")
			}
			path := strconv.Itoa(i)
			if id != "" {
				path = id + "." + path
			}
			first := len(m.parts)
			if err := m.walk(child.Header, child, path, depth+1, typ == "multipart/digest"); err != nil {
				return err
			}
			if related {
				cid := contentID(child.Header.Get("Content-ID"))
				if (start == "" && i == 1) || (start != "" && cid == start) {
					if foundRoot {
						return fmt.Errorf("ambiguous related root")
					}
					foundRoot = true
					root := &m.parts[first]
					if root.ID == path && (root.disposition == "inline" || root.disposition == "") && (root.Type == "text/html" || root.Type == "text/plain") {
						root.Kind = "body"
					}
				} else {
					for j := first; j < len(m.parts); j++ {
						m.parts[j].Kind = "inline"
					}
				}
			}
		}
	}
	if len(m.parts) >= 256 {
		return fmt.Errorf("more than 256 MIME leaves")
	}
	if id == "" {
		id = "1"
	}
	p := part{names: names, disposition: disp, ID: id, Type: typ, Charset: strings.ToLower(params["charset"]), Encoding: enc, Name: name, CID: cid}
	switch {
	case disp != "" && disp != "inline":
		p.Kind = "attachment"
	case disp == "inline" && p.CID != "" && name != "":
		p.Kind = "inline"
	case name != "":
		p.Kind = "attachment"
	case typ == "text/plain" || typ == "text/html":
		p.Kind = "body"
	case disp == "inline" || p.CID != "":
		p.Kind = "inline"
	default:
		p.Kind = "attachment"
	}
	p.raw, err = io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("cannot read MIME part %s", id)
	}
	switch enc {
	case "7bit", "8bit", "binary":
		p.data = p.raw
	case "base64":
		encoded := p.raw
		if bytes.IndexAny(encoded, " \t") >= 0 {
			encoded = make([]byte, 0, len(p.raw))
			for _, c := range p.raw {
				if c != ' ' && c != '\t' {
					encoded = append(encoded, c)
				}
			}
		}
		p.data, err = base64.StdEncoding.AppendDecode(nil, encoded)
		if err == nil && p.data == nil {
			p.data = []byte{}
		}
	case "quoted-printable":
		if !validPrintableEscapes(p.raw) {
			return fmt.Errorf("invalid quoted-printable escape on part %s", id)
		}
		p.data, err = io.ReadAll(quotedprintable.NewReader(bytes.NewReader(p.raw)))
	default:
		return fmt.Errorf("unsupported transfer encoding on part %s", id)
	}
	if err != nil {
		return fmt.Errorf("invalid transfer encoding on part %s", id)
	}
	p.Bytes = len(p.data)
	m.parts = append(m.parts, p)
	return nil
}

// The standard reader tolerates broken escapes and drops a final equals
// sign. Check escapes before hashing or exposing transfer-decoded bytes.
func validPrintableEscapes(data []byte) bool {
	hex := func(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }
	for i := 0; i < len(data); i++ {
		if data[i] != '=' {
			continue
		}
		if i+2 < len(data) && hex(data[i+1]) && hex(data[i+2]) {
			i += 2
			continue
		}
		i++
		for i < len(data) && (data[i] == ' ' || data[i] == '\t') {
			i++
		}
		if i < len(data) && data[i] == '\r' {
			i++
		}
		if i >= len(data) || data[i] != '\n' {
			return false
		}
	}
	return true
}
