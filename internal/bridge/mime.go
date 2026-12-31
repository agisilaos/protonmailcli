package bridge

import (
	"bufio"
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
	"unicode/utf8"

	"golang.org/x/text/encoding/ianaindex"
)

var errEmptyMessage = errors.New("empty message")

type messageReader interface {
	io.Reader
	Len() int // unread bytes in this message
}

func readMessage(raw messageReader, includeBody bool) (DraftMessage, error) {
	if raw.Len() == 0 {
		return DraftMessage{}, errEmptyMessage
	}
	reader := bufio.NewReader(raw)
	m, err := mail.ReadMessage(reader)
	if err != nil {
		return DraftMessage{}, err
	}
	to := []string{}
	var toUnparsed bool
	if v := m.Header.Get("To"); v != "" {
		if list, err := mail.ParseAddressList(v); err == nil {
			for _, a := range list {
				to = append(to, a.Address)
			}
		} else {
			toUnparsed = true
		}
	}
	var body string
	if includeBody {
		part, err := classifyBody(m.Header)
		if err != nil {
			return DraftMessage{}, err
		}
		// Count read-ahead, but exclude headers. A returned string can keep
		// its entire builder allocation alive for the lifetime of a listing.
		body, _, err = part.decode(m.Body, raw.Len()+reader.Buffered())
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
		ToUnparsed: toUnparsed,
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

// size is an upper bound for the top-level body. Nested parts have no
// declared length. Limit speculative allocation based on the server's count.
func (p bodyPart) decode(body io.Reader, size int) (string, bodyKind, error) {
	if p.kind == ignoredBody {
		return "", ignoredBody, nil
	}
	if size > 4<<20 {
		size = 0
	}
	if p.encoding == "base64" || p.encoding == "quoted-printable" {
		// A bad transfer encoding falls back to the original bytes. Only
		// encoded candidates need replayable input.
		var raw bytes.Buffer
		raw.Grow(size + bytes.MinRead)
		if _, err := raw.ReadFrom(body); err != nil {
			return "", ignoredBody, err
		}
		decoded := decodeByTransferEncoding(p.encoding, raw.Bytes())
		if p.kind != multipartBody && p.charset == "" {
			return string(decoded), p.kind, nil
		}
		body = bytes.NewReader(decoded)
		size = len(decoded)
	}
	if p.kind == multipartBody {
		return readMultipart(body, p.boundary)
	}
	text, err := readText(p.charset, body, size)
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
		}
		var text string
		var kind bodyKind
		if part.kind != ignoredBody && part.kind != selected {
			text, kind, err = part.decode(raw, 0)
		}
		// Finish skipped parts and nested epilogues. A broken outer part
		// is fatal even if a nested decoder already found usable text.
		if _, readErr := io.Copy(io.Discard, raw); readErr != nil {
			return "", ignoredBody, fmt.Errorf("read MIME body: %w", readErr)
		}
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
		if out, err := base64.StdEncoding.AppendDecode(nil, data); err == nil {
			return out
		}
		// The streaming decoder also accepts some independently padded blocks.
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

func readText(charset string, body io.Reader, size int) (string, error) {
	var text strings.Builder
	text.Grow(size)
	if charset == "" || strings.EqualFold(charset, "utf-8") {
		if _, err := bufio.NewReaderSize(body, 512).WriteTo(&text); err != nil {
			return "", err
		}
		if charset == "" || utf8.ValidString(text.String()) {
			return text.String(), nil
		}
		// Preserve the charset decoder's handling of invalid UTF-8.
		body = strings.NewReader(text.String())
		text.Reset()
	}
	reader, err := charsetReader(charset, body)
	if err != nil {
		return "", err
	}
	if _, err := bufio.NewReader(reader).WriteTo(&text); err != nil {
		return "", fmt.Errorf("decode MIME charset %q: %w", charset, err)
	}
	return text.String(), nil
}
