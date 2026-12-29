package eml

import (
	"fmt"
	"io"
	"mime"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Check parameter names before ParseMediaType coalesces identical duplicates.
// Quoted parameter values may themselves contain semicolons and equals signs.
func validateParameters(value string) error {
	seen := map[string]bool{}
	start := -1
	quoted, escaped := false, false
	for i, r := range value {
		if escaped {
			escaped = false
			continue
		}
		if quoted && r == '\\' {
			escaped = true
			continue
		}
		if r == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		if r == ';' {
			start = i + 1
		}
		if r == '=' && start >= 0 {
			key := strings.ToLower(strings.TrimSpace(value[start:i]))
			if seen[key] {
				return fmt.Errorf("duplicate MIME parameter")
			}
			if strings.HasSuffix(key, "*") && strings.HasPrefix(strings.TrimSpace(value[i+1:]), "\"") {
				return fmt.Errorf("quoted encoded MIME parameter")
			}
			seen[key] = true
			start = -1
		}
	}
	return nil
}

// ParseMediaType silently drops unsupported encoded segments. Also parse
// starred parameters as ordinary tokens so every segment can be validated.
func mediaType(value, key string, names *[]string) (string, map[string]string, error) {
	value, ok := stripComments(value)
	if !ok {
		return "", nil, fmt.Errorf("invalid MIME comment")
	}
	if err := validateParameters(value); err != nil {
		return "", nil, err
	}
	typ, params, err := mime.ParseMediaType(value)
	if err != nil {
		return "", nil, err
	}
	escape := strings.NewReplacer("_", "__", "*", "_s")
	unescape := strings.NewReplacer("__", "_", "_s", "*")
	_, literal, err := mime.ParseMediaType(escape.Replace(value))
	if err != nil {
		return "", nil, err
	}
	groups := map[string]map[string]string{}
	for k, v := range literal {
		if base, suffix, ok := strings.Cut(unescape.Replace(k), "*"); ok {
			if base == "" {
				return "", nil, fmt.Errorf("empty parameter name")
			}
			if groups[base] == nil {
				groups[base] = map[string]string{}
			}
			groups[base][suffix] = unescape.Replace(v)
		}
	}
	if fallback, exists := literal[key]; exists {
		params[key], err = filenameWords(unescape.Replace(fallback))
		if err != nil || params[key] == "" || !utf8.ValidString(params[key]) {
			return "", nil, fmt.Errorf("invalid filename text")
		}
	}

	if params[key] != "" && groups[key] != nil {
		if _, present := literal[key]; present {
			*names = append(*names, params[key])
		}
	}
	for base, pieces := range groups {
		assembled, err := assembleName(pieces)
		if err != nil || assembled == "" {
			return "", nil, fmt.Errorf("invalid extended parameter")
		}
		params[base] = assembled
	}
	if params[key] != "" {
		*names = append(*names, params[key])
	}
	return typ, params, nil
}

var languageTag = regexp.MustCompile("^[A-Za-z]{1,8}(-[A-Za-z0-9]{1,8})*$")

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
			if _, ok := parts["0*"]; !ok {
				return "", fmt.Errorf("missing initial charset declaration")
			}
			if i == 0 {
				var ok bool
				charset, encoded, ok = strings.Cut(encoded, "'")
				if !ok || charset == "" {
					return "", fmt.Errorf("missing filename charset")
				}
				var language string
				language, encoded, ok = strings.Cut(encoded, "'")
				if language != "" && !languageTag.MatchString(language) {
					return "", fmt.Errorf("invalid language tag")
				}
				if !ok {
					return "", fmt.Errorf("missing filename language separator")
				}
			}
			if strings.IndexFunc(encoded, func(r rune) bool { return r <= 32 || r >= 127 || strings.ContainsRune("()<>@,;:\\\"/[]?='*", r) }) >= 0 {
				return "", fmt.Errorf("invalid extended parameter syntax")
			}
			var err error
			raw, err = url.PathUnescape(encoded)
			if err != nil {
				return "", fmt.Errorf("invalid filename escape")
			}
		}
		if raw == "" {
			return "", fmt.Errorf("empty segment")
		}
		b.WriteString(raw)
	}
	return filenameText(charset, []byte(b.String()))
}

func filenameText(charset string, raw []byte) (string, error) {
	return decodeText(part{Charset: charset, data: raw})
}

var wordStart = regexp.MustCompile("(?i)=\\?([^?[:space:]]+)\\?([bq])\\?")

func filenameWords(value string) (string, error) {
	// Route built-in charsets through the same strict decoder as extended names.
	d := mime.WordDecoder{CharsetReader: func(label string, r io.Reader) (io.Reader, error) {
		raw, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}
		name, err := filenameText(strings.TrimPrefix(label, "x-eml-"), raw)
		return strings.NewReader(name), err
	}}
	if _, err := d.DecodeHeader(wordStart.ReplaceAllString(value, "=?x-eml-$1?$2?")); err != nil {
		return "", err
	}
	// Decode the original so incomplete encoded words remain literal.
	return decoder.DecodeHeader(value)
}
