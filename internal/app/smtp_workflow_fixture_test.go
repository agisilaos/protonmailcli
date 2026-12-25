package app

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"net"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"protonmailcli/internal/config"
)

func captureWorkflowSMTP(t *testing.T, args []string) func() []string {
	return captureWorkflowSMTPWithCompletion(t, args, true)
}

func captureWorkflowSMTPWithCompletion(t *testing.T, args []string, acknowledge bool) func() []string {
	t.Helper()
	reply := ""
	if acknowledge {
		reply = "250 accepted"
	}
	return captureWorkflowSMTPWithReplies(t, args, reply)
}

func captureWorkflowSMTPWithReplies(t *testing.T, args []string, firstReply string, laterReplies ...string) func() []string {
	t.Helper()
	replies := append([]string{firstReply}, laterReplies...)
	// httptest peers share the fixture certificate trusted by imapCommandArgs.
	certificate := httptest.NewTLSServer(nil)
	serverTLS := certificate.TLS.Clone()
	certificate.Close()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	var mu sync.Mutex
	var messages []string
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	cfg.Bridge.SMTPPort = l.Addr().(*net.TCPAddr).Port
	if err := config.Save(args[2], cfg); err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				c.SetDeadline(time.Now().Add(3 * time.Second))
				if cfg.Bridge.SMTPImplicitTLS {
					c = tls.Server(c, serverTLS)
				}
				fmt.Fprint(c, "220 synthetic\r\n")
				r := bufio.NewReader(c)
				tlsStarted := cfg.Bridge.SMTPImplicitTLS
				for {
					line, e := r.ReadString('\n')
					if e != nil {
						return
					}
					switch strings.Fields(line)[0] {
					case "EHLO":
						if tlsStarted {
							fmt.Fprint(c, "250-synthetic\r\n250 AUTH PLAIN\r\n")
						} else {
							fmt.Fprint(c, "250-synthetic\r\n250 STARTTLS\r\n")
						}
					case "STARTTLS":
						fmt.Fprint(c, "220 ready for TLS\r\n")
						tlsConn := tls.Server(c, serverTLS)
						if err := tlsConn.Handshake(); err != nil {
							return
						}
						c, r, tlsStarted = tlsConn, bufio.NewReader(tlsConn), true
					case "AUTH":
						fmt.Fprint(c, "235 authenticated\r\n")
					case "DATA":
						fmt.Fprint(c, "354 ready\r\n")
						var b strings.Builder
						for {
							line, e = r.ReadString('\n')
							if e != nil {
								return
							}
							if line == ".\r\n" {
								break
							}
							b.WriteString(line)
						}
						mu.Lock()
						messages = append(messages, b.String())
						reply := replies[min(len(messages)-1, len(replies)-1)]
						mu.Unlock()
						if reply == "" {
							return
						}
						fmt.Fprint(c, reply+"\r\n")
					case "QUIT":
						fmt.Fprint(c, "221 bye\r\n")
						return
					default:
						fmt.Fprint(c, "250 OK\r\n")
					}
				}
			}(c)
		}
	}()
	return func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), messages...) }
}

func enableImplicitSMTP(t *testing.T, args []string) {
	t.Helper()
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	cfg.Bridge.SMTPImplicitTLS = true
	if err := config.Save(args[2], cfg); err != nil {
		t.Fatal(err)
	}
}
