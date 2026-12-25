package bridge

import (
	"crypto/tls"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

func TestGreetingFirstAgainstImplicit(t *testing.T) {
	server, cert := smtpTestCertificate(t, true)
	cfg, _ := smtpFixture(t, "221 bye", "354 send data\r\n", "250 accepted\r\n", server, true)
	cfg.TLSCertFile = cert
	cfg.Timeout = 300 * time.Millisecond
	err := Send(cfg, SendInput{From: "a@example.invalid", To: []string{"b@example.invalid"}})
	var timeout net.Error
	if !errors.As(err, &timeout) || !timeout.Timeout() {
		t.Fatalf("expected greeting timeout, got %v", err)
	}
}

func TestImplicitSMTPDelivery(t *testing.T) {
	for _, name := range []string{"trusted", "untrusted", "wrong-host", "prepared-policy", "plain-peer", "lost-ack", "rejected", "old-tls"} {
		t.Run(name, func(t *testing.T) {
			server, cert := smtpTestCertificate(t, name != "wrong-host")
			if name == "old-tls" {
				server.MinVersion = tls.VersionTLS10
				server.MaxVersion = tls.VersionTLS11
			}
			reply := "250 accepted"
			if name == "lost-ack" {
				reply = ""
			}
			if name == "rejected" {
				reply = "550 rejected"
			}
			if name == "plain-peer" {
				server = nil
			}
			cfg, received := smtpFixture(t, "221 bye", "354 send data\r\n", reply+"\r\n", server, server != nil)
			cfg.Username, cfg.Password = "synthetic", "fixture"
			cfg.ImplicitTLS = true
			cfg.Timeout = time.Second
			if name != "untrusted" {
				cfg.TLSCertFile = cert
			}
			if name == "prepared-policy" {
				conf, err := bridgeTLSConfig("IMAP", cfg.Host, cert)
				if err != nil {
					t.Fatal(err)
				}
				cfg.TLSPolicy = &TLSPolicy{config: conf, certificateFile: cert}
				if err := os.Remove(cert); err != nil {
					t.Fatal(err)
				}
			}
			err := Send(cfg, SendInput{From: "a@example.invalid", To: []string{"b@example.invalid"}, Body: "synthetic"})
			switch name {
			case "trusted", "prepared-policy":
				if err != nil {
					t.Fatal(err)
				}
			case "rejected":
				if err == nil || errors.Is(err, ErrSMTPDataUncertain) {
					t.Fatal(err)
				}
			case "lost-ack":
				if !errors.Is(err, ErrSMTPDataUncertain) {
					t.Fatal(err)
				}
			default:
				if err == nil || errors.Is(err, ErrSMTPDataUncertain) || len(received) != 0 {
					t.Fatal("did not fail safely", err)
				}
				if name == "untrusted" || name == "wrong-host" {
					var certErr *tls.CertificateVerificationError
					if !errors.As(err, &certErr) {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

func TestDoctorDistinguishesTCPFromTLS(t *testing.T) {
	for _, tc := range []struct {
		name                string
		implicit, validHost bool
		detail              string
	}{
		{"mode mismatch", false, true, "smtp_implicit_tls"},
		{"wrong certificate", true, false, "Certificate verification failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, cert := smtpTestCertificate(t, tc.validHost)
			cfg, received := smtpFixture(t, "221 bye", "354 send data\r\n", "250 accepted\r\n", server, true)
			trust, err := bridgeTLSConfig("Bridge", cfg.Host, cert)
			if err != nil {
				t.Fatal(err)
			}
			tcp, status := checkTransport(cfg.Host, cfg.Port, 500*time.Millisecond, "smtp", cert, tc.implicit, trust)
			if !tcp.OK || status.OK || !strings.Contains(status.Detail, tc.detail) || len(received) != 0 {
				t.Fatalf("TCP %+v TLS %+v", tcp, status)
			}
		})
	}
}
