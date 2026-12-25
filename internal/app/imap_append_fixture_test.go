package app

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"protonmailcli/internal/bridge"
)

func draftIMAPServer(t *testing.T, behavior string) (imapTestEndpoint, *atomic.Int32) {
	t.Helper()
	cert := httptest.NewTLSServer(nil)
	tc := cert.TLS.Clone()
	cert.Close()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	count := new(atomic.Int32)
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				c.SetDeadline(time.Now().Add(3 * time.Second))
				fmt.Fprint(c, "* OK synthetic\r\n")
				r := bufio.NewReader(c)
				for {
					line, e := r.ReadString('\n')
					if e != nil {
						return
					}
					fields := strings.Fields(line)
					if len(fields) < 2 {
						return
					}
					tag, cmd := fields[0], fields[1]
					switch cmd {
					case "STARTTLS":
						fmt.Fprintf(c, "%s OK tls\r\n", tag)
						c = tls.Server(c, tc)
						if c.(*tls.Conn).Handshake() != nil {
							return
						}
						r = bufio.NewReader(c)
					case "LIST":
						fmt.Fprintf(c, "* LIST () NIL Drafts\r\n%s OK listed\r\n", tag)
					case "UID":
						if len(fields) > 2 && fields[2] == "SEARCH" {
							if behavior == "fetch-failure" {
								fmt.Fprint(c, "* SEARCH 41\r\n")
							} else {
								fmt.Fprint(c, "* SEARCH\r\n")
							}
							fmt.Fprintf(c, "%s OK searched\r\n", tag)
						} else if len(fields) > 2 && fields[2] == "FETCH" && behavior == "fetch-failure" {
							fmt.Fprintf(c, "%s NO synthetic fetch failure\r\n", tag)
						} else {
							fmt.Fprintf(c, "%s OK done\r\n", tag)
						}
					case "APPEND":
						if behavior == "reject" {
							fmt.Fprintf(c, "%s NO rejected before literal\r\n", tag)
							continue
						}
						n, e := strconv.Atoi(strings.Trim(fields[len(fields)-1], "{}"))
						if e != nil {
							return
						}
						fmt.Fprint(c, "+ ready\r\n")
						if _, e = io.CopyN(io.Discard, r, int64(n+2)); e != nil {
							return
						}
						number := count.Add(1)
						if behavior == "hold" {
							time.Sleep(3 * time.Second)
							return
						}
						if behavior == "confirmed" || (behavior == "mixed" && number == 1) {
							fmt.Fprintf(c, "%s OK [APPENDUID 123 %d] appended\r\n", tag, number)
							continue
						}
						if behavior == "lost-completion" {
							return
						}
						fmt.Fprintf(c, "%s OK appended\r\n", tag)
					case "LOGOUT":
						fmt.Fprintf(c, "%s OK bye\r\n", tag)
						return
					default:
						fmt.Fprintf(c, "%s OK done\r\n", tag)
					}
				}
			}(c)
		}
	}()
	return imapTestEndpoint{port: l.Addr().(*net.TCPAddr).Port, certificate: tc.Certificates[0].Certificate[0]}, count
}

type fakeIMAPDraftClient struct {
	appendErr    error
	appendUID    string
	draftMailbox string
	searchUIDs   map[string][]string
	moved        bool
}

func (f *fakeIMAPDraftClient) TLSPolicy() *bridge.TLSPolicy { return nil }

func (f *fakeIMAPDraftClient) AppendDraft(raw string) (string, error) {
	if f.appendErr != nil {
		return "", f.appendErr
	}
	if f.appendUID == "" {
		return "1", nil
	}
	return f.appendUID, nil
}

func (f *fakeIMAPDraftClient) ExamineDraftDestination() error { return nil }

func (f *fakeIMAPDraftClient) DraftMailboxName() (string, error) {
	if f.draftMailbox == "" {
		return "Drafts", nil
	}
	return f.draftMailbox, nil
}

func (f *fakeIMAPDraftClient) SearchUIDs(mailbox, _ string) ([]string, error) {
	if f.searchUIDs == nil {
		return []string{}, nil
	}
	return f.searchUIDs[mailbox], nil
}

func (f *fakeIMAPDraftClient) MoveUID(string, string, string) error {
	f.moved = true
	return nil
}

func (f *fakeIMAPDraftClient) Close() error { return nil }
