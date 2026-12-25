package bridge

import (
	"errors"
	"fmt"
	"net/textproto"
	"strings"
	"testing"
)

func TestSendCodeOnlyFinalDataReplies(t *testing.T) {
	for _, tc := range []struct {
		reply string
		code  int
	}{
		{"250", 250}, {"250 ", 250}, {"451", 451}, {"550", 550},
		{"250-first line\r\n250", 250}, {"451-first line\r\n451", 451},
	} {
		t.Run(tc.reply, func(t *testing.T) {
			cfg, received := smtpTestServer(t, "221 bye", tc.reply)
			err := Send(cfg, SendInput{From: "sender@example.invalid", To: []string{"recipient@example.invalid"}, Body: "first\n.leading\nlast"})
			if tc.code == 250 {
				if err != nil {
					t.Fatalf("code-only acceptance was not confirmed: %v", err)
				}
			} else {
				var reply *textproto.Error
				if !errors.As(err, &reply) || reply.Code != tc.code || errors.Is(err, ErrSMTPDataUncertain) {
					t.Fatalf("code-only rejection became uncertain: %v", err)
				}
			}
			if message := <-received; !strings.Contains(message.raw, "\n.leading\n") {
				t.Fatalf("changed SMTP dot encoding: %q", message.raw)
			}
		})
	}
}

func TestSendMalformedFinalDataRepliesRemainUncertain(t *testing.T) {
	for _, reply := range []string{"250x", "451x", "25", "999", "250-first\r\n451 rejected", "250-first\r\n250x"} {
		t.Run(reply, func(t *testing.T) {
			cfg, _ := smtpTestServer(t, "221 bye", reply)
			err := Send(cfg, SendInput{From: "sender@example.invalid", To: []string{"recipient@example.invalid"}, Body: "fixture"})
			if !errors.Is(err, ErrSMTPDataUncertain) {
				t.Fatalf("malformed final response became definite: %v", err)
			}
		})
	}
}

func TestSendCodeOnlyDataChallenge(t *testing.T) {
	for _, challenge := range []string{"354", "354 ", "354-ready\r\n354"} {
		t.Run(challenge, func(t *testing.T) {
			cfg, received := smtpTestServerWithDataChallenge(t, "221 bye", challenge, "250")
			if err := Send(cfg, SendInput{From: "sender@example.invalid", To: []string{"recipient@example.invalid"}, Body: "fixture"}); err != nil {
				t.Fatalf("code-only DATA challenge rejected: %v", err)
			}
			if message := <-received; !strings.Contains(message.raw, "fixture") {
				t.Fatalf("missing message body: %q", message.raw)
			}
		})
	}
}

func TestSendDataChallengeFailureIsNotDeliveryUncertainty(t *testing.T) {
	for _, challenge := range []string{"451", "354x"} {
		t.Run(challenge, func(t *testing.T) {
			cfg, received := smtpTestServerWithDataChallenge(t, "221 bye", challenge, "250")
			err := Send(cfg, SendInput{From: "sender@example.invalid", To: []string{"recipient@example.invalid"}, Body: "fixture"})
			if err == nil || errors.Is(err, ErrSMTPDataUncertain) {
				t.Fatalf("pre-body error classified as delivery uncertainty: %v", err)
			}
			if challenge == "451" {
				var reply *textproto.Error
				if !errors.As(err, &reply) || reply.Code != 451 {
					t.Fatalf("lost explicit rejection code: %v", err)
				}
			}
			select {
			case message := <-received:
				t.Fatalf("sent body after rejected challenge: %q", message.raw)
			default:
			}
		})
	}
}

func TestSendRequiresCompleteFinalSMTPReplyLine(t *testing.T) {
	for _, reply := range []string{"250", "451", "550", "250\r", "250\n", "451\n", "250-first\r\n250"} {
		t.Run(fmt.Sprintf("%q", reply), func(t *testing.T) {
			cfg, received := smtpTestServerWithRawDataReplies(t, "221 bye", "354\r\n", reply)
			err := Send(cfg, SendInput{From: "sender@example.invalid", To: []string{"recipient@example.invalid"}, Body: "fixture"})
			if !errors.Is(err, ErrSMTPDataUncertain) {
				t.Fatalf("unterminated final reply became definitive: %v", err)
			}
			if message := <-received; !strings.Contains(message.raw, "fixture") {
				t.Fatalf("missing received body: %q", message.raw)
			}
		})
	}
}

func TestSendRequiresCompleteSMTPChallengeLine(t *testing.T) {
	for _, challenge := range []string{"354", "354\r", "354\n", "354-first\r\n354"} {
		t.Run(fmt.Sprintf("%q", challenge), func(t *testing.T) {
			cfg, received := smtpTestServerWithRawDataReplies(t, "221 bye", challenge, "250\r\n")
			err := Send(cfg, SendInput{From: "sender@example.invalid", To: []string{"recipient@example.invalid"}, Body: "fixture"})
			if err == nil || errors.Is(err, ErrSMTPDataUncertain) {
				t.Fatalf("unterminated challenge was accepted: %v", err)
			}
			select {
			case message := <-received:
				t.Fatalf("body sent after incomplete challenge: %q", message.raw)
			default:
			}
		})
	}
}

func TestSMTPAcceptanceAcrossTLSModes(t *testing.T) {
	for _, mode := range []string{"STARTTLS", "implicit"} {
		for _, tc := range []struct {
			name, reply string
			uncertain   bool
		}{
			{"accepted despite failed QUIT", "250 accepted\r\n", false},
			{"truncated acceptance", "250 accepted", true},
		} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				server, cert := smtpTestCertificate(t, true)
				implicit := mode == "implicit"
				cfg, received := smtpFixture(t, "500 cannot quit", "354 send data\r\n", tc.reply, server, implicit)
				cfg.TLSCertFile, cfg.ImplicitTLS = cert, implicit
				if implicit {
					cfg.Username, cfg.Password = "synthetic", "fixture"
				}
				err := Send(cfg, SendInput{From: "a@example.invalid", To: []string{"b@example.invalid"}, Body: "synthetic"})
				if tc.uncertain {
					if !errors.Is(err, ErrSMTPDataUncertain) {
						t.Fatalf("want uncertain delivery, got %v", err)
					}
				} else if err != nil {
					t.Fatalf("accepted delivery returned %v", err)
				}
				if len(received) != 1 {
					t.Fatal("server did not receive DATA")
				}
			})
		}
	}
}
