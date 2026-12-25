package bridge

import (
	"bufio"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type IMAPConfig struct {
	Host        string
	Port        int
	Username    string
	Password    string
	TLSCertFile string
	TLSPolicy   *TLSPolicy
}

func (cfg IMAPConfig) tlsConfig() (*tls.Config, error) {
	return cfg.TLSPolicy.configFor("IMAP", cfg.Host, cfg.TLSCertFile)
}

type IMAPClient struct {
	conn            net.Conn
	r               *bufio.Reader
	w               *bufio.Writer
	tag             int
	timeout         time.Duration
	debug           bool
	draftMailbox    *DraftMailbox
	mailboxCommands mailboxCommands
	tlsPolicy       *TLSPolicy
}

func DialIMAP(cfg IMAPConfig, timeout time.Duration) (*IMAPClient, error) {
	if err := validateIMAPString(cfg.Username); err != nil {
		return nil, fmt.Errorf("invalid IMAP username: %w", err)
	}
	if err := validateIMAPString(cfg.Password); err != nil {
		return nil, fmt.Errorf("invalid IMAP password: %w", err)
	}
	tlsConfig, err := cfg.tlsConfig()
	if err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	c := &IMAPClient{
		conn: conn, r: bufio.NewReader(conn), w: bufio.NewWriter(conn),
		tag: 1, timeout: timeout, debug: strings.TrimSpace(os.Getenv("PMAIL_IMAP_DEBUG")) == "1",
		tlsPolicy: &TLSPolicy{config: tlsConfig, certificateFile: cfg.TLSCertFile},
	}
	if err := c.conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		_ = c.Close()
		return nil, err
	}
	if err := c.readGreeting(); err != nil {
		_ = c.Close()
		return nil, err
	}
	secure, err := c.startTLS(tlsConfig)
	if err != nil {
		// The TLS upgrade may have failed after the plaintext protocol ended.
		// Never write through the pre-TLS buffered writer here.
		_ = conn.Close()
		return nil, err
	}
	c.conn = secure
	c.r = bufio.NewReader(secure)
	c.w = bufio.NewWriter(secure)
	if err := c.login(cfg.Username, cfg.Password); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

func (c *IMAPClient) TLSPolicy() *TLSPolicy {
	return c.tlsPolicy
}

func (c *IMAPClient) Close() error {
	_ = c.conn.SetDeadline(time.Now().Add(500 * time.Millisecond))
	_, _ = c.w.WriteString("ZZZZ LOGOUT\r\n")
	_ = c.w.Flush()
	return c.conn.Close()
}

func (c *IMAPClient) readGreeting() error {
	greet, err := c.readLine()
	if err != nil {
		return err
	}
	if !strings.HasPrefix(greet, "*") {
		return fmt.Errorf("invalid IMAP greeting")
	}
	return nil
}

func (c *IMAPClient) startTLS(config *tls.Config) (*tls.Conn, error) {
	if err := c.simple("STARTTLS"); err != nil {
		return nil, err
	}
	secure := tls.Client(c.conn, config)
	// Doctor keeps one socket deadline across greeting, upgrade and handshake.
	if c.timeout != 0 {
		if err := secure.SetDeadline(time.Now().Add(c.timeout)); err != nil {
			return nil, err
		}
	}
	if err := secure.Handshake(); err != nil {
		return nil, err
	}
	return secure, nil
}

func (c *IMAPClient) login(user, pass string) error {
	if user == "" || pass == "" {
		return fmt.Errorf("missing IMAP credentials")
	}
	debug := c.debug
	c.debugf("C: LOGIN [redacted]")
	c.debug = false
	defer func() { c.debug = debug }()
	if err := c.simple(fmt.Sprintf(`LOGIN "%s" "%s"`, escape(user), escape(pass))); err != nil {
		return errors.New("IMAP authentication failed (check Bridge credentials and connectivity)")
	}
	return nil
}
