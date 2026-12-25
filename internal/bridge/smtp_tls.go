package bridge

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
)

// Send and doctor share TLS negotiation. Only Send authenticates.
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
