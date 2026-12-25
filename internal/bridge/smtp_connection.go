package bridge

import (
	"fmt"
	"net"
	"net/smtp"
	"time"
)

func dialSMTP(cfg SMTPConfig) (net.Conn, error) {
	addr := net.JoinHostPort(cfg.Host, fmt.Sprint(cfg.Port))
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	if timeout < 0 {
		return nil, fmt.Errorf("SMTP timeout must be positive")
	}
	deadline := time.Now().Add(timeout)
	conn, err := (&net.Dialer{Deadline: deadline}).Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	if err := conn.SetDeadline(deadline); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func authenticateSMTP(c *smtp.Client, cfg SMTPConfig) error {
	if cfg.Username == "" || cfg.Password == "" {
		return nil
	}
	if ok, _ := c.Extension("AUTH"); !ok {
		return fmt.Errorf("SMTP server does not support authentication")
	}
	return c.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host))
}
