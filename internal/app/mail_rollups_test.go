package app

import (
	"os"
	"strings"
	"testing"
)

const rollupState = `{
  "auth": {
    "loggedIn": true,
    "username": "sample@example.invalid"
  },
  "messages": {
    "m1": {
      "id": "m1",
      "subject": "Checklist",
      "body": "Hi\r\nα: (https://Docs.Example.invalid:8443/a/Blue%20Sky/Note.PDF?id=7&id=8&utm_source=team+news&empty=#top).\n> http://192.0.2.1/\nhttps://[2001:db8::1]:443/api/?q=a%2Bb\nhttp://shop.example.invalid/a/feed.xml https://docs.example.invalid/help\nhttps://docs.example.invalid/help https://docs.example.invalid/help#more\n# Launch\n- [ ] TODO: Review {{name}}!\n- [x] Done\n1. Visit\n  * extra\n~~~go\n\tbuild()  \n~~~\nOwner: team@example.invalid\n>> earlier\n>\nOK\nOK\n-- \nP.S. Thanks!",
      "tags": [
        "Team",
        "TEAM"
      ],
      "sentAt": "2026-03-01T10:00:00Z"
    },
    "m2": {
      "id": "m2",
      "subject": "Quiet",
      "body": "- [ ] Review\nhttps://docs.example.invalid/help",
      "tags": [
        "Team",
        "Ops"
      ],
      "sentAt": "2026-03-03T10:00:00Z"
    },
    "m3": {
      "id": "m3",
      "subject": "Done",
      "tags": [
        "News"
      ],
      "sentAt": "2026-03-02T10:00:00Z",
      "body": "- [x] Sent"
    }
  }
}`

func TestMailRollups(t *testing.T) {
	c := viewFixture(t)
	if err := os.WriteFile(c.state, []byte(rollupState), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ command, path, want string }{
		{"search messages --report url-host", "groups", "[{\"key\": \"docs.example.invalid\", \"count\": 2}, {\"key\": \"192.0.2.1\", \"count\": 1}, {\"key\": \"2001:db8::1\", \"count\": 1}, {\"key\": \"shop.example.invalid\", \"count\": 1}]"},
		{"search messages --report url-origin", "groups", "[{\"key\": \"https://docs.example.invalid\", \"count\": 2}, {\"key\": \"http://192.0.2.1\", \"count\": 1}, {\"key\": \"http://shop.example.invalid\", \"count\": 1}, {\"key\": \"https://[2001:db8::1]:443\", \"count\": 1}, {\"key\": \"https://docs.example.invalid:8443\", \"count\": 1}]"},
		{"search messages --report url-scheme", "groups", "[{\"key\": \"https\", \"count\": 2}, {\"key\": \"http\", \"count\": 1}]"},
		{"search messages --report url-port", "groups", "[{\"key\": \"443\", \"count\": 2}, {\"key\": \"80\", \"count\": 1}, {\"key\": \"8443\", \"count\": 1}]"},
		{"search messages --report url-extension", "groups", "[{\"key\": \"pdf\", \"count\": 1}, {\"key\": \"xml\", \"count\": 1}]"},
		{"search messages --report url-filename", "groups", "[{\"key\": \"help\", \"count\": 2}, {\"key\": \"Note.PDF\", \"count\": 1}, {\"key\": \"feed.xml\", \"count\": 1}]"},
		{"search messages --report url-key", "groups", "[{\"key\": \"empty\", \"count\": 1}, {\"key\": \"id\", \"count\": 1}, {\"key\": \"q\", \"count\": 1}, {\"key\": \"utm_source\", \"count\": 1}]"},
		{"search messages --report url-section", "groups", "[{\"key\": \"help\", \"count\": 2}, {\"key\": \"a\", \"count\": 1}, {\"key\": \"api\", \"count\": 1}]"},
		{"search messages --report url-host-kind", "groups", "[{\"key\": \"name\", \"count\": 2}, {\"key\": \"ipv4\", \"count\": 1}, {\"key\": \"ipv6\", \"count\": 1}]"},
		{"search messages --report url-volume", "groups", "[{\"key\": \"0\", \"count\": 1}, {\"key\": \"1\", \"count\": 1}, {\"key\": \"6-10\", \"count\": 1}]"},
		{"search messages --report url-sources", "groups", "[{\"key\": \"current\", \"count\": 2}, {\"key\": \"quoted\", \"count\": 1}]"},
		{"search messages --report url-host-count", "groups", "[{\"key\": \"0\", \"count\": 1}, {\"key\": \"1\", \"count\": 1}, {\"key\": \"4\", \"count\": 1}]"},
		{"search messages --report line-label", "groups", "[{\"key\": \"Owner\", \"count\": 1}, {\"key\": \"\u03b1\", \"count\": 1}]"},
		{"search messages --report heading-level", "groups", "[{\"key\": \"1\", \"count\": 1}]"},
		{"search messages --report quote-level", "groups", "[{\"key\": \"1\", \"count\": 1}, {\"key\": \"2\", \"count\": 1}]"},
		{"search messages --report task-status", "groups", "[{\"key\": \"closed\", \"count\": 1}, {\"key\": \"mixed\", \"count\": 1}, {\"key\": \"open\", \"count\": 1}]"},
		{"search messages --report open-tasks", "groups", "[{\"key\": \"1\", \"count\": 2}, {\"key\": \"0\", \"count\": 1}]"},
		{"search messages --report list-style", "groups", "[{\"key\": \"bullet\", \"count\": 3}, {\"key\": \"numbered\", \"count\": 1}]"},
		{"search messages --report code-fence", "groups", "[{\"key\": \"tilde\", \"count\": 1}]"},
		{"search messages --report line-repeat", "groups", "[{\"key\": \"none\", \"count\": 2}, {\"key\": \"adjacent\", \"count\": 1}]"},
		{"search messages --match tag=team --report tag --group-fields line-exclamation --top 1", "groups.0.line-exclamation", "2"},
		{"search messages --match tag=team --report tag --group-fields line-link --top 1", "groups.0.line-link", "6"},
		{"search messages --match tag=team --report tag --group-fields line-address --top 1", "groups.0.line-address", "1"},
		{"search messages --match tag=team --report tag --group-fields line-placeholder --top 1", "groups.0.line-placeholder", "1"},
		{"search messages --match tag=team --report tag --group-fields line-todo --top 1", "groups.0.line-todo", "1"},
		{"search messages --match tag=team --report tag --group-fields line-numbered --top 1", "groups.0.line-numbered", "1"},
		{"search messages --match tag=team --report tag --group-fields line-unchecked --top 1", "groups.0.line-unchecked", "2"},
		{"search messages --match tag=team --report tag --group-fields line-checked --top 1", "groups.0.line-checked", "1"},
		{"search messages --match tag=team --report tag --group-fields line-heading --top 1", "groups.0.line-heading", "1"},
		{"search messages --match tag=team --report tag --group-fields line-fence --top 1", "groups.0.line-fence", "2"},
		{"search messages --match tag=team --report tag --group-fields line-signature --top 1", "groups.0.line-signature", "1"},
		{"search messages --match tag=team --report tag --group-fields line-after-signature --top 1", "groups.0.line-after-signature", "1"},
		{"search messages --match tag=team --report tag --group-fields line-postscript --top 1", "groups.0.line-postscript", "1"},
		{"search messages --match tag=team --report tag --group-fields line-nested --top 1", "groups.0.line-nested", "1"},
		{"search messages --match tag=team --report tag --group-fields line-quote-empty --top 1", "groups.0.line-quote-empty", "1"},
		{"search messages --match tag=team --report tag --group-fields line-quote-start --top 1", "groups.0.line-quote-start", "2"},
		{"search messages --match tag=team --report tag --group-fields line-indented --top 1", "groups.0.line-indented", "2"},
		{"search messages --match tag=team --report tag --group-fields line-tab --top 1", "groups.0.line-tab", "1"},
		{"search messages --match tag=team --report tag --group-fields line-trailing --top 1", "groups.0.line-trailing", "1"},
		{"search messages --match tag=team --report tag --group-fields line-crlf --top 1", "groups.0.line-crlf", "1"},
		{"search messages --match tag=team --report tag --group-fields line-unterminated --top 1", "groups.0.line-unterminated", "2"},
		{"search messages --match tag=team --report tag --group-fields line-non-ascii --top 1", "groups.0.line-non-ascii", "1"},
		{"search messages --match tag=team --report tag --group-fields line-caps --top 1", "groups.0.line-caps", "2"},
		{"search messages --match tag=team --report tag --group-fields line-label --top 1", "groups.0.line-label", "2"},
		{"search messages --match tag=team --report tag --group-fields line-parentheses --top 1", "groups.0.line-parentheses", "2"},
		{"search messages --match tag=team --report tag --group-fields line-brackets --top 1", "groups.0.line-brackets", "4"},
		{"search messages --match tag=team --report tag --group-fields line-repeated --top 1", "groups.0.line-repeated", "2"},
		{"search messages --match tag=team --report tag --group-fields line-repeat-copy --top 1", "groups.0.line-repeat-copy", "1"},
		{"search messages --match tag=team --report tag --group-fields line-adjacent-repeat --top 1", "groups.0.line-adjacent-repeat", "1"},
		{"search messages --match tag=team --report tag --group-fields line-number --top 1", "groups.0.line-number", "4"},
		{"search messages --match tag=team --report tag --group-fields url-https --top 1", "groups.0.url-https", "6"},
		{"search messages --match tag=team --report tag --group-fields url-http --top 1", "groups.0.url-http", "2"},
		{"search messages --match tag=team --report tag --group-fields url-ip --top 1", "groups.0.url-ip", "2"},
		{"search messages --match tag=team --report tag --group-fields url-ipv4 --top 1", "groups.0.url-ipv4", "1"},
		{"search messages --match tag=team --report tag --group-fields url-ipv6 --top 1", "groups.0.url-ipv6", "1"},
		{"search messages --match tag=team --report tag --group-fields url-explicit-port --top 1", "groups.0.url-explicit-port", "2"},
		{"search messages --match tag=team --report tag --group-fields url-custom-port --top 1", "groups.0.url-custom-port", "1"},
		{"search messages --match tag=team --report tag --group-fields url-root --top 1", "groups.0.url-root", "1"},
		{"search messages --match tag=team --report tag --group-fields url-directory --top 1", "groups.0.url-directory", "1"},
		{"search messages --match tag=team --report tag --group-fields url-extension --top 1", "groups.0.url-extension", "2"},
		{"search messages --match tag=team --report tag --group-fields url-query --top 1", "groups.0.url-query", "2"},
		{"search messages --match tag=team --report tag --group-fields url-fragment --top 1", "groups.0.url-fragment", "2"},
		{"search messages --match tag=team --report tag --group-fields url-campaign --top 1", "groups.0.url-campaign", "1"},
		{"search messages --match tag=team --report tag --group-fields url-quoted --top 1", "groups.0.url-quoted", "1"},
		{"search messages --match tag=team --report tag --group-fields url-escaped-path --top 1", "groups.0.url-escaped-path", "1"},
		{"search messages --match tag=team --report tag --group-fields url-escaped-query --top 1", "groups.0.url-escaped-query", "1"},
		{"search messages --match tag=team --report tag --group-fields url-repeated-key --top 1", "groups.0.url-repeated-key", "1"},
		{"search messages --match tag=team --report tag --group-fields url-empty-value --top 1", "groups.0.url-empty-value", "1"},
		{"search messages --match tag=team --report tag --group-fields url-multi-key --top 1", "groups.0.url-multi-key", "1"},
		{"search messages --match tag=team --report tag --group-fields url-no-port --top 1", "groups.0.url-no-port", "6"},
		{"search messages --match tag=team --report tag --group-fields urls --top 1", "groups.0.urls", "8"},
		{"search messages --match tag=team --report tag --group-fields url-hosts --top 1", "groups.0.url-hosts", "5"},
		{"search messages --match tag=team --report tag --group-fields url-params --top 1", "groups.0.url-params", "5"},
		{"search messages --match tag=team --report tag --group-fields url-repeats --top 1", "groups.0.url-repeats", "1"},
		{"search messages --match tag=team --report tag --group-fields max-urls --top 1", "groups.0.max-urls", "7"},
		{"search messages --match tag=team --report tag --group-fields max-url-hosts --top 1", "groups.0.max-url-hosts", "4"},
		{"search messages --match tag=team --report tag --group-fields max-url-depth --top 1", "groups.0.max-url-depth", "3"},
		{"search messages --match tag=team --report tag --group-fields max-url-params --top 1", "groups.0.max-url-params", "4"},
		{"search messages --match tag=team --report tag --group-fields max-open-tasks --top 1", "groups.0.max-open-tasks", "1"},
		{"search messages --match tag=team --report tag --group-fields max-line-repeat --top 1", "groups.0.max-line-repeat", "2"},
		{"search messages --report tag --group-fields urls,first,last --group-match key=team", "groups", "[{\"key\": \"team\", \"count\": 2, \"urls\": 8, \"first\": \"2026-03-01T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-match prefix=ne", "groups", "[{\"key\": \"news\", \"count\": 1, \"urls\": 0, \"first\": \"2026-03-02T10:00:00Z\", \"last\": \"2026-03-02T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-match suffix=ps", "groups", "[{\"key\": \"ops\", \"count\": 1, \"urls\": 1, \"first\": \"2026-03-03T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-match contains=ea", "groups", "[{\"key\": \"team\", \"count\": 2, \"urls\": 8, \"first\": \"2026-03-01T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-match regex=^[no]", "groups", "[{\"key\": \"news\", \"count\": 1, \"urls\": 0, \"first\": \"2026-03-02T10:00:00Z\", \"last\": \"2026-03-02T10:00:00Z\"}, {\"key\": \"ops\", \"count\": 1, \"urls\": 1, \"first\": \"2026-03-03T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-match min=urls:2", "groups", "[{\"key\": \"team\", \"count\": 2, \"urls\": 8, \"first\": \"2026-03-01T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-match max=urls:1", "groups", "[{\"key\": \"news\", \"count\": 1, \"urls\": 0, \"first\": \"2026-03-02T10:00:00Z\", \"last\": \"2026-03-02T10:00:00Z\"}, {\"key\": \"ops\", \"count\": 1, \"urls\": 1, \"first\": \"2026-03-03T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-match eq=urls:1", "groups", "[{\"key\": \"ops\", \"count\": 1, \"urls\": 1, \"first\": \"2026-03-03T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-match above=urls:count", "groups", "[{\"key\": \"team\", \"count\": 2, \"urls\": 8, \"first\": \"2026-03-01T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-match below=urls:count", "groups", "[{\"key\": \"news\", \"count\": 1, \"urls\": 0, \"first\": \"2026-03-02T10:00:00Z\", \"last\": \"2026-03-02T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-match same=urls:count", "groups", "[{\"key\": \"ops\", \"count\": 1, \"urls\": 1, \"first\": \"2026-03-03T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-any key=ops --group-any key=team", "groups", "[{\"key\": \"team\", \"count\": 2, \"urls\": 8, \"first\": \"2026-03-01T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}, {\"key\": \"ops\", \"count\": 1, \"urls\": 1, \"first\": \"2026-03-03T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-exclude key=team --top 1", "groups", "[{\"key\": \"news\", \"count\": 1, \"urls\": 0, \"first\": \"2026-03-02T10:00:00Z\", \"last\": \"2026-03-02T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-order asc:urls", "groups", "[{\"key\": \"news\", \"count\": 1, \"urls\": 0, \"first\": \"2026-03-02T10:00:00Z\", \"last\": \"2026-03-02T10:00:00Z\"}, {\"key\": \"ops\", \"count\": 1, \"urls\": 1, \"first\": \"2026-03-03T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}, {\"key\": \"team\", \"count\": 2, \"urls\": 8, \"first\": \"2026-03-01T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-order asc:count", "groups", "[{\"key\": \"news\", \"count\": 1, \"urls\": 0, \"first\": \"2026-03-02T10:00:00Z\", \"last\": \"2026-03-02T10:00:00Z\"}, {\"key\": \"ops\", \"count\": 1, \"urls\": 1, \"first\": \"2026-03-03T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}, {\"key\": \"team\", \"count\": 2, \"urls\": 8, \"first\": \"2026-03-01T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-order desc:key", "groups", "[{\"key\": \"team\", \"count\": 2, \"urls\": 8, \"first\": \"2026-03-01T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}, {\"key\": \"ops\", \"count\": 1, \"urls\": 1, \"first\": \"2026-03-03T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}, {\"key\": \"news\", \"count\": 1, \"urls\": 0, \"first\": \"2026-03-02T10:00:00Z\", \"last\": \"2026-03-02T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-order asc:first", "groups", "[{\"key\": \"team\", \"count\": 2, \"urls\": 8, \"first\": \"2026-03-01T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}, {\"key\": \"news\", \"count\": 1, \"urls\": 0, \"first\": \"2026-03-02T10:00:00Z\", \"last\": \"2026-03-02T10:00:00Z\"}, {\"key\": \"ops\", \"count\": 1, \"urls\": 1, \"first\": \"2026-03-03T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-order desc:first", "groups", "[{\"key\": \"ops\", \"count\": 1, \"urls\": 1, \"first\": \"2026-03-03T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}, {\"key\": \"news\", \"count\": 1, \"urls\": 0, \"first\": \"2026-03-02T10:00:00Z\", \"last\": \"2026-03-02T10:00:00Z\"}, {\"key\": \"team\", \"count\": 2, \"urls\": 8, \"first\": \"2026-03-01T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-order asc:last", "groups", "[{\"key\": \"news\", \"count\": 1, \"urls\": 0, \"first\": \"2026-03-02T10:00:00Z\", \"last\": \"2026-03-02T10:00:00Z\"}, {\"key\": \"ops\", \"count\": 1, \"urls\": 1, \"first\": \"2026-03-03T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}, {\"key\": \"team\", \"count\": 2, \"urls\": 8, \"first\": \"2026-03-01T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}]"},
		{"search messages --report tag --group-fields urls,first,last --group-order desc:last", "groups", "[{\"key\": \"ops\", \"count\": 1, \"urls\": 1, \"first\": \"2026-03-03T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}, {\"key\": \"team\", \"count\": 2, \"urls\": 8, \"first\": \"2026-03-01T10:00:00Z\", \"last\": \"2026-03-03T10:00:00Z\"}, {\"key\": \"news\", \"count\": 1, \"urls\": 0, \"first\": \"2026-03-02T10:00:00Z\", \"last\": \"2026-03-02T10:00:00Z\"}]"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			code, out := c.run("", strings.Fields(tc.command)...)
			if code != 0 {
				t.Fatal(code, out)
			}
			checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
		})
	}
	if b, err := os.ReadFile(c.state); err != nil || string(b) != rollupState {
		t.Fatal("read changed local state", err)
	}
}
