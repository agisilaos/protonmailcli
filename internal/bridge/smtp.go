package bridge

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

var ErrSMTPDataUncertain = errors.New("SMTP DATA completion is unconfirmed")

type SMTPConfig struct {
	ImplicitTLS bool
	Host        string
	Port        int
	Username    string
	Password    string
	Timeout     time.Duration
	TLSCertFile string
	TLSPolicy   *TLSPolicy
}

type SendInput struct {
	From         string
	To           []string
	EnvelopeTo   []string
	Subject      string
	Body         string
	ExtraHeaders map[string]string
}

func Send(cfg SMTPConfig, in SendInput) error {
	if err := ValidateMessageHeaders(in.From, in.To, in.Subject, in.ExtraHeaders); err != nil {
		return err
	}
	for _, to := range in.EnvelopeTo {
		if strings.ContainsAny(to, "\r\n") {
			return fmt.Errorf("SMTP envelope recipient must not contain CR or LF")
		}
	}
	tlsConfig, err := cfg.TLSPolicy.configFor("SMTP", cfg.Host, cfg.TLSCertFile)
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(cfg.Host, fmt.Sprint(cfg.Port))
	msg := buildOutgoingMessage(in, "")
	var auth smtp.Auth
	if cfg.Username != "" && cfg.Password != "" {
		auth = smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
	}
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	if timeout < 0 {
		return fmt.Errorf("SMTP timeout must be positive")
	}
	deadline := time.Now().Add(timeout)
	conn, err := (&net.Dialer{Deadline: deadline}).Dial("tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	c, err := openSMTP(conn, cfg, tlsConfig)
	if err != nil {
		return err
	}
	defer c.Close()
	if auth != nil {
		if ok, _ := c.Extension("AUTH"); !ok {
			return fmt.Errorf("SMTP server does not support authentication")
		}
		if err := c.Auth(auth); err != nil {
			return err
		}
	}
	if err := c.Mail(in.From); err != nil {
		return err
	}
	recipients := in.To
	if len(in.EnvelopeTo) > 0 {
		recipients = in.EnvelopeTo
	}
	for _, to := range recipients {
		if err := c.Rcpt(to); err != nil {
			return err
		}
	}
	// Use net/smtp for the transaction and dot encoding, but read DATA's
	// replies ourselves: net/textproto rejects the code-only spelling SMTP allows.
	id, err := c.Text.Cmd("DATA")
	if err != nil {
		return err
	}
	c.Text.StartResponse(id)
	err = readSMTPDataReply(&c.Text.Reader, 354)
	c.Text.EndResponse(id)
	if err != nil {
		return err
	}
	w := c.Text.DotWriter()
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("%w: %w", ErrSMTPDataUncertain, err)
	}
	if err := readSMTPDataReply(&c.Text.Reader, 250); err != nil {
		var reply *textproto.Error
		if errors.As(err, &reply) && reply.Code >= 400 && reply.Code < 600 {
			return err
		}
		return fmt.Errorf("%w: %w", ErrSMTPDataUncertain, err)
	}
	// DATA's successful final response is the acceptance boundary. A cleanup
	// failure after that must not tell callers to retry an accepted message.
	_ = c.Quit()
	return nil
}

// RFC 5321 section 4.2 permits a final line with just the code. Every line
// in a multiline SMTP reply must carry the same code. The caller classifies
// failures according to whether the end-of-DATA marker has been submitted.
func readSMTPDataReply(reader *textproto.Reader, expectedCode int) error {
	var code int
	var message strings.Builder
	for {
		// textproto.ReadLine accepts a fragment at EOF and removes either LF or
		// CRLF. SMTP replies are definitive only after their complete CRLF.
		line, err := reader.R.ReadString('\n')
		if err != nil {
			return err
		}
		if !strings.HasSuffix(line, "\r\n") {
			return textproto.ProtocolError("SMTP DATA reply is missing its terminating CRLF")
		}
		line = strings.TrimSuffix(line, "\r\n")
		if len(line) < 3 || line[0] < '2' || line[0] > '5' ||
			line[1] < '0' || line[1] > '5' || line[2] < '0' || line[2] > '9' ||
			(len(line) > 3 && line[3] != ' ' && line[3] != '-') {
			return textproto.ProtocolError(fmt.Sprintf("invalid SMTP DATA reply: %q", line))
		}
		current := int(line[0]-'0')*100 + int(line[1]-'0')*10 + int(line[2]-'0')
		if code != 0 && code != current {
			return textproto.ProtocolError(fmt.Sprintf("inconsistent SMTP DATA reply codes: %d and %d", code, current))
		}
		code = current
		if message.Len() > 0 {
			message.WriteByte('\n')
		}
		if len(line) > 3 {
			message.WriteString(line[4:])
		}
		if len(line) == 3 || line[3] == ' ' {
			if code == expectedCode {
				return nil
			}
			return &textproto.Error{Code: code, Msg: message.String()}
		}
	}
}

// openSMTP negotiates transport only. Authentication and DATA belong to Send.
func openSMTP(conn net.Conn, cfg SMTPConfig, policy *tls.Config) (*smtp.Client, error) {
	if cfg.ImplicitTLS {
		secure := tls.Client(conn, policy)
		if err := secure.Handshake(); err != nil {
			return nil, err
		}
		return smtp.NewClient(secure, cfg.Host)
	}
	c, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return nil, err
	}
	if ok, _ := c.Extension("STARTTLS"); ok {
		err = c.StartTLS(policy)
	} else if cfg.TLSCertFile != "" {
		err = fmt.Errorf("SMTP server does not advertise STARTTLS, required with tls_cert_file")
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}
