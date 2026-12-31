package app

import (
	"os"
	"strings"
	"testing"
)

const clusterState = `{
  "auth": {
    "loggedIn": true,
    "username": "sample@example.invalid"
  },
  "messages": {
    "m1": {
      "id": "m1",
      "subject": "[Ops] Launch",
      "body": "Go?",
      "to": [
        "a@lab.invalid"
      ],
      "tags": [
        "work"
      ],
      "from": "jo@lab.invalid",
      "sentAt": "2026-03-02T09:00:00Z"
    },
    "m2": {
      "id": "m2",
      "subject": "Re: [Ops] Launch",
      "body": "Yes\n> Go?",
      "to": [
        "b@team.invalid",
        "a@lab.invalid"
      ],
      "tags": [
        "work",
        "Red"
      ],
      "from": "jo@lab.invalid",
      "sentAt": "2026-03-02T10:00:00Z"
    },
    "m3": {
      "id": "m3",
      "subject": "Fwd: [Ops] Launch",
      "body": "See https://lab.invalid\nDetails?\nReady?",
      "to": [
        "a@lab.invalid",
        "b@team.invalid",
        "c@team.invalid"
      ],
      "tags": [
        "red"
      ],
      "from": "li@team.invalid",
      "sentAt": "2026-03-10T09:00:00Z"
    },
    "m4": {
      "id": "m4",
      "subject": "Re: [ops] launch",
      "body": "Go?",
      "to": [
        "a@lab.invalid"
      ],
      "tags": [],
      "from": "li@team.invalid",
      "sentAt": "2026-04-02T11:00:00Z"
    },
    "m5": {
      "id": "m5",
      "subject": "Budget",
      "body": "OK",
      "to": [
        "c@team.invalid"
      ],
      "tags": [
        "work"
      ],
      "from": "jo@lab.invalid",
      "sentAt": "2026-03-02T09:00:00Z"
    },
    "m6": {
      "id": "m6",
      "subject": "Budget",
      "body": "OK",
      "to": [
        "c@team.invalid"
      ],
      "tags": [
        "Work"
      ],
      "from": "jo@lab.invalid",
      "sentAt": "2026-03-02T10:00:00Z"
    },
    "m7": {
      "id": "m7",
      "subject": "[Plan] Launch",
      "body": " OK ",
      "to": [
        "a@lab.invalid",
        "b@team.invalid"
      ],
      "tags": [
        "Blue"
      ],
      "from": "kai@team.invalid",
      "sentAt": "2026-04-02T11:00:00Z"
    }
  }
}`

func TestMailClusters(t *testing.T) {
	c := viewFixture(t)
	if err := os.WriteFile(c.state, []byte(clusterState), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ command, path, want string }{
		{"search messages --cluster-by subject --keep newest --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by folded-subject --keep newest --view ids", "ids", "[\"m1\", \"m3\", \"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by topic --keep newest --view ids", "ids", "[\"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by topic-rest --keep newest --view ids", "ids", "[\"m4\", \"m6\"]"},
		{"search messages --cluster-by topic-label --keep newest --view ids", "ids", "[\"m4\", \"m7\"]"},
		{"search messages --cluster-by body --keep newest --view ids", "ids", "[\"m2\", \"m3\", \"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by trimmed-body --keep newest --view ids", "ids", "[\"m2\", \"m3\", \"m4\", \"m7\"]"},
		{"search messages --cluster-by content --keep newest --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by sender --keep newest --view ids", "ids", "[\"m2\", \"m4\", \"m7\"]"},
		{"search messages --cluster-by sender-domain --keep newest --view ids", "ids", "[\"m2\", \"m4\"]"},
		{"search messages --cluster-by audience --keep newest --view ids", "ids", "[\"m3\", \"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by domains --keep newest --view ids", "ids", "[\"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by tags --keep newest --view ids", "ids", "[\"m2\", \"m3\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by day --keep newest --view ids", "ids", "[\"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by week --keep newest --view ids", "ids", "[\"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by month --keep newest --view ids", "ids", "[\"m3\", \"m4\"]"},
		{"search messages --cluster-by quarter --keep newest --view ids", "ids", "[\"m3\", \"m4\"]"},
		{"search messages --cluster-by year --keep newest --view ids", "ids", "[\"m4\"]"},
		{"search messages --cluster-by weekday --keep newest --view ids", "ids", "[\"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by hour --keep newest --view ids", "ids", "[\"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by sender-topic --keep newest --view ids", "ids", "[\"m2\", \"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by sender-day --keep newest --view ids", "ids", "[\"m2\", \"m3\", \"m4\", \"m7\"]"},
		{"search messages --cluster-by sender-body --keep newest --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by domain-topic --keep newest --view ids", "ids", "[\"m2\", \"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by topic-day --keep newest --view ids", "ids", "[\"m2\", \"m3\", \"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by topic-week --keep newest --view ids", "ids", "[\"m2\", \"m3\", \"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by topic-month --keep newest --view ids", "ids", "[\"m3\", \"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by topic-audience --keep newest --view ids", "ids", "[\"m2\", \"m3\", \"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by subject-audience --keep newest --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by audience-day --keep newest --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by topic --cluster-match repeated --keep newest --view ids", "ids", "[\"m4\", \"m6\"]"},
		{"search messages --cluster-by topic --keep oldest --view ids", "ids", "[\"m1\", \"m5\", \"m7\"]"},
		{"search messages --cluster-by topic --keep largest --view ids", "ids", "[\"m3\", \"m5\", \"m7\"]"},
		{"search messages --cluster-by topic --keep smallest --view ids", "ids", "[\"m1\", \"m5\", \"m7\"]"},
		{"search messages --cluster-by topic --keep most-words --view ids", "ids", "[\"m3\", \"m5\", \"m7\"]"},
		{"search messages --cluster-by topic --keep fewest-words --view ids", "ids", "[\"m1\", \"m5\", \"m7\"]"},
		{"search messages --cluster-by topic --keep most-lines --view ids", "ids", "[\"m3\", \"m5\", \"m7\"]"},
		{"search messages --cluster-by topic --keep most-recipients --view ids", "ids", "[\"m3\", \"m5\", \"m7\"]"},
		{"search messages --cluster-by topic --keep fewest-recipients --view ids", "ids", "[\"m1\", \"m5\", \"m7\"]"},
		{"search messages --cluster-by topic --keep most-tags --view ids", "ids", "[\"m2\", \"m5\", \"m7\"]"},
		{"search messages --cluster-by topic --keep most-domains --view ids", "ids", "[\"m2\", \"m5\", \"m7\"]"},
		{"search messages --cluster-by topic --keep most-questions --view ids", "ids", "[\"m3\", \"m5\", \"m7\"]"},
		{"search messages --cluster-by topic --keep least-quoted --view ids", "ids", "[\"m1\", \"m5\", \"m7\"]"},
		{"search messages --cluster-by topic --keep latest-reply --view ids", "ids", "[\"m4\"]"},
		{"search messages --cluster-by topic --keep first-original --view ids", "ids", "[\"m1\", \"m5\", \"m7\"]"},
		{"search messages --cluster-by topic --keep latest-forward --view ids", "ids", "[\"m3\"]"},
		{"search messages --cluster-by topic --keep latest-question --view ids", "ids", "[\"m4\"]"},
		{"search messages --cluster-by topic --keep latest-untagged --view ids", "ids", "[\"m4\"]"},
		{"search messages --cluster-by topic --keep latest-link --view ids", "ids", "[\"m3\"]"},
		{"search messages --cluster-by topic --keep latest-text --view ids", "ids", "[\"m4\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by topic --cluster-match repeated --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\", \"m5\", \"m6\"]"},
		{"search messages --cluster-by topic --cluster-match singleton --view ids", "ids", "[\"m7\"]"},
		{"search messages --cluster-by topic --cluster-match multi-day --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match multi-month --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match same-day --view ids", "ids", "[\"m5\", \"m6\"]"},
		{"search messages --cluster-by topic --cluster-match multiple-senders --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match multiple-domains --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match shared-sender --view ids", "ids", "[\"m5\", \"m6\"]"},
		{"search messages --cluster-by topic --cluster-match changed-audience --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match shared-audience --view ids", "ids", "[\"m5\", \"m6\"]"},
		{"search messages --cluster-by topic --cluster-match mixed-tags --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match tag-changes --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match duplicate-body --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\", \"m5\", \"m6\"]"},
		{"search messages --cluster-by topic --cluster-match duplicate-content --view ids", "ids", "[\"m5\", \"m6\"]"},
		{"search messages --cluster-by topic --cluster-match varied-bodies --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match varied-subjects --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match has-reply --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match has-forward --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match has-original --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\", \"m5\", \"m6\", \"m7\"]"},
		{"search messages --cluster-by topic --cluster-match has-question --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match has-link --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match has-quote --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match latest-question --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match latest-untagged --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --cluster-match latest-reply --view ids", "ids", "[\"m1\", \"m2\", \"m3\", \"m4\"]"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-id", "rows.0.cluster-id", "\"m1\""},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-count", "rows.0.cluster-count", "4"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-first-id", "rows.0.cluster-first-id", "\"m1\""},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-last-id", "rows.0.cluster-last-id", "\"m4\""},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-first", "rows.0.cluster-first", "\"2026-03-02T09:00:00Z\""},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-last", "rows.0.cluster-last", "\"2026-04-02T11:00:00Z\""},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-days", "rows.0.cluster-days", "3"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-months", "rows.0.cluster-months", "2"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-senders", "rows.0.cluster-senders", "2"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-sender-domains", "rows.0.cluster-sender-domains", "2"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-recipients", "rows.0.cluster-recipients", "3"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-recipient-domains", "rows.0.cluster-recipient-domains", "2"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-audiences", "rows.0.cluster-audiences", "3"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-tags", "rows.0.cluster-tags", "2"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-subjects", "rows.0.cluster-subjects", "4"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-topics", "rows.0.cluster-topics", "1"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-bodies", "rows.0.cluster-bodies", "3"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-bytes", "rows.0.cluster-bytes", "54"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-words", "rows.0.cluster-words", "9"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-replies", "rows.0.cluster-replies", "2"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-forwards", "rows.0.cluster-forwards", "1"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-questions", "rows.0.cluster-questions", "4"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-links", "rows.0.cluster-links", "1"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-untagged", "rows.0.cluster-untagged", "1"},
		{"search messages --cluster-by topic --keep oldest --fields id,cluster-quoted", "rows.0.cluster-quoted", "1"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			code, out := c.run("", strings.Fields(tc.command)...)
			if code != 0 {
				t.Fatal(code, out)
			}
			checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
		})
	}
	if b, err := os.ReadFile(c.state); err != nil || string(b) != clusterState {
		t.Fatal("read changed local state", err)
	}
}
