package bridge

import (
	"fmt"
	"strings"
	"time"
)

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
	msg := buildOutgoingMessage(in, "")
	conn, err := dialSMTP(cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	c, err := openSMTP(conn, cfg, tlsConfig)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := authenticateSMTP(c, cfg); err != nil {
		return err
	}
	if err := deliverSMTP(c, in, msg); err != nil {
		return err
	}
	// DATA's successful final response is the acceptance boundary. A cleanup
	// failure after that must not tell callers to retry an accepted message.
	_ = c.Quit()
	return nil
}
