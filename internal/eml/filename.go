package eml

import (
	"fmt"
	"mime"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ParseMediaType silently drops unsupported encoded segments. Also parse
// starred parameters as ordinary tokens so every segment can be validated.
func mediaType(value, key string) (string, map[string]string, error) {
	typ, params, err := mime.ParseMediaType(value)
	if err == nil && params[key] != "" {
		params[key] = decode(params[key])
		if !utf8.ValidString(params[key]) || strings.ContainsRune(params[key], utf8.RuneError) {
			return "", nil, fmt.Errorf("invalid filename text")
		}
	}
	if err != nil || !strings.Contains(value, "*") {
		return typ, params, err
	}
	escape := strings.NewReplacer("_", "__", "*", "_s")
	unescape := strings.NewReplacer("__", "_", "_s", "*")
	_, literal, err := mime.ParseMediaType(escape.Replace(value))
	if err != nil {
		return "", nil, err
	}
	pieces := map[string]string{}
	for k, v := range literal {
		if suffix, ok := strings.CutPrefix(unescape.Replace(k), key+"*"); ok {
			pieces[suffix] = unescape.Replace(v)
		}
	}
	if len(pieces) > 0 {
		name, err := assembleName(pieces)
		if err != nil {
			return "", nil, err
		}
		params[key] = name
	}
	return typ, params, nil
}

func assembleName(parts map[string]string) (string, error) {
	if v, ok := parts[""]; ok {
		if len(parts) != 1 {
			return "", fmt.Errorf("conflicting filename parameters")
		}
		parts = map[string]string{"0*": v}
	}
	var b strings.Builder
	charset := "utf-8"
	for i := 0; i < len(parts); i++ {
		n := strconv.Itoa(i)
		raw, plain := parts[n]
		encoded, star := parts[n+"*"]
		if plain == star {
			return "", fmt.Errorf("invalid filename continuation")
		}
		if star {
			if i == 0 {
				var ok bool
				charset, encoded, ok = strings.Cut(encoded, "'")
				if !ok || charset == "" {
					return "", fmt.Errorf("missing filename charset")
				}
				_, encoded, ok = strings.Cut(encoded, "'")
				if !ok {
					return "", fmt.Errorf("missing filename language separator")
				}
			}
			var err error
			raw, err = url.PathUnescape(encoded)
			if err != nil {
				return "", fmt.Errorf("invalid filename escape")
			}
		}
		b.WriteString(raw)
	}
	name, err := decodeText(part{Charset: charset, data: []byte(b.String())})
	if err != nil || !utf8.ValidString(name) || (!strings.EqualFold(charset, "utf-8") && strings.ContainsRune(name, utf8.RuneError)) {
		return "", fmt.Errorf("cannot decode extended filename")
	}
	return name, nil
}
