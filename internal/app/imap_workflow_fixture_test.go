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
	"sync"
	"testing"
	"time"
)

// workflowServer is a loopback-only IMAP peer. It never contacts a mail provider.
type workflowServer struct {
	mu                   sync.Mutex
	commands             []string
	appended             []string
	draftBox             string
	boxes                []string
	listRows             []string
	unavailableMailbox   string
	fetchFailure         bool
	listFailure          bool
	lowercaseSearch      bool
	searchUIDs           string
	numberFetches        bool
	appendFailure        bool
	appendCompletionLost bool
	deleteFailure        bool
	moveCompletionLost   bool
	missing              bool
	raw                  string
	rawByUID, flagsByUID map[string]string
	afterAppend          func()
}

// workflowOpenedMailbox checks the transcript for either IMAP selection mode.
func workflowOpenedMailbox(commands []string, mailbox string) bool {
	for _, command := range commands {
		_, rest, _ := strings.Cut(command, " ")
		verb, argument, _ := strings.Cut(rest, " ")
		if (verb == "SELECT" || verb == "EXAMINE") && (mailbox == "" || argument == strconv.Quote(mailbox)) {
			return true
		}
	}
	return false
}

func (s *workflowServer) snapshot() ([]string, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.commands...), append([]string(nil), s.appended...)
}
func newWorkflowServer(t *testing.T, s *workflowServer) imapTestEndpoint {
	t.Helper()
	cert := httptest.NewTLSServer(nil)
	tc := cert.TLS.Clone()
	cert.Close()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	if s.draftBox == "" {
		s.draftBox = "Drafts"
	}
	if s.raw == "" {
		s.raw = "From: sender@example.invalid\r\nTo: recipient@example.invalid\r\nSubject: original\r\nMessage-ID: <draft@example.invalid>\r\nIn-Reply-To: <parent@example.invalid>\r\nReferences: <root@example.invalid> <parent@example.invalid>\r\n\r\noriginal body"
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
				fmt.Fprint(c, "* OK synthetic\r\n")
				r := bufio.NewReader(c)
				fetchIndex := 0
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
					s.mu.Lock()
					s.commands = append(s.commands, strings.TrimSpace(line))
					s.mu.Unlock()
					switch cmd {
					case "STARTTLS":
						fmt.Fprintf(c, "%s OK tls\r\n", tag)
						c = tls.Server(c, tc)
						if c.(*tls.Conn).Handshake() != nil {
							return
						}
						r = bufio.NewReader(c)
					case "CAPABILITY":
						fmt.Fprintf(c, "* CAPABILITY IMAP4rev1 UIDPLUS MOVE\r\n%s OK capabilities\r\n", tag)
					case "LIST":
						if s.listFailure {
							fmt.Fprintf(c, "%s NO synthetic list failure\r\n", tag)
							continue
						}
						if len(s.listRows) > 0 {
							for _, row := range s.listRows {
								fmt.Fprint(c, row+"\r\n")
							}
						} else {
							fmt.Fprintf(c, "* LIST (\\Drafts) \"/\" %q\r\n", s.draftBox)
							for _, b := range s.boxes {
								fmt.Fprintf(c, "* LIST () \"/\" %q\r\n", b)
							}
						}
						fmt.Fprintf(c, "%s OK listed\r\n", tag)
					case "SELECT", "EXAMINE":
						if s.unavailableMailbox != "" && strings.TrimSpace(strings.TrimPrefix(line, tag+" "+cmd+" ")) == strconv.Quote(s.unavailableMailbox) {
							fmt.Fprintf(c, "%s NO mailbox unavailable\r\n", tag)
						} else {
							fmt.Fprintf(c, "%s OK opened\r\n", tag)
						}
					case "UID":
						switch fields[2] {
						case "SEARCH":
							response := "SEARCH"
							if s.lowercaseSearch {
								response = "search"
							}
							uids := s.searchUIDs
							if uids == "" {
								uids = "41"
							}
							fmt.Fprintf(c, "* %s %s\r\n%s OK searched\r\n", response, uids, tag)
						case "FETCH":
							if s.fetchFailure {
								fmt.Fprintf(c, "%s NO synthetic fetch failure\r\n", tag)
							} else if s.missing || fields[3] == "404" {
								fmt.Fprintf(c, "%s OK absent\r\n", tag)
							} else {
								s.mu.Lock()
								raw := s.raw
								if override, ok := s.rawByUID[fields[3]]; ok {
									raw = override
								}
								if s.numberFetches {
									fetchIndex++
									raw = fmt.Sprintf("Subject: row %d\r\n\r\nbody %d", fetchIndex, fetchIndex)
								}
								s.mu.Unlock()
								if strings.Contains(line, "BODY.PEEK[HEADER.FIELDS (FROM TO SUBJECT MESSAGE-ID REFERENCES)]") {
									headers := followUpFixtureHeaders(raw)
									fmt.Fprintf(c, "* 1 FETCH (BODY[HEADER.FIELDS (FROM TO SUBJECT MESSAGE-ID REFERENCES)] {%d}\r\n%s UID %s)\r\n%s OK fetched\r\n", len(headers), headers, fields[3], tag)
									continue
								}
								fmt.Fprintf(c, "* 1 FETCH (UID %s FLAGS (%s) BODY[] {%d}\r\n%s\r\n)\r\n%s OK fetched\r\n", fields[3], s.flagsByUID[fields[3]], len(raw), raw, tag)
							}
						case "MOVE":
							if s.moveCompletionLost {
								return // The synthetic MOVE executes, but its tagged reply is lost.
							}
							fmt.Fprintf(c, "%s OK moved\r\n", tag)
						default:
							if s.deleteFailure && fields[2] == "STORE" {
								fmt.Fprintf(c, "%s NO deletion rejected\r\n", tag)
							} else {
								fmt.Fprintf(c, "%s OK done\r\n", tag)
							}
						}
					case "APPEND":
						if s.appendFailure {
							fmt.Fprintf(c, "%s NO append rejected\r\n", tag)
							continue
						}
						n, e := strconv.Atoi(strings.Trim(fields[len(fields)-1], "{}"))
						if e != nil {
							return
						}
						fmt.Fprint(c, "+ ready\r\n")
						data := make([]byte, n+2)
						if _, e := io.ReadFull(r, data); e != nil {
							return
						}
						s.mu.Lock()
						s.appended = append(s.appended, string(data[:n]))
						uid := 90 + len(s.appended)
						s.mu.Unlock()
						if s.afterAppend != nil {
							s.afterAppend()
						}
						if s.appendCompletionLost {
							return
						}
						fmt.Fprintf(c, "%s OK [APPENDUID 123 %d] appended\r\n", tag, uid)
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
	return imapTestEndpoint{port: l.Addr().(*net.TCPAddr).Port, certificate: tc.Certificates[0].Certificate[0]}
}

// Preserve folded header lines and omit all body bytes, as Bridge would.
func followUpFixtureHeaders(raw string) string {
	headers, _, _ := strings.Cut(raw, "\r\n\r\n")
	var out strings.Builder
	keep := false
	for line := range strings.SplitSeq(headers, "\r\n") {
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			name, _, _ := strings.Cut(line, ":")
			switch strings.ToLower(name) {
			case "from", "to", "subject", "message-id", "references":
				keep = true
			default:
				keep = false
			}
		}
		if keep {
			out.WriteString(line + "\r\n")
		}
	}
	out.WriteString("\r\n")
	return out.String()
}
