package bridge

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// This server accepts only a loopback connection and never delivers mail.
type smtpReceived struct {
	raw        string
	recipients []string
}

func smtpTestServer(t *testing.T, quitReply, dataReply string, serverTLS ...*tls.Config) (SMTPConfig, <-chan smtpReceived) {
	t.Helper()
	return smtpTestServerWithDataChallenge(t, quitReply, "354 send data", dataReply, serverTLS...)
}

func smtpTestServerWithDataChallenge(t *testing.T, quitReply, challenge, dataReply string, serverTLS ...*tls.Config) (SMTPConfig, <-chan smtpReceived) {
	t.Helper()
	return smtpTestServerWithRawDataReplies(t, quitReply, challenge+"\r\n", dataReply+"\r\n", serverTLS...)
}

func smtpTestServerWithRawDataReplies(t *testing.T, quitReply, challenge, dataReply string, serverTLS ...*tls.Config) (SMTPConfig, <-chan smtpReceived) {
	t.Helper()
	var upgrade *tls.Config
	if len(serverTLS) > 0 {
		upgrade = serverTLS[0]
	}
	return smtpFixture(t, quitReply, challenge, dataReply, upgrade, false)
}

func smtpFixture(t *testing.T, quitReply, challenge, dataReply string, serverTLS *tls.Config, implicit bool) (SMTPConfig, <-chan smtpReceived) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	messages := make(chan smtpReceived, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		if implicit {
			secure := tls.Server(conn, serverTLS)
			if secure.Handshake() != nil {
				return
			}
			conn = secure
		}
		r := bufio.NewReader(conn)
		tlsStarted := implicit
		authenticated := false
		var recipients []string
		fmt.Fprint(conn, "220 localhost synthetic SMTP\r\n")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			switch {
			case strings.HasPrefix(line, "EHLO "):
				if serverTLS != nil && !tlsStarted {
					fmt.Fprint(conn, "250-localhost\r\n250 STARTTLS\r\n")
				} else if implicit {
					fmt.Fprint(conn, "250-localhost\r\n250 AUTH PLAIN\r\n")
				} else {
					fmt.Fprint(conn, "250 localhost\r\n")
				}
			case implicit && strings.HasPrefix(line, "AUTH PLAIN "):
				authenticated = true
				fmt.Fprint(conn, "235 authenticated\r\n")
			case line == "STARTTLS\r\n" && serverTLS != nil && !tlsStarted:
				fmt.Fprint(conn, "220 begin TLS\r\n")
				tlsConn := tls.Server(conn, serverTLS)
				if err := tlsConn.Handshake(); err != nil {
					return
				}
				conn, r, tlsStarted = tlsConn, bufio.NewReader(tlsConn), true
			case strings.HasPrefix(line, "MAIL FROM:"):
				if implicit && !authenticated {
					return
				}
				fmt.Fprint(conn, "250 ok\r\n")
			case strings.HasPrefix(line, "RCPT TO:"):
				recipients = append(recipients, strings.TrimSpace(strings.TrimPrefix(line, "RCPT TO:")))
				fmt.Fprint(conn, "250 ok\r\n")
			case line == "DATA\r\n":
				fmt.Fprint(conn, challenge)
				if !strings.HasSuffix(challenge, "\r\n") {
					return
				}
				raw, err := textproto.NewReader(r).ReadDotBytes()
				if err != nil {
					return
				}
				messages <- smtpReceived{raw: string(raw), recipients: recipients}
				fmt.Fprint(conn, dataReply)
				if !strings.HasSuffix(dataReply, "\r\n") {
					return
				}
			case line == "QUIT\r\n":
				fmt.Fprint(conn, quitReply+"\r\n")
				return
			default:
				fmt.Fprint(conn, "500 unsupported\r\n")
			}
		}
	}()
	t.Cleanup(func() { ln.Close(); <-done })
	return SMTPConfig{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port}, messages
}

func smtpTestCertificate(t *testing.T, validHostname bool) (*tls.Config, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "synthetic Bridge"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage:    x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:    []string{"wrong.example.invalid"},
	}
	if validHostname {
		cert.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bridge-cert.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}, path
}
