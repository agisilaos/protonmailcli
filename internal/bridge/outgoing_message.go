package bridge

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

func BuildRawMessage(from string, to []string, subject, body string) string {
	return BuildRawMessageWithHeaders(from, to, subject, body, nil)
}

func BuildRawMessageWithHeaders(from string, to []string, subject, body string, extraHeaders map[string]string) string {
	in := SendInput{From: from, To: to, Subject: subject, Body: body, ExtraHeaders: extraHeaders}
	return buildOutgoingMessage(in, time.Now().UTC().Format(time.RFC1123Z))
}

// Only IMAP generates a Date. Caller-supplied headers always follow the MIME headers.
func buildOutgoingMessage(in SendInput, date string) string {
	const mimeHeaders = "MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n"
	size := len("From: \r\nTo: \r\nSubject: \r\n\r\n") + len(in.From) + len(in.Subject) + len(mimeHeaders) + len(in.Body)
	for i, to := range in.To {
		size += len(to)
		if i > 0 {
			size += len(", ")
		}
	}
	if date != "" {
		size += len("Date: \r\n") + len(date)
	}
	keys := make([]string, 0, len(in.ExtraHeaders))
	for k, v := range in.ExtraHeaders {
		keys = append(keys, k)
		size += len(k) + len(": ") + len(v) + len("\r\n")
	}
	sort.Strings(keys)

	var msg strings.Builder
	msg.Grow(size)
	msg.WriteString("From: ")
	msg.WriteString(in.From)
	msg.WriteString("\r\nTo: ")
	for i, to := range in.To {
		if i > 0 {
			msg.WriteString(", ")
		}
		msg.WriteString(to)
	}
	msg.WriteString("\r\nSubject: ")
	msg.WriteString(in.Subject)
	msg.WriteString("\r\n")
	if date != "" {
		msg.WriteString("Date: ")
		msg.WriteString(date)
		msg.WriteString("\r\n")
	}
	msg.WriteString(mimeHeaders)
	for _, k := range keys {
		msg.WriteString(k)
		msg.WriteString(": ")
		msg.WriteString(in.ExtraHeaders[k])
		msg.WriteString("\r\n")
	}
	msg.WriteString("\r\n")
	msg.WriteString(in.Body)
	return msg.String()
}

// ValidateMessageHeaders rejects line injection before constructing a message
// for either SMTP delivery or IMAP storage. The body may contain newlines.
func ValidateMessageHeaders(from string, to []string, subject string, extraHeaders map[string]string) error {
	for name, value := range map[string]string{"From": from, "Subject": subject} {
		if strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("%s header must not contain CR or LF", name)
		}
	}
	for _, value := range to {
		if strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("To header must not contain CR or LF")
		}
	}
	for name, value := range extraHeaders {
		if name == "" {
			return fmt.Errorf("message header name must not be empty")
		}
		for _, c := range name {
			if c < 33 || c > 126 || c == ':' {
				return fmt.Errorf("invalid message header name %q", name)
			}
		}
		if strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("%s header must not contain CR or LF", name)
		}
	}
	return nil
}
