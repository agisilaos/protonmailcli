package bridge

import (
	"bufio"
	"crypto/tls"
	"errors"
	"net"
	"net/smtp"
	"strconv"
	"time"
)

type HealthStatus struct {
	Name   string `json:"name"`
	Addr   string `json:"addr"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

func CheckTCP(host string, port int, timeout time.Duration, name string) HealthStatus {
	conn, status := dialEndpoint(host, port, timeout, name)
	if conn != nil {
		_ = conn.Close()
	}
	return status
}

func dialEndpoint(host string, port int, timeout time.Duration, name string) (net.Conn, HealthStatus) {
	status := HealthStatus{Name: name, Addr: net.JoinHostPort(host, strconv.Itoa(port))}
	conn, err := net.DialTimeout("tcp", status.Addr, timeout)
	if err != nil {
		status.Detail = err.Error()
	} else {
		status.OK = true
	}
	return conn, status
}

type TLSStatus struct {
	Name    string `json:"name"`
	Mode    string `json:"mode"`
	OK      bool   `json:"ok"`
	Version string `json:"version,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// CheckTransports validates local trust once, independently of reachability.
// Both TCP results remain available even if TLS configuration is invalid.
func CheckTransports(host string, smtpPort, imapPort int, timeout time.Duration, certFile string, implicit bool) ([]HealthStatus, []TLSStatus, error) {
	policy, err := bridgeTLSConfig("Bridge", host, certFile)
	smtp, smtpTLS := checkTransport(host, smtpPort, timeout, "smtp", certFile, implicit, policy)
	imap, imapTLS := checkTransport(host, imapPort, timeout, "imap", certFile, false, policy)
	return []HealthStatus{smtp, imap}, []TLSStatus{smtpTLS, imapTLS}, err
}

func checkTransport(host string, port int, timeout time.Duration, name, certFile string, implicit bool, trust *tls.Config) (HealthStatus, TLSStatus) {
	status := TLSStatus{Name: name, Mode: "starttls"}
	if name == "smtp" && implicit {
		status.Mode = "implicit"
	}
	deadline := time.Now().Add(timeout)
	conn, tcp := dialEndpoint(host, port, timeout, name)
	if !tcp.OK {
		status.Detail = "TCP connection failed"
		return tcp, status
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		status.Detail = err.Error()
		return tcp, status
	}
	if trust == nil {
		status.Detail = "TLS check skipped. Check bridge.tls_cert_file"
		return tcp, status
	}
	policy := trust.Clone()
	var err error
	var state tls.ConnectionState
	switch name {
	case "smtp":
		cfg := SMTPConfig{Host: host, TLSCertFile: certFile, ImplicitTLS: implicit}
		var client *smtp.Client
		client, err = openSMTP(conn, cfg, policy)
		if err == nil {
			defer client.Close()
			if implicit {
				err = client.Hello("localhost")
			}
			state, _ = client.TLSConnectionState()
		}
	case "imap":
		c := &IMAPClient{conn: conn, r: bufio.NewReader(conn), w: bufio.NewWriter(conn), tag: 1}
		if err = c.readGreeting(); err == nil {
			var secure *tls.Conn
			secure, err = c.startTLS(policy)
			if err == nil {
				state = secure.ConnectionState()
			}
		}
	default:
		status.Detail = "Unsupported Bridge protocol"
		return tcp, status
	}
	var certErr *tls.CertificateVerificationError
	switch {
	case errors.As(err, &certErr):
		status.Detail = "Certificate verification failed. Check bridge.host and bridge.tls_cert_file"
	case err != nil || !state.HandshakeComplete:
		status.Detail = "IMAP STARTTLS failed. Check the Bridge IMAP port and security mode"
		if name == "smtp" {
			status.Detail = "SMTP negotiation failed. Check the SMTP port and match bridge.smtp_implicit_tls to Bridge's SMTP security mode"
		}
	default:
		status.OK = true
		status.Version = tls.VersionName(state.Version)
	}
	return tcp, status
}
