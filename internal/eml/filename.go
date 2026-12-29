package eml

import (
	"fmt"
	"mime"
	"net/url"
	"strings"
	"unicode/utf8"
)

// ParseMediaType silently drops extended parameters with legacy charsets.
// Inspect starred parameters as ordinary tokens too, preserving quoted values.
func mediaType(value, key string) (string, map[string]string, error) {
	typ, params, err := mime.ParseMediaType(value)
	if err != nil || !strings.Contains(value, "*") {
		return typ, params, err
	}
	escape := strings.NewReplacer("_", "__", "*", "_s")
	unescape := strings.NewReplacer("__", "_", "_s", "*")
	_, literal, err := mime.ParseMediaType(escape.Replace(value))
	if err != nil {
		return "", nil, err
	}
	extended, ok := literal[key+"_s"]
	if !ok {
		// Let the standard library assemble UTF-8/ASCII continuations.
		if first, exists := literal[key+"_s0_s"]; exists {
			charset, _, found := strings.Cut(first, "'")
			if !found || (!strings.EqualFold(charset, "utf-8") && !strings.EqualFold(charset, "us-ascii")) {
				return "", nil, fmt.Errorf("unsupported continued filename")
			}
		}
		return typ, params, nil
	}
	charset, rest, found := strings.Cut(unescape.Replace(extended), "'")
	_, payload, valid := strings.Cut(rest, "'")
	raw, err := url.PathUnescape(payload)
	if !found || !valid || charset == "" || err != nil {
		return "", nil, fmt.Errorf("invalid extended filename")
	}
	name, err := textOf(part{Charset: charset, data: []byte(raw)})
	if err != nil || !utf8.ValidString(name) {
		return "", nil, fmt.Errorf("cannot decode extended filename")
	}
	params[key] = name
	return typ, params, nil
}
