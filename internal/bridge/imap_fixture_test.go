package bridge

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// runIMAPExchange exercises the public client methods against a disposable wire peer.
func runIMAPExchange(t *testing.T, run func(*IMAPClient) error, reply func(string, string) string) (error, []string) {
	t.Helper()
	conn, peer := net.Pipe()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	_ = peer.SetDeadline(time.Now().Add(2 * time.Second))
	commands := make(chan []string, 1)
	go func() {
		defer peer.Close()
		var seen []string
		defer func() { commands <- seen }()
		reader := bufio.NewReader(peer)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
			seen = append(seen, line)
			tag, command, _ := strings.Cut(line, " ")
			response := ""
			if reply != nil {
				response = reply(tag, command)
			}
			if response == "" && command == `LIST "" "*"` {
				response = "* LIST () NIL Drafts\r\n" + tag + " OK listed\r\n"
			}
			if response == "" {
				response = tag + " OK done\r\n"
			}
			if _, err := io.WriteString(peer, response); err != nil {
				return
			}
		}
	}()
	c := &IMAPClient{conn: conn, r: bufio.NewReader(conn), w: bufio.NewWriter(conn), tag: 1, timeout: time.Second}
	err := run(c)
	_ = conn.Close()
	return err, <-commands
}

func syntheticMessageReply(raw string) func(string, string) string {
	return func(tag, command string) string {
		switch {
		case strings.HasPrefix(command, "UID SEARCH "):
			return "* SEARCH 41\r\n" + tag + " OK searched\r\n"
		case strings.HasPrefix(command, "UID FETCH "):
			return fmt.Sprintf("* 1 FETCH (UID 41 FLAGS () BODY[] {%d}\r\n%s)\r\n%s OK fetched\r\n", len(raw), raw, tag)
		default:
			return ""
		}
	}
}
