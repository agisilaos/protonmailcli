package app

import (
	"os"
	"strings"
	"testing"
)

const linkState = `{
  "auth": {
    "loggedIn": true,
    "username": "sample@example.invalid"
  },
  "messages": {
    "m1": {
      "id": "m1",
      "subject": "Reading list",
      "body": "Hi\r\nα: (https://Docs.Example.invalid:8443/a/Blue%20Sky/Note.PDF?id=7&id=8&utm_source=team+news&empty=#top).\n> http://192.0.2.1/\nhttps://[2001:db8::1]:443/api/?q=a%2Bb\nhttp://shop.example.invalid/a/feed.xml https://docs.example.invalid/help\nhttps://docs.example.invalid/help https://docs.example.invalid/help#more"
    },
    "m2": {
      "id": "m2",
      "subject": "Quiet",
      "body": "FYI\nOK\n"
    }
  }
}`

func TestMailLinks(t *testing.T) {
	c := viewFixture(t)
	if err := os.WriteFile(c.state, []byte(linkState), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ command, path, want string }{
		{"message get --message-id m1 --view links --link-match https --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 3}, {\"position\": 5}, {\"position\": 6}, {\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-match http --link-fields position", "rows.0.links", "[{\"position\": 2}, {\"position\": 4}]"},
		{"message get --message-id m1 --view links --link-match ip --link-fields position", "rows.0.links", "[{\"position\": 2}, {\"position\": 3}]"},
		{"message get --message-id m1 --view links --link-match ipv4 --link-fields position", "rows.0.links", "[{\"position\": 2}]"},
		{"message get --message-id m1 --view links --link-match ipv6 --link-fields position", "rows.0.links", "[{\"position\": 3}]"},
		{"message get --message-id m1 --view links --link-match explicit-port --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 3}]"},
		{"message get --message-id m1 --view links --link-match custom-port --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-match root --link-fields position", "rows.0.links", "[{\"position\": 2}]"},
		{"message get --message-id m1 --view links --link-match directory --link-fields position", "rows.0.links", "[{\"position\": 3}]"},
		{"message get --message-id m1 --view links --link-match extension --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 4}]"},
		{"message get --message-id m1 --view links --link-match query --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 3}]"},
		{"message get --message-id m1 --view links --link-match fragment --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-match campaign --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-match quoted --link-fields position", "rows.0.links", "[{\"position\": 2}]"},
		{"message get --message-id m1 --view links --link-match escaped-path --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-match escaped-query --link-fields position", "rows.0.links", "[{\"position\": 3}]"},
		{"message get --message-id m1 --view links --link-match repeated-key --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-match empty-value --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-match multi-key --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-match no-port --link-fields position", "rows.0.links", "[{\"position\": 2}, {\"position\": 4}, {\"position\": 5}, {\"position\": 6}, {\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-match host=docs.example.invalid --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 5}, {\"position\": 6}, {\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-match domain=example.invalid --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 4}, {\"position\": 5}, {\"position\": 6}, {\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-match host-prefix=shop. --link-fields position", "rows.0.links", "[{\"position\": 4}]"},
		{"message get --message-id m1 --view links --link-match port=443 --link-fields position", "rows.0.links", "[{\"position\": 3}, {\"position\": 5}, {\"position\": 6}, {\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-match path=/help --link-fields position", "rows.0.links", "[{\"position\": 5}, {\"position\": 6}, {\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-match path-prefix=/a/ --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 4}]"},
		{"message get --message-id m1 --view links --link-match path-contains=Blue --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-match extension-is=pdf --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-match filename=Note.PDF --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-match query-key=id --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-match query-value=a+b --link-fields position", "rows.0.links", "[{\"position\": 3}]"},
		{"message get --message-id m1 --view links --link-match fragment-is=more --link-fields position", "rows.0.links", "[{\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-match line=5 --link-fields position", "rows.0.links", "[{\"position\": 4}, {\"position\": 5}]"},
		{"message get --message-id m1 --view links --link-match min-depth=2 --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 4}]"},
		{"message get --message-id m1 --view links --link-match min-length=70 --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-match max-length=20 --link-fields position", "rows.0.links", "[{\"position\": 2}]"},
		{"message get --message-id m1 --view links --link-match regex=feed[.]xml --link-fields position", "rows.0.links", "[{\"position\": 4}]"},
		{"message get --message-id m1 --view links --link-match segment=api --link-fields position", "rows.0.links", "[{\"position\": 3}]"},
		{"message get --message-id m1 --view links --link-match key-prefix=utm_ --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-match origin=http://shop.example.invalid --link-fields position", "rows.0.links", "[{\"position\": 4}]"},
		{"message get --message-id m1 --view links --link-match path-suffix=/help --link-fields position", "rows.0.links", "[{\"position\": 5}, {\"position\": 6}, {\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-match host-contains=shop --link-fields position", "rows.0.links", "[{\"position\": 4}]"},
		{"message get --message-id m1 --view links --link-match max-depth=1 --link-fields position", "rows.0.links", "[{\"position\": 2}, {\"position\": 3}, {\"position\": 5}, {\"position\": 6}, {\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-match min-params=2 --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-match max-params=0 --link-fields position", "rows.0.links", "[{\"position\": 2}, {\"position\": 4}, {\"position\": 5}, {\"position\": 6}, {\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-match after-line=5 --link-fields position", "rows.0.links", "[{\"position\": 6}, {\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-match before-line=4 --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 2}]"},
		{"message get --message-id m1 --view links --link-match stem=Note --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-match first-segment=a --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 4}]"},
		{"message get --message-id m1 --view links --link-match param=id=8 --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields position", "rows.0.links.0.position", "1"},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields line", "rows.0.links.0.line", "2"},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields column", "rows.0.links.0.column", "5"},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields offset", "rows.0.links.0.offset", "9"},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields length", "rows.0.links.0.length", "97"},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields scheme", "rows.0.links.0.scheme", "\"https\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields host", "rows.0.links.0.host", "\"docs.example.invalid\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields port", "rows.0.links.0.port", "\"8443\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields effective-port", "rows.0.links.0.effective-port", "8443"},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields authority", "rows.0.links.0.authority", "\"docs.example.invalid:8443\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields origin", "rows.0.links.0.origin", "\"https://docs.example.invalid:8443\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields path", "rows.0.links.0.path", "\"/a/Blue%20Sky/Note.PDF\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields decoded-path", "rows.0.links.0.decoded-path", "\"/a/Blue Sky/Note.PDF\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields depth", "rows.0.links.0.depth", "3"},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields segments", "rows.0.links.0.segments", "[\"a\", \"Blue%20Sky\", \"Note.PDF\"]"},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields filename", "rows.0.links.0.filename", "\"Note.PDF\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields stem", "rows.0.links.0.stem", "\"Note\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields extension", "rows.0.links.0.extension", "\"pdf\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields query", "rows.0.links.0.query", "\"id=7&id=8&utm_source=team+news&empty=\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields keys", "rows.0.links.0.keys", "[\"empty\", \"id\", \"utm_source\"]"},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields values", "rows.0.links.0.values", "[\"7\", \"8\", \"team news\", \"\"]"},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields pairs", "rows.0.links.0.pairs", "[[\"id\", \"7\"], [\"id\", \"8\"], [\"utm_source\", \"team news\"], [\"empty\", \"\"]]"},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields query-count", "rows.0.links.0.query-count", "4"},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields fragment", "rows.0.links.0.fragment", "\"top\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields url", "rows.0.links.0.url", "\"https://Docs.Example.invalid:8443/a/Blue%20Sky/Note.PDF?id=7&id=8&utm_source=team+news&empty=#top\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields base", "rows.0.links.0.base", "\"https://Docs.Example.invalid:8443/a/Blue%20Sky/Note.PDF\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields directory", "rows.0.links.0.directory", "\"/a/Blue%20Sky/\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields first-segment", "rows.0.links.0.first-segment", "\"a\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields last-segment", "rows.0.links.0.last-segment", "\"Note.PDF\""},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields quoted", "rows.0.links.0.quoted", "false"},
		{"message get --message-id m1 --view links --link-match https --link-match fragment --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-any ipv4 --link-any directory --link-fields position", "rows.0.links", "[{\"position\": 2}, {\"position\": 3}]"},
		{"message get --message-id m1 --view links --link-exclude quoted --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 3}, {\"position\": 4}, {\"position\": 5}, {\"position\": 6}, {\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-unique url --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 2}, {\"position\": 3}, {\"position\": 4}, {\"position\": 5}, {\"position\": 7}]"},
		{"message get --message-id m1 --view links --link-unique host --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 2}, {\"position\": 3}, {\"position\": 4}]"},
		{"message get --message-id m1 --view links --link-unique origin --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 2}, {\"position\": 3}, {\"position\": 4}, {\"position\": 5}]"},
		{"message get --message-id m1 --view links --link-unique base --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 2}, {\"position\": 3}, {\"position\": 4}, {\"position\": 5}]"},
		{"message get --message-id m1 --view links --link-sort=-position --link-limit 2 --link-fields position", "rows.0.links", "[{\"position\": 7}, {\"position\": 6}]"},
		{"message get --message-id m1 --view links --link-sort host --link-limit 2 --link-fields position", "rows.0.links", "[{\"position\": 2}, {\"position\": 3}]"},
		{"message get --message-id m1 --view links --link-sort=-length --link-limit 1 --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-sort=-depth --link-limit 2 --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 4}]"},
		{"message get --message-id m1 --view links --link-sort=-port --link-limit 2 --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 3}]"},
		{"message get --message-id m1 --view links --link-sort=-params --link-limit 2 --link-fields position", "rows.0.links", "[{\"position\": 1}, {\"position\": 3}]"},
		{"message get --message-id m1 --view links --link-sort path --link-limit 2 --link-fields position", "rows.0.links", "[{\"position\": 2}, {\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-offset 3 --link-limit 2 --link-fields position", "rows.0.links", "[{\"position\": 4}, {\"position\": 5}]"},
		{"message get --message-id m1 --view links --link-limit 1 --link-fields position", "rows.0.links", "[{\"position\": 1}]"},
		{"message get --message-id m1 --view links --link-unique host --link-count", "rows.0", "{\"id\": \"m1\", \"matches\": 7, \"selected\": 4}"},
		{"search messages --match has-url=campaign --view ids", "ids", "[\"m1\"]"},
		{"search messages --exclude has-url=ip --view ids", "ids", "[\"m2\"]"},
		{"search messages --any has-url=extension-is=pdf --any has-url=host=other.invalid --view ids", "ids", "[\"m1\"]"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			code, out := c.run("", strings.Fields(tc.command)...)
			if code != 0 {
				t.Fatal(code, out)
			}
			checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
		})
	}
	if b, err := os.ReadFile(c.state); err != nil || string(b) != linkState {
		t.Fatal("read changed local state", err)
	}
}
