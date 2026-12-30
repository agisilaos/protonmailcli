package app

import (
	"os"
	"strings"
	"testing"
)

const auditSample = `{
  "auth": {
    "loggedIn": true,
    "username": "sample@example.invalid"
  },
  "filters": {
    "a": {
      "id": "a",
      "name": "Bills",
      "contains": "invoice",
      "addTag": "Pay",
      "createdAt": "2026-02-01T00:00:00Z"
    },
    "b": {
      "id": "b",
      "name": "BILLS",
      "contains": "Invoice",
      "addTag": "Other",
      "createdAt": "2026-02-01T00:00:00Z"
    },
    "c": {
      "id": "c",
      "name": "Copy",
      "contains": "invoice",
      "addTag": "Pay",
      "createdAt": "2026-02-01T00:00:00Z"
    },
    "d": {
      "id": "d",
      "name": "Done",
      "contains": "paid",
      "addTag": "Pay",
      "createdAt": "2026-02-01T00:00:00Z"
    },
    "e": {
      "id": "e",
      "name": "Missing",
      "contains": "unused",
      "addTag": "Lost",
      "createdAt": "2026-02-01T00:00:00Z"
    },
    "f": {
      "id": "f",
      "name": "Phrase",
      "contains": "invoice blue",
      "addTag": "Blue",
      "createdAt": "2026-02-01T00:00:00Z"
    },
    "g": {
      "id": "g",
      "name": "Any",
      "contains": "a",
      "addTag": "All",
      "createdAt": "2026-02-01T00:00:00Z"
    },
    "h": {
      "id": "h",
      "name": " Space ",
      "contains": " red ",
      "addTag": " Red ",
      "createdAt": "2026-02-01T00:00:00Z"
    },
    "i": {
      "id": "i",
      "name": "Unique",
      "contains": "code",
      "addTag": "Only",
      "createdAt": "2026-02-01T00:00:00Z"
    }
  },
  "messages": {
    "m1": {
      "id": "m1",
      "subject": "Invoice paid",
      "body": "Invoice again",
      "tags": [
        "Pay",
        "Pay",
        "Red"
      ],
      "draftId": "d1",
      "sentAt": "2026-01-31T23:15:00Z",
      "from": "a@example.invalid",
      "to": [
        "one@lab.invalid",
        "two@lab.invalid"
      ]
    },
    "m2": {
      "id": "m2",
      "subject": "Zed",
      "body": "Invoice available",
      "tags": [
        "pay",
        "Extra"
      ],
      "draftId": "d2",
      "sentAt": "2026-02-02T10:00:00Z",
      "from": "a@example.invalid",
      "to": [
        "two@lab.invalid"
      ]
    },
    "m3": {
      "id": "m3",
      "subject": "Invoice",
      "body": "blue a",
      "tags": [],
      "draftId": "d3",
      "sentAt": "2026-02-03T10:00:00Z",
      "from": "a@example.invalid",
      "to": []
    },
    "m4": {
      "id": "m4",
      "subject": "Paid",
      "body": " ok",
      "tags": [
        "Pay"
      ],
      "draftId": "",
      "sentAt": "2026-02-04T10:00:00Z",
      "from": "b@example.invalid",
      "to": [
        "two@lab.invalid"
      ]
    },
    "m5": {
      "id": "m5",
      "subject": "alpha",
      "body": "code",
      "tags": [
        "Only",
        "Extra"
      ],
      "draftId": "d5",
      "sentAt": "2026-02-05T10:00:00Z",
      "from": "b@example.invalid",
      "to": [
        "two@lab.invalid"
      ]
    },
    "m6": {
      "id": "m6",
      "subject": "Invoice",
      "body": "arrival",
      "tags": [
        "Other"
      ],
      "draftId": "",
      "sentAt": "2026-02-06T10:00:00Z",
      "from": "b@example.invalid",
      "to": [
        "two@lab.invalid"
      ]
    },
    "m7": {
      "id": "m7",
      "subject": "alpha",
      "body": "memo",
      "tags": [
        "Pay"
      ],
      "draftId": "",
      "sentAt": "2026-02-07T10:00:00Z",
      "from": "b@example.invalid",
      "to": [
        "two@lab.invalid"
      ]
    }
  },
  "drafts": {
    "d1": {
      "id": "d1",
      "tags": [
        "Pay",
        "Red",
        "Archive"
      ],
      "sentAt": "2026-02-01T00:00:00Z"
    },
    "d2": {
      "id": "d2",
      "tags": [
        "Extra"
      ],
      "sentAt": "2026-02-01T00:00:00Z"
    },
    "d3": {
      "id": "d3",
      "tags": [
        "Ready",
        "Ready"
      ]
    },
    "d4": {
      "id": "d4",
      "tags": [
        "Open",
        "Pay"
      ]
    }
  },
  "tags": {
    "Pay": "t0",
    "All": "t1",
    "Ready": "t2",
    "Open": "t3",
    "Other": "t4",
    "Only": "t5",
    "Idle": "t6",
    "on_hold": "t7",
    " Red ": "t8"
  }
}`

func TestLocalAudits(t *testing.T) {
	c := viewFixture(t)
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	if err := os.WriteFile(c.state, []byte(auditSample), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ command, path, want string }{
		{"filter list --audit impact", "ids", "[\"h\", \"g\", \"b\", \"a\", \"c\", \"d\", \"e\", \"f\", \"i\"]"},
		{"filter list --audit dormant", "ids", "[\"h\", \"e\"]"},
		{"filter list --audit pending", "ids", "[\"g\", \"b\", \"a\", \"c\", \"f\"]"},
		{"filter list --audit partial", "ids", "[\"b\", \"a\", \"c\"]"},
		{"filter list --audit covered", "ids", "[\"d\", \"i\"]"},
		{"filter list --audit all-pending", "ids", "[\"g\", \"f\"]"},
		{"filter list --audit universal", "ids", "[\"g\"]"},
		{"filter list --audit single-hit", "ids", "[\"f\", \"i\"]"},
		{"filter list --audit majority", "ids", "[\"g\", \"b\", \"a\", \"c\"]"},
		{"filter list --audit unregistered", "ids", "[\"e\", \"f\"]"},
		{"filter list --audit untouched", "ids", "[\"h\", \"g\", \"e\", \"f\"]"},
		{"filter list --audit outside", "ids", "[\"a\", \"c\", \"d\"]"},
		{"filter list --audit target-exact", "ids", "[\"i\"]"},
		{"filter list --audit same-name", "ids", "[\"b\", \"a\"]"},
		{"filter list --audit same-pattern", "ids", "[\"b\", \"a\", \"c\"]"},
		{"filter list --audit same-action", "ids", "[\"a\", \"c\"]"},
		{"filter list --audit fan-out", "ids", "[\"b\", \"a\", \"c\"]"},
		{"filter list --audit shared-target", "ids", "[\"a\", \"c\", \"d\"]"},
		{"filter list --audit multiple-patterns", "ids", "[\"a\", \"c\", \"d\"]"},
		{"filter list --audit padded-name", "ids", "[\"h\"]"},
		{"filter list --audit padded-target", "ids", "[\"h\"]"},
		{"filter list --audit padded-pattern", "ids", "[\"h\"]"},
		{"filter list --audit phrase", "ids", "[\"f\"]"},
		{"filter list --audit single-rune", "ids", "[\"g\"]"},
		{"filter list --audit subject-only", "ids", "[\"g\", \"b\", \"a\", \"c\", \"d\"]"},
		{"filter list --audit body-only", "ids", "[\"g\", \"b\", \"a\", \"c\", \"i\"]"},
		{"filter list --audit both-fields", "ids", "[\"g\", \"b\", \"a\", \"c\"]"},
		{"filter list --audit boundary", "ids", "[\"f\"]"},
		{"filter list --audit older-mail", "ids", "[\"g\", \"b\", \"a\", \"c\", \"d\"]"},
		{"filter list --audit newer-mail", "ids", "[\"g\", \"b\", \"a\", \"c\", \"d\", \"f\", \"i\"]"},
		{"filter list --audit case-gap", "ids", "[\"a\", \"c\"]"},
		{"filter list --audit untagged", "ids", "[\"g\", \"b\", \"a\", \"c\", \"f\"]"},
		{"filter list --audit other-tags", "ids", "[\"g\", \"b\", \"a\", \"c\"]"},
		{"filter list --audit draft-linked", "ids", "[\"g\", \"b\", \"a\", \"c\", \"d\", \"f\", \"i\"]"},
		{"filter list --audit missing-draft", "ids", "[\"g\", \"i\"]"},
		{"tag list --audit footprint", "ids", "[\" Red \", \"All\", \"Archive\", \"Blue\", \"Extra\", \"Idle\", \"Lost\", \"Only\", \"Open\", \"Other\", \"Pay\", \"Ready\", \"Red\", \"on_hold\", \"pay\"]"},
		{"tag list --audit uncataloged", "ids", "[\"Archive\", \"Blue\", \"Extra\", \"Lost\", \"Red\", \"pay\"]"},
		{"tag list --audit unused", "ids", "[\"Idle\", \"on_hold\"]"},
		{"tag list --audit unassigned", "ids", "[\" Red \", \"All\", \"Idle\", \"on_hold\"]"},
		{"tag list --audit rule-only", "ids", "[\" Red \", \"All\", \"Blue\", \"Lost\"]"},
		{"tag list --audit draft-only", "ids", "[\"Archive\", \"Open\", \"Ready\"]"},
		{"tag list --audit mail-only", "ids", "[\"pay\"]"},
		{"tag list --audit everywhere", "ids", "[\"Pay\"]"},
		{"tag list --audit unmanaged", "ids", "[\"Extra\", \"Red\", \"pay\"]"},
		{"tag list --audit rule-mail", "ids", "[\"Only\", \"Other\", \"Pay\"]"},
		{"tag list --audit shared-target", "ids", "[\"Pay\"]"},
		{"tag list --audit unknown-target", "ids", "[\"Blue\", \"Lost\"]"},
		{"tag list --audit unknown-draft", "ids", "[\"Archive\", \"Extra\", \"Red\"]"},
		{"tag list --audit unknown-mail", "ids", "[\"Extra\", \"Red\", \"pay\"]"},
		{"tag list --audit open-drafts", "ids", "[\"Open\", \"Pay\", \"Ready\"]"},
		{"tag list --audit sent-drafts", "ids", "[\"Archive\", \"Extra\", \"Pay\", \"Red\"]"},
		{"tag list --audit mixed-drafts", "ids", "[\"Pay\"]"},
		{"tag list --audit draft-repeat", "ids", "[\"Pay\"]"},
		{"tag list --audit mail-repeat", "ids", "[\"Extra\", \"Pay\"]"},
		{"tag list --audit single-mail", "ids", "[\"Only\", \"Other\", \"Red\", \"pay\"]"},
		{"tag list --audit solo", "ids", "[\"Other\", \"Pay\"]"},
		{"tag list --audit companions", "ids", "[\"Extra\", \"Only\", \"Pay\", \"Red\", \"pay\"]"},
		{"tag list --audit always-paired", "ids", "[\"Extra\", \"Only\", \"Red\", \"pay\"]"},
		{"tag list --audit duplicate-mail", "ids", "[\"Pay\"]"},
		{"tag list --audit duplicate-draft", "ids", "[\"Ready\"]"},
		{"tag list --audit case-variants", "ids", "[\"Pay\", \"pay\"]"},
		{"tag list --audit catalog-case", "ids", "[\"pay\"]"},
		{"tag list --audit space-variants", "ids", "[\" Red \", \"Red\"]"},
		{"tag list --audit padded", "ids", "[\" Red \"]"},
		{"tag list --audit linked-both", "ids", "[\"Extra\", \"Pay\", \"Red\"]"},
		{"tag list --audit linked-added", "ids", "[\"pay\"]"},
		{"tag list --audit linked-absent", "ids", "[\"Archive\", \"Ready\"]"},
		{"tag list --audit missing-draft", "ids", "[\"Extra\", \"Only\"]"},
		{"tag list --audit no-reference", "ids", "[\"Other\", \"Pay\"]"},
		{"tag list --audit no-catalog-peer", "ids", "[\"Archive\", \"Blue\", \"Extra\", \"Lost\", \"Red\"]"},
		{"filter test --filter-id a --audit matches", "ids", "[\"m1\", \"m2\", \"m3\", \"m6\"]"},
		{"filter test --filter-id a --audit pending", "ids", "[\"m2\", \"m3\", \"m6\"]"},
		{"filter test --filter-id a --audit covered", "ids", "[\"m1\"]"},
		{"filter test --filter-id a --audit outside", "ids", "[\"m4\", \"m7\"]"},
		{"filter test --filter-id a --audit untouched", "ids", "[\"m5\"]"},
		{"filter test --filter-id a --audit subject-only", "ids", "[\"m3\", \"m6\"]"},
		{"filter test --filter-id a --audit body-only", "ids", "[\"m2\"]"},
		{"filter test --filter-id a --audit both-fields", "ids", "[\"m1\"]"},
		{"filter test --filter-id f --audit boundary", "ids", "[\"m3\"]"},
		{"filter test --filter-id a --audit case-gap", "ids", "[\"m2\"]"},
		{"filter test --filter-id a --audit untagged", "ids", "[\"m3\"]"},
		{"filter test --filter-id a --audit other-tags", "ids", "[\"m2\", \"m6\"]"},
		{"filter test --filter-id a --audit duplicate-target", "ids", "[\"m1\"]"},
		{"filter test --filter-id a --audit older-mail", "ids", "[\"m1\"]"},
		{"filter test --filter-id a --audit newer-mail", "ids", "[\"m2\", \"m3\", \"m6\"]"},
		{"filter test --filter-id a --audit no-reference", "ids", "[\"m6\"]"},
		{"filter test --filter-id a --audit open-draft", "ids", "[\"m3\"]"},
		{"filter test --filter-id a --audit sent-draft", "ids", "[\"m1\", \"m2\"]"},
		{"filter test --filter-id a --audit no-recipient", "ids", "[\"m3\"]"},
		{"filter test --filter-id a --audit multi-recipient", "ids", "[\"m1\"]"},
		{"filter test --filter-id a --audit by-day", "groups", "[{\"key\": \"2026-01-31\", \"count\": 1, \"ids\": [\"m1\"]}, {\"key\": \"2026-02-02\", \"count\": 1, \"ids\": [\"m2\"]}, {\"key\": \"2026-02-03\", \"count\": 1, \"ids\": [\"m3\"]}, {\"key\": \"2026-02-06\", \"count\": 1, \"ids\": [\"m6\"]}]"},
		{"filter test --filter-id a --audit by-month", "groups", "[{\"key\": \"2026-01\", \"count\": 1, \"ids\": [\"m1\"]}, {\"key\": \"2026-02\", \"count\": 3, \"ids\": [\"m2\", \"m3\", \"m6\"]}]"},
		{"filter test --filter-id a --audit by-weekday", "groups", "[{\"key\": \"Friday\", \"count\": 1, \"ids\": [\"m6\"]}, {\"key\": \"Monday\", \"count\": 1, \"ids\": [\"m2\"]}, {\"key\": \"Saturday\", \"count\": 1, \"ids\": [\"m1\"]}, {\"key\": \"Tuesday\", \"count\": 1, \"ids\": [\"m3\"]}]"},
		{"filter test --filter-id a --audit by-hour", "groups", "[{\"key\": \"10\", \"count\": 3, \"ids\": [\"m2\", \"m3\", \"m6\"]}, {\"key\": \"23\", \"count\": 1, \"ids\": [\"m1\"]}]"},
		{"filter test --filter-id a --audit by-sender", "groups", "[{\"key\": \"a@example.invalid\", \"count\": 3, \"ids\": [\"m1\", \"m2\", \"m3\"]}, {\"key\": \"b@example.invalid\", \"count\": 1, \"ids\": [\"m6\"]}]"},
		{"filter test --filter-id a --audit by-recipient", "groups", "[{\"key\": \"one@lab.invalid\", \"count\": 1, \"ids\": [\"m1\"]}, {\"key\": \"two@lab.invalid\", \"count\": 3, \"ids\": [\"m1\", \"m2\", \"m6\"]}]"},
		{"filter test --filter-id a --audit by-tag", "groups", "[{\"key\": \"Extra\", \"count\": 1, \"ids\": [\"m2\"]}, {\"key\": \"Other\", \"count\": 1, \"ids\": [\"m6\"]}, {\"key\": \"Pay\", \"count\": 1, \"ids\": [\"m1\"]}, {\"key\": \"Red\", \"count\": 1, \"ids\": [\"m1\"]}, {\"key\": \"pay\", \"count\": 1, \"ids\": [\"m2\"]}]"},
		{"filter test --filter-id a --audit by-draft", "groups", "[{\"key\": \"none\", \"count\": 1, \"ids\": [\"m6\"]}, {\"key\": \"open\", \"count\": 1, \"ids\": [\"m3\"]}, {\"key\": \"sent\", \"count\": 2, \"ids\": [\"m1\", \"m2\"]}]"},
		{"filter test --filter-id a --audit by-field", "groups", "[{\"key\": \"body\", \"count\": 1, \"ids\": [\"m2\"]}, {\"key\": \"both\", \"count\": 1, \"ids\": [\"m1\"]}, {\"key\": \"subject\", \"count\": 2, \"ids\": [\"m3\", \"m6\"]}]"},
		{"filter test --filter-id a --audit by-action", "groups", "[{\"key\": \"covered\", \"count\": 1, \"ids\": [\"m1\"]}, {\"key\": \"pending\", \"count\": 3, \"ids\": [\"m2\", \"m3\", \"m6\"]}]"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			code, out := c.run("", strings.Fields(tc.command)...)
			if code != 0 {
				t.Fatal(code, out)
			}
			checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
		})
	}
	if b, err := os.ReadFile(c.state); err != nil || string(b) != auditSample {
		t.Fatal("audit changed local state", err)
	}
}
