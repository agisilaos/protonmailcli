package app

import (
	"os"
	"strings"
	"testing"
)

const insightsState = `{
  "auth": {
    "loggedIn": true,
    "username": "sample@example.invalid"
  },
  "messages": {
    "m1": {
      "id": "m1",
      "subject": "Re: Fwd: [Build] Café 42?",
      "body": "Hi Zoë?\r\n\r\n- TODO: {{name}}\n1. test\n\tcheck  \n>> note\n> old\n-- \nhttps://lab.invalid",
      "to": [
        "Dev <dev+ci@team.invalid>",
        "DEV+CI@team.invalid",
        "qa@lab.invalid"
      ],
      "tags": [
        "Work",
        "WORK",
        "team/blue"
      ],
      "from": "m1@team.invalid",
      "sentAt": "2026-03-01T01:15:00+02:00"
    },
    "m2": {
      "id": "m2",
      "subject": "Fwd: Re:",
      "body": "> old\n> thread",
      "to": [
        "m2@team.invalid"
      ],
      "tags": [
        "work"
      ],
      "from": "m2@team.invalid",
      "sentAt": "2026-03-02T10:20:00Z"
    },
    "m3": {
      "id": "m3",
      "subject": "",
      "body": "",
      "to": [],
      "tags": [],
      "from": "m3@team.invalid"
    },
    "m4": {
      "id": "m4",
      "subject": "  UPDATE!  ",
      "body": "~~~\n+ ok\n~~~",
      "to": [
        "qa@lab.invalid",
        "ops@lab.invalid"
      ],
      "tags": [
        "team/red"
      ],
      "from": "m4@team.invalid",
      "sentAt": "2026-03-02T17:30:00Z"
    }
  }
}`

func TestMailboxInsights(t *testing.T) {
	c := viewFixture(t)
	if err := os.WriteFile(c.state, []byte(insightsState), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ command, path, want string }{
		{"search messages --match no-topic --view ids", "ids", "[\"m2\", \"m3\"]"},
		{"search messages --match stacked-subject --view ids", "ids", "[\"m1\", \"m2\"]"},
		{"search messages --match topic-question --view ids", "ids", "[\"m1\"]"},
		{"search messages --match topic-exclamation --view ids", "ids", "[\"m4\"]"},
		{"search messages --match topic-caps --view ids", "ids", "[\"m4\"]"},
		{"search messages --match topic-label --view ids", "ids", "[\"m1\"]"},
		{"search messages --match subject-padding --view ids", "ids", "[\"m4\"]"},
		{"search messages --match placeholder --view ids", "ids", "[\"m1\"]"},
		{"search messages --match todo-line --view ids", "ids", "[\"m1\"]"},
		{"search messages --match numbered-list --view ids", "ids", "[\"m1\"]"},
		{"search messages --match nested-quote --view ids", "ids", "[\"m1\"]"},
		{"search messages --match quote-only --view ids", "ids", "[\"m2\"]"},
		{"search messages --match tab-indent --view ids", "ids", "[\"m1\"]"},
		{"search messages --match trailing-space --view ids", "ids", "[\"m1\"]"},
		{"search messages --match mixed-endings --view ids", "ids", "[\"m1\"]"},
		{"search messages --match no-to --view ids", "ids", "[\"m3\"]"},
		{"search messages --match same-domain-list --view ids", "ids", "[\"m4\"]"},
		{"search messages --match repeated-tag --view ids", "ids", "[\"m1\"]"},
		{"search messages --match hierarchical-tag --view ids", "ids", "[\"m1\", \"m4\"]"},
		{"search messages --match month-end --view ids", "ids", "[\"m1\"]"},
		{"search messages --fields subject-words", "rows.0.subject-words", "5"},
		{"search messages --fields topic-length", "rows.0.topic-length", "16"},
		{"search messages --fields prefix-chain", "rows.0.prefix-chain", "[\"reply\", \"forward\"]"},
		{"search messages --fields topic-label", "rows.0.topic-label", "\"Build\""},
		{"search messages --fields topic-rest", "rows.0.topic-rest", "\"Café 42?\""},
		{"search messages --fields first-token", "rows.0.first-token", "\"Hi\""},
		{"search messages --fields last-token", "rows.0.last-token", "\"https://lab.invalid\""},
		{"search messages --fields first-unquoted", "rows.0.first-unquoted", "\"Hi Zoë?\""},
		{"search messages --fields last-unquoted", "rows.0.last-unquoted", "\"https://lab.invalid\""},
		{"search messages --fields quote-depth", "rows.0.quote-depth", "2"},
		{"search messages --fields paragraphs", "rows.0.paragraphs", "2"},
		{"search messages --fields question-lines", "rows.0.question-lines", "1"},
		{"search messages --fields bullet-lines", "rows.0.bullet-lines", "1"},
		{"search messages --fields signature-line", "rows.0.signature-line", "8"},
		{"search messages --fields longest-word", "rows.0.longest-word", "19"},
		{"search messages --fields to-locals", "rows.0.to-locals", "[\"dev+ci\", \"qa\"]"},
		{"search messages --fields plus-labels", "rows.0.plus-labels", "[\"ci\"]"},
		{"search messages --fields unique-tags", "rows.0.unique-tags", "[\"Work\", \"team/blue\"]"},
		{"search messages --fields week-start", "rows.0.week-start", "\"2026-02-23\""},
		{"search messages --fields minute-of-day", "rows.0.minute-of-day", "1395"},
		{"search messages --match tag=team/blue --report topic-label", "groups", "[{\"key\": \"build\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report topic-rest", "groups", "[{\"key\": \"café 42?\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report prefix-path", "groups", "[{\"key\": \"reply/forward\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report topic-words", "groups", "[{\"key\": \"3\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report tag-root", "groups", "[{\"key\": \"team\", \"count\": 1}, {\"key\": \"work\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report tag-leaf", "groups", "[{\"key\": \"blue\", \"count\": 1}, {\"key\": \"work\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report plus-label", "groups", "[{\"key\": \"ci\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report first-to-domain", "groups", "[{\"key\": \"team.invalid\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report audience", "groups", "[{\"key\": \"multiple-domains\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report duplicate-status", "groups", "[{\"key\": \"repeated\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report line-endings", "groups", "[{\"key\": \"mixed\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report quote-layout", "groups", "[{\"key\": \"mixed\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report signature-status", "groups", "[{\"key\": \"separator\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report question-source", "groups", "[{\"key\": \"both\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report body-charset", "groups", "[{\"key\": \"non-ascii\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report week-start", "groups", "[{\"key\": \"2026-02-23\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report half-year", "groups", "[{\"key\": \"2026-H1\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report month-of-year", "groups", "[{\"key\": \"02\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report month-week", "groups", "[{\"key\": \"4\", \"count\": 1}]"},
		{"search messages --match tag=team/blue --report hour-block", "groups", "[{\"key\": \"18-23\", \"count\": 1}]"},
		{"search messages --report from-domain --group-fields lines", "groups.0.lines", "14"},
		{"search messages --report from-domain --group-fields characters", "groups.0.characters", "108"},
		{"search messages --report from-domain --group-fields blank-lines", "groups.0.blank-lines", "1"},
		{"search messages --report from-domain --group-fields subject-words", "groups.0.subject-words", "8"},
		{"search messages --report from-domain --group-fields subject-characters", "groups.0.subject-characters", "44"},
		{"search messages --report from-domain --group-fields tag-uses", "groups.0.tag-uses", "4"},
		{"search messages --report from-domain --group-fields recipient-domains", "groups.0.recipient-domains", "4"},
		{"search messages --report from-domain --group-fields recipient-repeats", "groups.0.recipient-repeats", "1"},
		{"search messages --report from-domain --group-fields max-words", "groups.0.max-words", "14"},
		{"search messages --report from-domain --group-fields max-lines", "groups.0.max-lines", "9"},
		{"search messages --report from-domain --group-fields max-line-length", "groups.0.max-line-length", "19"},
		{"search messages --report from-domain --group-fields max-subject-length", "groups.0.max-subject-length", "25"},
		{"search messages --report from-domain --group-fields max-recipients", "groups.0.max-recipients", "3"},
		{"search messages --report from-domain --group-fields max-tags", "groups.0.max-tags", "2"},
		{"search messages --report from-domain --group-fields max-quote-depth", "groups.0.max-quote-depth", "2"},
		{"search messages --report from-domain --group-fields min-bytes", "groups.0.min-bytes", "0"},
		{"search messages --report from-domain --group-fields active-days", "groups.0.active-days", "2"},
		{"search messages --report from-domain --group-fields active-months", "groups.0.active-months", "2"},
		{"search messages --report from-domain --group-fields topics", "groups.0.topics", "2"},
		{"search messages --report from-domain --group-fields undated", "groups.0.undated", "1"},
		{"search messages --report from-domain --group-fields weekend", "groups.0.weekend", "1"},
		{"search messages --report from-domain --group-fields missing-body", "groups.0.missing-body", "1"},
		{"search messages --report from-domain --group-fields missing-to", "groups.0.missing-to", "1"},
		{"search messages --report from-domain --group-fields untagged", "groups.0.untagged", "1"},
		{"search messages --report from-domain --group-fields replies", "groups.0.replies", "1"},
		{"search messages --report from-domain --group-fields forwards", "groups.0.forwards", "1"},
		{"search messages --report from-domain --group-fields multi-domain", "groups.0.multi-domain", "1"},
		{"search messages --report from-domain --group-fields plus-addressed", "groups.0.plus-addressed", "1"},
		{"search messages --report from-domain --group-fields with-links", "groups.0.with-links", "1"},
		{"search messages --report from-domain --group-fields with-questions", "groups.0.with-questions", "1"},
		{"search messages --report from-domain --group-fields with-lists", "groups.0.with-lists", "2"},
		{"search messages --report from-domain --group-fields with-code", "groups.0.with-code", "1"},
		{"search messages --report from-domain --group-fields with-signatures", "groups.0.with-signatures", "1"},
		{"search messages --report from-domain --group-fields with-quotes", "groups.0.with-quotes", "2"},
		{"search messages --report from-domain --group-fields new-text-lines", "groups.0.new-text-lines", "9"},
		{"search messages --report from-domain --group-fields max-domains", "groups.0.max-domains", "2"},
		{"search messages --report from-domain --group-fields question-lines", "groups.0.question-lines", "1"},
		{"search messages --report from-domain --group-fields bullet-lines", "groups.0.bullet-lines", "2"},
		{"search messages --report from-domain --group-fields paragraphs", "groups.0.paragraphs", "4"},
		{"search messages --report from-domain --group-fields non-ascii-subjects", "groups.0.non-ascii-subjects", "1"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			code, out := c.run("", strings.Fields(tc.command)...)
			if code != 0 {
				t.Fatal(code, out)
			}
			checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
		})
	}
	if b, err := os.ReadFile(c.state); err != nil || string(b) != insightsState {
		t.Fatal("read changed local state", err)
	}
}
