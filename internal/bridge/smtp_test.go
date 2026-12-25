package bridge

import (
	"errors"
	"fmt"
	"net"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func TestSendTrustsOnlyExplicitBridgeCertificate(t *testing.T) {
	for _, trusted := range []bool{false, true} {
		t.Run(fmt.Sprint(trusted), func(t *testing.T) {
			serverTLS, certFile := smtpTestCertificate(t, true)
			cfg, _ := smtpTestServer(t, "221 bye", "250 accepted", serverTLS)
			if trusted {
				cfg.TLSCertFile = certFile
			}
			err := Send(cfg, SendInput{From: "sender@example.invalid", To: []string{"recipient@example.invalid"}, Body: "test"})
			if trusted && err != nil {
				t.Fatalf("explicitly trusted self-signed Bridge certificate rejected: %v", err)
			}
			if !trusted && err == nil {
				t.Fatal("untrusted certificate accepted")
			}
		})
	}
}

func TestSendExplicitTrustStillVerifiesHostname(t *testing.T) {
	serverTLS, certFile := smtpTestCertificate(t, false)
	cfg, _ := smtpTestServer(t, "221 bye", "250 accepted", serverTLS)
	cfg.TLSCertFile = certFile
	if err := Send(cfg, SendInput{From: "sender@example.invalid", To: []string{"recipient@example.invalid"}}); err == nil {
		t.Fatal("certificate for wrong host accepted")
	}
}

func TestSendExplicitTrustRequiresSTARTTLS(t *testing.T) {
	_, certFile := smtpTestCertificate(t, true)
	cfg, _ := smtpTestServer(t, "221 bye", "250 accepted")
	cfg.TLSCertFile = certFile
	if err := Send(cfg, SendInput{From: "sender@example.invalid", To: []string{"recipient@example.invalid"}}); err == nil {
		t.Fatal("explicit TLS trust silently downgraded to plaintext")
	}
}

func TestSendAcknowledgedDataSucceedsWhenQuitFails(t *testing.T) {
	cfg, received := smtpTestServer(t, "500 cannot quit", "250 accepted")
	err := Send(cfg, SendInput{From: "sender@example.invalid", To: []string{"recipient@example.invalid"}, Subject: "synthetic acceptance", Body: "test"})
	if err != nil {
		t.Fatalf("server accepted DATA, but Send returned a resendable failure: %v", err)
	}
	if raw := (<-received).raw; !strings.Contains(raw, "Subject: synthetic acceptance") {
		t.Fatalf("wrong accepted message: %q", raw)
	}
}

func TestSendEnvelopeOverridePreservesVisibleRecipients(t *testing.T) {
	cfg, received := smtpTestServer(t, "221 bye", "250 accepted")
	err := Send(cfg, SendInput{From: "self@example.invalid", To: []string{"intended@example.invalid"}, EnvelopeTo: []string{"self@example.invalid"}, Subject: "draft", Body: "test"})
	if err != nil {
		t.Fatal(err)
	}
	message := <-received
	if len(message.recipients) != 1 || message.recipients[0] != "<self@example.invalid>" {
		t.Fatalf("wrong delivery recipients: %#v", message.recipients)
	}
	if !strings.Contains(message.raw, "To: intended@example.invalid\n") {
		t.Fatalf("visible draft recipients were replaced: %q", message.raw)
	}
}

func TestSendUnacknowledgedDataReturnsError(t *testing.T) {
	cfg, _ := smtpTestServer(t, "221 bye", "")
	if err := Send(cfg, SendInput{From: "sender@example.invalid", To: []string{"recipient@example.invalid"}, Body: "test"}); !errors.Is(err, ErrSMTPDataUncertain) {
		t.Fatalf("missing final DATA acknowledgement: %v", err)
	}
}

func TestValidateMessageHeadersRejectsAddressLineInjection(t *testing.T) {
	for _, tc := range []struct {
		from string
		to   []string
	}{
		{from: "self@example.invalid\r\nBcc: hidden@example.invalid"},
		{to: []string{"intended@example.invalid\nBcc: hidden@example.invalid"}},
	} {
		if err := ValidateMessageHeaders(tc.from, tc.to, "ordinary subject", nil); err == nil {
			t.Fatal("address header injection accepted")
		}
	}
	if err := ValidateMessageHeaders("self@example.invalid", []string{"intended@example.invalid"}, "ordinary subject", map[string]string{"In-Reply-To": "<id@example.invalid>"}); err != nil {
		t.Fatalf("valid headers rejected: %v", err)
	}
}

func TestSendRejectedDataReturnsError(t *testing.T) {
	for _, code := range []int{451, 550} {
		cfg, _ := smtpTestServer(t, "221 bye", fmt.Sprintf("%d rejected", code))
		err := Send(cfg, SendInput{From: "sender@example.invalid", To: []string{"recipient@example.invalid"}, Body: "test"})
		var reply *textproto.Error
		if !errors.As(err, &reply) || reply.Code != code || errors.Is(err, ErrSMTPDataUncertain) {
			t.Fatalf("SMTP %d rejection: %v", code, err)
		}
	}
}

func TestSendHonorsTimeoutBeforeServerGreeting(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		// Bound the old behavior too, so a regression does not hang the suite.
		conn.SetReadDeadline(time.Now().Add(700 * time.Millisecond))
		var b [1]byte
		conn.Read(b[:])
	}()
	cfg := SMTPConfig{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Timeout: 40 * time.Millisecond}
	start := time.Now()
	err = Send(cfg, SendInput{From: "sender@example.invalid", To: []string{"recipient@example.invalid"}})
	elapsed := time.Since(start)
	ln.Close()
	<-done
	if err == nil {
		t.Fatal("server never greeted, but Send succeeded")
	}
	if elapsed > 400*time.Millisecond {
		t.Fatalf("configured 40ms timeout ignored: elapsed=%v err=%v", elapsed, err)
	}
}

func TestSendRejectsInjectedMessageHeaders(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input SendInput
	}{
		{"subject", SendInput{Subject: "innocent\r\nBcc: hidden@example.invalid"}},
		{"extra name", SendInput{ExtraHeaders: map[string]string{"X-Test\r\nBcc": "hidden@example.invalid"}}},
		{"extra value", SendInput{ExtraHeaders: map[string]string{"X-Test": "ok\n\nreplacement body"}}},
		{"colon in name", SendInput{ExtraHeaders: map[string]string{"X-Test: Bcc": "hidden@example.invalid"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, _ := smtpTestServer(t, "221 bye", "250 accepted")
			in := tc.input
			in.From, in.To = "sender@example.invalid", []string{"recipient@example.invalid"}
			if err := Send(cfg, in); err == nil {
				t.Fatal("SMTP accepted message with injected headers")
			}
		})
	}
}
