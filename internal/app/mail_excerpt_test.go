package app

import (
	"os"
	"strings"
	"testing"
)

const excerptState = `{
  "auth": {
    "loggedIn": true,
    "username": "sample@example.invalid"
  },
  "messages": {
    "m1": {
      "id": "m1",
      "subject": "Release notes",
      "body": "Hi Zoë,\r\n\r\nCan we ship?\n- [ ] Review PR-42\n- [x] Tests done\n  * TODO: update docs\n1. Confirm ETA!\nhttps://lab.invalid/plan\nOps <team@lab.invalid>\n> Prior?\n>> Old reply\n>\n\n# Release\n~~~go\n\tbuild()  \n~~~\nNAME: {{team}}\nA,B,C\nDone.\nDone.\n-- \nKai\nP.S. Thanks!"
    },
    "m2": {
      "id": "m2",
      "subject": "Quiet",
      "body": "FYI\nOK\n"
    }
  }
}`

func TestExcerpts(t *testing.T) {
	c := viewFixture(t)
	if err := os.WriteFile(c.state, []byte(excerptState), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ command, path, want string }{
		{"message get --message-id m1 --view excerpts --line-match question --line-fields number", "rows.0.excerpts", "[{\"number\": 3}, {\"number\": 10}]"},
		{"message get --message-id m1 --view excerpts --line-match exclamation --line-fields number", "rows.0.excerpts", "[{\"number\": 7}, {\"number\": 24}]"},
		{"message get --message-id m1 --view excerpts --line-match link --line-fields number", "rows.0.excerpts", "[{\"number\": 8}]"},
		{"message get --message-id m1 --view excerpts --line-match address --line-fields number", "rows.0.excerpts", "[{\"number\": 9}]"},
		{"message get --message-id m1 --view excerpts --line-match placeholder --line-fields number", "rows.0.excerpts", "[{\"number\": 18}]"},
		{"message get --message-id m1 --view excerpts --line-match todo --line-fields number", "rows.0.excerpts", "[{\"number\": 6}]"},
		{"message get --message-id m1 --view excerpts --line-match bullet --line-fields number", "rows.0.excerpts", "[{\"number\": 4}, {\"number\": 5}, {\"number\": 6}]"},
		{"message get --message-id m1 --view excerpts --line-match numbered --line-fields number", "rows.0.excerpts", "[{\"number\": 7}]"},
		{"message get --message-id m1 --view excerpts --line-match unchecked --line-fields number", "rows.0.excerpts", "[{\"number\": 4}]"},
		{"message get --message-id m1 --view excerpts --line-match checked --line-fields number", "rows.0.excerpts", "[{\"number\": 5}]"},
		{"message get --message-id m1 --view excerpts --line-match heading --line-fields number", "rows.0.excerpts", "[{\"number\": 14}]"},
		{"message get --message-id m1 --view excerpts --line-match fence --line-fields number", "rows.0.excerpts", "[{\"number\": 15}, {\"number\": 17}]"},
		{"message get --message-id m1 --view excerpts --line-match signature --line-fields number", "rows.0.excerpts", "[{\"number\": 22}]"},
		{"message get --message-id m1 --view excerpts --line-match after-signature --line-fields number", "rows.0.excerpts", "[{\"number\": 23}, {\"number\": 24}]"},
		{"message get --message-id m1 --view excerpts --line-match postscript --line-fields number", "rows.0.excerpts", "[{\"number\": 24}]"},
		{"message get --message-id m1 --view excerpts --line-match quoted --line-fields number", "rows.0.excerpts", "[{\"number\": 10}, {\"number\": 11}, {\"number\": 12}]"},
		{"message get --message-id m1 --view excerpts --line-match nested --line-fields number", "rows.0.excerpts", "[{\"number\": 11}]"},
		{"message get --message-id m1 --view excerpts --line-match quote-empty --line-fields number", "rows.0.excerpts", "[{\"number\": 12}]"},
		{"message get --message-id m1 --view excerpts --line-match quote-start --line-fields number", "rows.0.excerpts", "[{\"number\": 10}]"},
		{"message get --message-id m1 --view excerpts --line-match quote-end --line-fields number", "rows.0.excerpts", "[{\"number\": 12}]"},
		{"message get --message-id m1 --view excerpts --line-match blank --line-fields number", "rows.0.excerpts", "[{\"number\": 2}, {\"number\": 13}]"},
		{"message get --message-id m1 --view excerpts --line-match first --line-fields number", "rows.0.excerpts", "[{\"number\": 1}]"},
		{"message get --message-id m1 --view excerpts --line-match last --line-fields number", "rows.0.excerpts", "[{\"number\": 24}]"},
		{"message get --message-id m1 --view excerpts --line-match paragraph-start --line-fields number", "rows.0.excerpts", "[{\"number\": 1}, {\"number\": 3}, {\"number\": 14}]"},
		{"message get --message-id m1 --view excerpts --line-match paragraph-end --line-fields number", "rows.0.excerpts", "[{\"number\": 1}, {\"number\": 12}, {\"number\": 24}]"},
		{"message get --message-id m1 --view excerpts --line-match indented --line-fields number", "rows.0.excerpts", "[{\"number\": 6}, {\"number\": 16}]"},
		{"message get --message-id m1 --view excerpts --line-match tab --line-fields number", "rows.0.excerpts", "[{\"number\": 16}]"},
		{"message get --message-id m1 --view excerpts --line-match trailing --line-fields number", "rows.0.excerpts", "[{\"number\": 16}]"},
		{"message get --message-id m1 --view excerpts --line-match crlf --line-fields number", "rows.0.excerpts", "[{\"number\": 1}, {\"number\": 2}]"},
		{"message get --message-id m1 --view excerpts --line-match unterminated --line-fields number", "rows.0.excerpts", "[{\"number\": 24}]"},
		{"message get --message-id m1 --view excerpts --line-match non-ascii --line-fields number", "rows.0.excerpts", "[{\"number\": 1}]"},
		{"message get --message-id m1 --view excerpts --line-match number --line-fields number", "rows.0.excerpts", "[{\"number\": 4}, {\"number\": 7}]"},
		{"message get --message-id m1 --view excerpts --line-match caps --line-fields number", "rows.0.excerpts", "[{\"number\": 19}]"},
		{"message get --message-id m1 --view excerpts --line-match label --line-fields number", "rows.0.excerpts", "[{\"number\": 18}]"},
		{"message get --message-id m1 --view excerpts --line-match comma-list --line-fields number", "rows.0.excerpts", "[{\"number\": 19}]"},
		{"message get --message-id m1 --view excerpts --line-match parentheses --line-fields number", "rows.0.excerpts", "[{\"number\": 16}]"},
		{"message get --message-id m1 --view excerpts --line-match brackets --line-fields number", "rows.0.excerpts", "[{\"number\": 4}, {\"number\": 5}]"},
		{"message get --message-id m1 --view excerpts --line-match repeated --line-fields number", "rows.0.excerpts", "[{\"number\": 20}, {\"number\": 21}]"},
		{"message get --message-id m1 --view excerpts --line-match repeat-copy --line-fields number", "rows.0.excerpts", "[{\"number\": 21}]"},
		{"message get --message-id m1 --view excerpts --line-match adjacent-repeat --line-fields number", "rows.0.excerpts", "[{\"number\": 21}]"},
		{"message get --message-id m1 --view excerpts --line-match contains=SHIP --line-fields number", "rows.0.excerpts", "[{\"number\": 3}]"},
		{"message get --message-id m1 --view excerpts --line-match exact=done. --line-fields number", "rows.0.excerpts", "[{\"number\": 20}, {\"number\": 21}]"},
		{"message get --message-id m1 --view excerpts --line-match prefix=hi --line-fields number", "rows.0.excerpts", "[{\"number\": 1}]"},
		{"message get --message-id m1 --view excerpts --line-match suffix=reply --line-fields number", "rows.0.excerpts", "[{\"number\": 11}]"},
		{"message get --message-id m1 --view excerpts --line-match word=REVIEW --line-fields number", "rows.0.excerpts", "[{\"number\": 4}]"},
		{"message get --message-id m1 --view excerpts --line-match regex=PR-[0-9]+ --line-fields number", "rows.0.excerpts", "[{\"number\": 4}]"},
		{"message get --message-id m1 --view excerpts --line-match clean-prefix=Prior --line-fields number", "rows.0.excerpts", "[{\"number\": 10}]"},
		{"message get --message-id m1 --view excerpts --line-match clean-exact=build() --line-fields number", "rows.0.excerpts", "[{\"number\": 16}]"},
		{"message get --message-id m1 --view excerpts --line-match item-prefix=todo --line-fields number", "rows.0.excerpts", "[{\"number\": 6}]"},
		{"message get --message-id m1 --view excerpts --line-match at=9 --line-fields number", "rows.0.excerpts", "[{\"number\": 9}]"},
		{"message get --message-id m1 --view excerpts --line-match range=3-5 --line-fields number", "rows.0.excerpts", "[{\"number\": 3}, {\"number\": 4}, {\"number\": 5}]"},
		{"message get --message-id m1 --view excerpts --line-match tail=3 --line-fields number", "rows.0.excerpts", "[{\"number\": 22}, {\"number\": 23}, {\"number\": 24}]"},
		{"message get --message-id m1 --view excerpts --line-match paragraph=1 --line-fields number", "rows.0.excerpts", "[{\"number\": 1}]"},
		{"message get --message-id m1 --view excerpts --line-match depth=1 --line-fields number", "rows.0.excerpts", "[{\"number\": 10}, {\"number\": 12}]"},
		{"message get --message-id m1 --view excerpts --line-match indent=2 --line-fields number", "rows.0.excerpts", "[{\"number\": 6}]"},
		{"message get --message-id m1 --view excerpts --line-match min-words=5 --line-fields number", "rows.0.excerpts", "[{\"number\": 4}]"},
		{"message get --message-id m1 --view excerpts --line-match max-words=0 --line-fields number", "rows.0.excerpts", "[{\"number\": 2}, {\"number\": 13}]"},
		{"message get --message-id m1 --view excerpts --line-match min-chars=23 --line-fields number", "rows.0.excerpts", "[{\"number\": 8}]"},
		{"message get --message-id m1 --view excerpts --line-match max-chars=2 --line-fields number", "rows.0.excerpts", "[{\"number\": 2}, {\"number\": 12}, {\"number\": 13}]"},
		{"message get --message-id m1 --view excerpts --line-match min-bytes=24 --line-fields number", "rows.0.excerpts", "[{\"number\": 8}]"},
		{"message get --message-id m1 --view excerpts --line-match at=16 --line-fields text", "rows.0.excerpts.0.text", "\"\\tbuild()  \""},
		{"message get --message-id m1 --view excerpts --line-match at=16 --line-fields trimmed", "rows.0.excerpts.0.trimmed", "\"build()\""},
		{"message get --message-id m1 --view excerpts --line-match at=11 --line-fields clean", "rows.0.excerpts.0.clean", "\"Old reply\""},
		{"message get --message-id m1 --view excerpts --line-match at=4 --line-fields compact", "rows.0.excerpts.0.compact", "\"- [ ] Review PR-42\""},
		{"message get --message-id m1 --view excerpts --line-match at=4 --line-fields item", "rows.0.excerpts.0.item", "\"Review PR-42\""},
		{"message get --message-id m1 --view excerpts --line-match at=4 --line-fields marker", "rows.0.excerpts.0.marker", "\"- [ ]\""},
		{"message get --message-id m1 --view excerpts --line-match at=18 --line-fields label", "rows.0.excerpts.0.label", "\"NAME\""},
		{"message get --message-id m1 --view excerpts --line-match at=18 --line-fields value", "rows.0.excerpts.0.value", "\"{{team}}\""},
		{"message get --message-id m1 --view excerpts --line-match at=3 --line-fields first-word", "rows.0.excerpts.0.first-word", "\"Can\""},
		{"message get --message-id m1 --view excerpts --line-match at=3 --line-fields last-word", "rows.0.excerpts.0.last-word", "\"ship?\""},
		{"message get --message-id m1 --view excerpts --line-match at=3 --line-fields words", "rows.0.excerpts.0.words", "3"},
		{"message get --message-id m1 --view excerpts --line-match at=1 --line-fields characters", "rows.0.excerpts.0.characters", "7"},
		{"message get --message-id m1 --view excerpts --line-match at=1 --line-fields bytes", "rows.0.excerpts.0.bytes", "8"},
		{"message get --message-id m1 --view excerpts --line-match at=3 --line-fields offset", "rows.0.excerpts.0.offset", "12"},
		{"message get --message-id m1 --view excerpts --line-match at=1 --line-fields ending", "rows.0.excerpts.0.ending", "\"crlf\""},
		{"message get --message-id m1 --view excerpts --line-match at=4 --line-fields paragraph", "rows.0.excerpts.0.paragraph", "2"},
		{"message get --message-id m1 --view excerpts --line-match at=11 --line-fields depth", "rows.0.excerpts.0.depth", "2"},
		{"message get --message-id m1 --view excerpts --line-match at=16 --line-fields indent", "rows.0.excerpts.0.indent", "1"},
		{"message get --message-id m1 --view excerpts --line-match at=16 --line-fields trailing", "rows.0.excerpts.0.trailing", "2"},
		{"message get --message-id m1 --view excerpts --line-match at=3 --line-fields questions", "rows.0.excerpts.0.questions", "1"},
		{"message get --message-id m1 --view excerpts --line-match at=4 --line-fields digits", "rows.0.excerpts.0.digits", "2"},
		{"message get --message-id m1 --view excerpts --line-match at=3 --line-fields longest-word", "rows.0.excerpts.0.longest-word", "5"},
		{"message get --message-id m1 --view excerpts --line-match at=20 --line-fields occurrences", "rows.0.excerpts.0.occurrences", "2"},
		{"message get --message-id m1 --view excerpts --line-match at=21 --line-fields first-number", "rows.0.excerpts.0.first-number", "20"},
		{"message get --message-id m1 --view excerpts --line-match at=3 --line-fields number", "rows.0.excerpts.0.number", "3"},
		{"message get --message-id m1 --view excerpts --line-match question --line-match quoted --line-fields number", "rows.0.excerpts", "[{\"number\": 10}]"},
		{"message get --message-id m1 --view excerpts --line-any link --line-any address --line-fields number", "rows.0.excerpts", "[{\"number\": 8}, {\"number\": 9}]"},
		{"message get --message-id m1 --view excerpts --line-match question --line-exclude quoted --line-fields number", "rows.0.excerpts", "[{\"number\": 3}]"},
		{"message get --message-id m1 --view excerpts --line-match link --line-before 2 --line-fields number", "rows.0.excerpts", "[{\"number\": 6}, {\"number\": 7}, {\"number\": 8}]"},
		{"message get --message-id m1 --view excerpts --line-match link --line-after 2 --line-fields number", "rows.0.excerpts", "[{\"number\": 8}, {\"number\": 9}, {\"number\": 10}]"},
		{"message get --message-id m1 --view excerpts --line-match repeated --line-unique --line-fields number", "rows.0.excerpts", "[{\"number\": 20}]"},
		{"message get --message-id m1 --view excerpts --line-match question --line-sort=-number --line-fields number", "rows.0.excerpts", "[{\"number\": 10}, {\"number\": 3}]"},
		{"message get --message-id m1 --view excerpts --line-match bullet --line-sort=-characters --line-fields number", "rows.0.excerpts", "[{\"number\": 6}, {\"number\": 4}, {\"number\": 5}]"},
		{"message get --message-id m1 --view excerpts --line-match bullet --line-sort words --line-fields number", "rows.0.excerpts", "[{\"number\": 5}, {\"number\": 6}, {\"number\": 4}]"},
		{"message get --message-id m1 --view excerpts --line-match quoted --line-sort=-depth --line-fields number", "rows.0.excerpts", "[{\"number\": 11}, {\"number\": 10}, {\"number\": 12}]"},
		{"message get --message-id m1 --view excerpts --line-match bullet --line-sort text --line-fields number", "rows.0.excerpts", "[{\"number\": 6}, {\"number\": 4}, {\"number\": 5}]"},
		{"message get --message-id m1 --view excerpts --line-match bullet --line-offset 1 --line-fields number", "rows.0.excerpts", "[{\"number\": 5}, {\"number\": 6}]"},
		{"message get --message-id m1 --view excerpts --line-match bullet --line-limit 2 --line-fields number", "rows.0.excerpts", "[{\"number\": 4}, {\"number\": 5}]"},
		{"message get --message-id m1 --view excerpts --line-match question --line-count", "rows.0", "{\"id\": \"m1\", \"matches\": 2, \"selected\": 2}"},
		{"search messages --match has-line=unchecked --view ids", "ids", "[\"m1\"]"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			code, out := c.run("", strings.Fields(tc.command)...)
			if code != 0 {
				t.Fatal(code, out)
			}
			checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
		})
	}
	if b, err := os.ReadFile(c.state); err != nil || string(b) != excerptState {
		t.Fatal("read changed local state", err)
	}
}
