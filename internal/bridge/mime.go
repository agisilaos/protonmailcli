package bridge

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"

	"golang.org/x/text/encoding/ianaindex"
)

func parseRawMessage(raw []byte, includeBody bool) (DraftMessage, error) {
	if len(raw) == 0 {
		return DraftMessage{}, fmt.Errorf("empty message")
	}
	m, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return DraftMessage{}, err
	}
	to := []string{}
	if v := m.Header.Get("To"); v != "" {
		if list, err := mail.ParseAddressList(v); err == nil {
			for _, a := range list {
				to = append(to, a.Address)
			}
		}
	}
	var body string
	if includeBody {
		body, err = decodeMessageBody(m.Header, m.Body)
		if err != nil {
			return DraftMessage{}, err
		}
	}
	decoder := &mime.WordDecoder{CharsetReader: charsetReader}
	subject, err := decoder.DecodeHeader(m.Header.Get("Subject"))
	if err != nil {
		return DraftMessage{}, fmt.Errorf("decode Subject: %w", err)
	}
	date, _ := mail.ParseDate(m.Header.Get("Date"))
	return DraftMessage{
		From:       m.Header.Get("From"),
		To:         to,
		Subject:    subject,
		Body:       body,
		Date:       date,
		MessageID:  m.Header.Get("Message-ID"),
		InReplyTo:  m.Header.Get("In-Reply-To"),
		References: m.Header.Get("References"),
	}, nil
}

// Text kinds are ordered by preference. A multipart container yields the
// kind of its best inline child and is never itself a selection.
type bodyKind int

const (
	ignoredBody bodyKind = iota
	htmlBody
	plainBody
	multipartBody
)

type bodyPart struct {
	kind     bodyKind
	charset  string
	boundary string
	encoding string
}

func classifyBody(h mail.Header) (bodyPart, error) {
	if disposition := h.Get("Content-Disposition"); disposition != "" {
		kind, params, err := mime.ParseMediaType(disposition)
		if err != nil {
			return bodyPart{}, fmt.Errorf("parse Content-Disposition: %w", err)
		}
		if strings.EqualFold(kind, "attachment") || params["filename"] != "" {
			return bodyPart{}, nil
		}
	}
	mediaType := "text/plain"
	var params map[string]string
	if contentType := h.Get("Content-Type"); contentType != "" {
		var err error
		mediaType, params, err = mime.ParseMediaType(contentType)
		if err != nil {
			return bodyPart{}, fmt.Errorf("parse Content-Type: %w", err)
		}
	}
	if params["name"] != "" {
		return bodyPart{}, nil
	}
	part := bodyPart{
		encoding: strings.ToLower(strings.TrimSpace(h.Get("Content-Transfer-Encoding"))),
		charset:  params["charset"],
	}
	switch {
	case mediaType == "text/plain":
		part.kind = plainBody
	case mediaType == "text/html":
		part.kind = htmlBody
	case strings.HasPrefix(mediaType, "multipart/"):
		part.kind = multipartBody
		part.boundary = params["boundary"]
		if part.boundary == "" {
			return bodyPart{}, errors.New("missing multipart boundary")
		}
	}
	return part, nil
}

func decodeMessageBody(h mail.Header, body io.Reader) (string, error) {
	part, err := classifyBody(h)
	if err != nil || part.kind == ignoredBody {
		return "", err
	}
	if part.kind == multipartBody && part.encoding != "base64" && part.encoding != "quoted-printable" {
		text, _, err := readMultipart(body, part.boundary)
		return text, err
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return "", err
	}
	text, _, err := part.decode(data)
	return text, err
}

func (p bodyPart) decode(data []byte) (string, bodyKind, error) {
	decoded := decodeByTransferEncoding(p.encoding, data)
	if p.kind == multipartBody {
		return readMultipart(bytes.NewReader(decoded), p.boundary)
	}
	text, err := decodeTextCharset(p.charset, decoded)
	return text, p.kind, err
}

func readMultipart(body io.Reader, boundary string) (string, bodyKind, error) {
	reader := multipart.NewReader(body, boundary)
	var best string
	var selected bodyKind
	var firstError error
	for {
		raw, err := reader.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", ignoredBody, fmt.Errorf("read MIME part: %w", err)
		}
		var part bodyPart
		if selected != plainBody {
			part, err = classifyBody(mail.Header(raw.Header))
			if err != nil && firstError == nil {
				firstError = err
			}
		}
		// Drain even after a winning match so a truncated outer part still fails.
		if part.kind == ignoredBody || part.kind == selected {
			if _, err := io.Copy(io.Discard, raw); err != nil {
				return "", ignoredBody, fmt.Errorf("read MIME body: %w", err)
			}
			continue
		}
		data, err := io.ReadAll(raw)
		if err != nil {
			return "", ignoredBody, fmt.Errorf("read MIME body: %w", err)
		}
		text, kind, err := part.decode(data)
		if err != nil {
			if firstError == nil {
				firstError = err
			}
			continue
		}
		if kind > selected {
			best, selected = text, kind
		}
	}
	if selected == ignoredBody {
		return "", ignoredBody, firstError
	}
	return best, selected, nil
}

func decodeByTransferEncoding(encoding string, data []byte) []byte {
	switch encoding {
	case "quoted-printable":
		r := quotedprintable.NewReader(bytes.NewReader(data))
		out, err := io.ReadAll(r)
		if err == nil {
			return out
		}
	case "base64":
		out, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, bytes.NewReader(data)))
		if err == nil {
			return out
		}
	}
	return data
}

func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	encoding, err := ianaindex.MIME.Encoding(charset)
	if err != nil || encoding == nil {
		return nil, fmt.Errorf("unsupported MIME charset %q", charset)
	}
	return encoding.NewDecoder().Reader(input), nil
}

func decodeTextCharset(charset string, body []byte) (string, error) {
	if charset == "" {
		return string(body), nil
	}
	reader, err := charsetReader(charset, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	decoded, err := io.ReadAll(reader)
	if err != nil {
		return "", fmt.Errorf("decode MIME charset %q: %w", charset, err)
	}
	return string(decoded), nil
}
