package app

import (
	"bytes"
	"strings"
	"testing"
)

const inspectMail = `Received: from edge
Received: from relay
Subject: =?utf-8?Q?Caf=C3=A9_update?=
X-Note: alpha
 beta
X-Note: alpha beta
X-Blank:
From: Zoe <zoe@news.invalid>
Reply-To: desk@news.invalid
To: Alex <alex+qa@east.work.invalid>, sam@home.invalid, sam@home.invalid
Cc: Sam <sam@home.invalid>, dev@work.invalid
Bcc: hidden@other.invalid
Date: Fri, 2 Jan 2026 10:00:00 +0000
Message-ID: <u@news.invalid>
List-Id: News <news.invalid>
Content-Type: multipart/mixed; boundary=z

--z
Content-Type: multipart/alternative; boundary=y

--y
Content-Type: text/plain; charset=utf-8

First   line
> old
  keep me` + "  " + `

> old
Last
--y
Content-Type: text/html; charset=utf-8

<p>Hi</p>
--y--
--z
Content-Type: application/pdf
Content-Disposition: attachment; filename=plan.pdf
Content-Transfer-Encoding: base64
Content-ID: <invoice>

QUJD
--z
Content-Type: text/plain
Content-Disposition: attachment; filename=plan.pdf

ABC
--z
Content-Type: image/png
Content-Disposition: inline
Content-ID: <logo>

xyz123
--z
Content-Type: application/octet-stream
Content-Disposition: attachment

Data
--z--`

func TestEMLInspection(t *testing.T) {
	for _, tc := range []struct{ command, path, want string }{
		{"eml headers --stdin --name-regex ^X-N", "total", "2"},
		{"eml headers --stdin --value-regex ^from.*relay$", "headers.0.name", "\"Received\""},
		{"eml headers --stdin --suffix -id", "total", "2"},
		{"eml headers --stdin --equals relay --name Received", "total", "0"},
		{"eml headers --stdin --starts-with café", "headers.0.name", "\"Subject\""},
		{"eml headers --stdin --ends-with relay", "total", "1"},
		{"eml headers --stdin --without relay --name Received", "total", "1"},
		{"eml headers --stdin --select blank", "headers.0.name", "\"X-Blank\""},
		{"eml headers --stdin --select folded", "headers.0.name", "\"X-Note\""},
		{"eml headers --stdin --select decoded", "headers.0.name", "\"Subject\""},
		{"eml headers --stdin --select non-ascii", "headers.0.name", "\"Subject\""},
		{"eml headers --stdin --select trace", "total", "2"},
		{"eml headers --stdin --select addressing", "total", "5"},
		{"eml headers --stdin --select mime", "headers.0.name", "\"Content-Type\""},
		{"eml headers --stdin --select list", "headers.0.name", "\"List-Id\""},
		{"eml headers --stdin --unique --name X-Note", "total", "1"},
		{"eml headers --stdin --sort length", "headers.0.name", "\"To\""},
		{"eml headers --stdin --names --select trace", "names", "[\"Received\", \"Received\"]"},
		{"eml headers --stdin --values --name X-Note", "values", "[\"alpha beta\", \"alpha beta\"]"},
		{"eml headers --stdin --number --name Subject", "headers.0.number", "3"},
		{"eml contacts --stdin --select named", "total", "3"},
		{"eml contacts --stdin --select unnamed", "total", "5"},
		{"eml contacts --stdin --name-contains lex", "total", "1"},
		{"eml contacts --stdin --address-is SAM@home.invalid", "total", "3"},
		{"eml contacts --stdin --address-regex ^s.*@home", "total", "3"},
		{"eml contacts --stdin --name-regex ^[AZ]", "total", "2"},
		{"eml contacts --stdin --domain-tree work.invalid", "total", "2"},
		{"eml contacts --stdin --exclude-domain home.invalid", "total", "5"},
		{"eml contacts --stdin --select plus", "total", "1"},
		{"eml contacts --stdin --local alex+qa", "total", "1"},
		{"eml contacts --stdin --select cross-role", "total", "3"},
		{"eml contacts --stdin --select singletons", "total", "5"},
		{"eml contacts --stdin --select repeated-role", "total", "2"},
		{"eml contacts --stdin --role originators", "total", "2"},
		{"eml contacts --stdin --role copies", "total", "3"},
		{"eml contacts --stdin --sort domain", "contacts.0.domain", "\"east.work.invalid\""},
		{"eml contacts --stdin --sort frequency", "contacts.0.address", "\"sam@home.invalid\""},
		{"eml contacts --stdin --roles", "roles.to", "3"},
		{"eml contacts --stdin --names --select named", "names", "[\"Zoe\", \"Alex\", \"Sam\"]"},
		{"eml contacts --stdin --total-only --role recipients", "total", "6"},
		{"eml parts --stdin --select named", "total", "2"},
		{"eml parts --stdin --select unnamed", "total", "4"},
		{"eml parts --stdin --select has-cid", "total", "2"},
		{"eml parts --stdin --select no-cid", "total", "4"},
		{"eml parts --stdin --name-regex [.]pdf$", "total", "2"},
		{"eml parts --stdin --name-is plan.pdf", "total", "2"},
		{"eml parts --stdin --name-prefix PLAN", "total", "2"},
		{"eml parts --stdin --disposition inline", "total", "1"},
		{"eml parts --stdin --under 1", "total", "2"},
		{"eml parts --stdin --min-depth 2", "total", "2"},
		{"eml parts --stdin --max-depth 1", "total", "4"},
		{"eml parts --stdin --select duplicate-digest", "total", "2"},
		{"eml parts --stdin --select duplicate-name", "total", "2"},
		{"eml parts --stdin --sha256 b5d4045c3f466fa91fe2cc6abe79232a1a57cdf104f7a26e716e0a1e2789df78", "total", "2"},
		{"eml parts --stdin --group extension", "counts.pdf", "2"},
		{"eml parts --stdin --group encoding", "counts.base64", "1"},
		{"eml parts --stdin --group charset", "counts.utf-8", "2"},
		{"eml parts --stdin --digests --kind attachment", "parts.0.sha256", "\"b5d4045c3f466fa91fe2cc6abe79232a1a57cdf104f7a26e716e0a1e2789df78\""},
		{"eml parts --stdin --wire-sizes --encoding base64", "parts.0.wireBytes", "4"},
		{"eml parts --stdin --ids --kind attachment", "ids", "[\"2\", \"3\", \"5\"]"},
		{"eml body --stdin --part 1.2", "text", "\"<p>Hi</p>\""},
		{"eml body --stdin --regex ^[FL]", "text", "\"First   line\\nLast\""},
		{"eml body --stdin --without old", "text", "\"First   line\\n  keep me  \\n\\nLast\""},
		{"eml body --stdin --starts-with FIRST", "text", "\"First   line\""},
		{"eml body --stdin --ends-with line", "text", "\"First   line\""},
		{"eml body --stdin --only-quotes", "text", "\"> old\\n> old\""},
		{"eml body --stdin --no-blank", "text", "\"First   line\\n> old\\n  keep me  \\n> old\\nLast\""},
		{"eml body --stdin --min-length 10", "text", "\"First   line\\n  keep me  \""},
		{"eml body --stdin --max-length 4", "text", "\"\\nLast\""},
		{"eml body --stdin --from-line 5", "text", "\"> old\\nLast\""},
		{"eml body --stdin --to-line 2", "text", "\"First   line\\n> old\""},
		{"eml body --stdin --skip 1 --only-quotes", "text", "\"> old\""},
		{"eml body --stdin --trim-lines --contains keep", "text", "\"keep me\""},
		{"eml body --stdin --collapse-space --head 1", "text", "\"First line\""},
		{"eml body --stdin --unquote --only-quotes", "text", "\"old\\nold\""},
		{"eml body --stdin --number --contains old", "text", "\"2: > old\\n5: > old\""},
		{"eml body --stdin --reverse --head 2", "text", "\"Last\\n> old\""},
		{"eml body --stdin --unique --only-quotes", "text", "\"> old\""},
		{"eml body --stdin --longest", "text", "\"First   line\""},
		{"eml body --stdin --after-signature", "text", "\"Sig\""},
		{"eml check --stdin --require-header Sender --counts", "counts.required_header", "1"},
		{"eml check --stdin --forbid-header Bcc --counts", "counts.forbidden_header", "1"},
		{"eml check --stdin --max-headers 12 --counts", "counts.too_many_headers", "1"},
		{"eml check --stdin --max-header-chars 60 --counts", "counts.long_header", "1"},
		{"eml check --stdin --max-subject 5 --counts", "counts.long_subject", "1"},
		{"eml check --stdin --require-to --counts", "counts.missing_to", "1"},
		{"eml check --stdin --max-recipients 3 --counts", "counts.too_many_recipients", "1"},
		{"eml check --stdin --max-domains 2 --counts", "counts.too_many_domains", "1"},
		{"eml check --stdin --max-parts 5 --counts", "counts.too_many_parts", "1"},
		{"eml check --stdin --max-attachment-count 2 --counts", "counts.too_many_attachments", "1"},
		{"eml check --stdin --max-total-bytes 10 --counts", "counts.large_message", "1"},
		{"eml check --stdin --max-body-bytes 20 --counts", "counts.large_body", "1"},
		{"eml check --stdin --max-inline-bytes 5 --counts", "counts.large_inline", "1"},
		{"eml check --stdin --require-type text/calendar --counts", "counts.missing_type", "1"},
		{"eml check --stdin --forbid-type image/png --counts", "counts.forbidden_type", "1"},
		{"eml check --stdin --require-attachment --counts", "counts.missing_attachment", "1"},
		{"eml check --stdin --require-names --counts", "counts.unnamed_attachment", "1"},
		{"eml check --stdin --duplicate-digest --counts", "counts.duplicate_digest", "1"},
		{"eml check --stdin --counts", "counts.bcc_present", "1"},
		{"eml check --stdin --only repeated_recipient", "total", "1"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			raw := inspectMail
			if strings.Contains(tc.command, "--after-signature") {
				raw = sampleEML
			}
			if strings.Contains(tc.command, "--require-to") || strings.Contains(tc.command, "--require-attachment") {
				raw = normalFields + "From: a@b\n\nHi"
			}
			var out, stderr bytes.Buffer
			code := Run(append([]string{"--json"}, strings.Fields(tc.command)...), strings.NewReader(strings.ReplaceAll(raw, "\n", "\r\n")), &out, &stderr)
			if code != 0 || stderr.Len() != 0 {
				t.Fatalf("%d %s %s", code, &out, &stderr)
			}
			checkJSONPath(t, regressionData(t, out.String()), tc.path, tc.want)
		})
	}
}

func TestEMLInspectionValidation(t *testing.T) {
	for _, command := range []string{
		"headers --name-regex [", "headers --names --values", "headers --counts --number", "headers --sort name --counts", "headers --select invalid",
		"contacts --role bad", "contacts --domain-tree .invalid", "contacts --select singletons --duplicates", "contacts --roles --addresses", "contacts --names --domains", "contacts --address-is broken", "contacts --name-regex (",
		"parts --under 2..1", "parts --min-depth 0", "parts --min-depth 3 --max-depth 1", "parts --digests --ids", "parts --wire-sizes --group type", "parts --sha256 z", "parts --select invalid", "parts --name-regex [",
		"body --part .1", "body --regex [", "body --only-quotes --no-quotes", "body --after-signature --no-signature", "body --skip -1", "body --min-length 5 --max-length 4", "body --from-line 2 --to-line 1",
		"check --max-subject -1", "check --max-domains 0x10", "check --max-headers 2147483648", "check --require-header To:", "check --forbid-header To --require-header to", "check --only unknown", "check --forbid-type text/*", "check --require-type text", "check --require-type text/html --forbid-type TEXT/HTML",
	} {
		t.Run(command, func(t *testing.T) {
			in := strings.NewReader(inspectMail)
			var out, stderr bytes.Buffer
			args := append([]string{"--json", "eml"}, strings.Fields(command)...)
			code := Run(append(args, "--stdin"), in, &out, &stderr)
			if code != 2 || in.Len() != len(inspectMail) || !strings.Contains(out.String(), "validation_error") {
				t.Fatalf("%d %s", code, &out)
			}
		})
	}
}

func TestEMLInspectionComposition(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"headers --select decoded --raw --values", sampleEML, "=?utf-8?", 0},
		{"headers --select folded --number", sampleEML, `"number":4`, 0},
		{"headers --names --name Missing", sampleEML, `"names":[]`, 0},
		{"contacts --role reply-all --select cross-role --unique --addresses", sampleEML, `"addresses":["me@work.invalid"]`, 0},
		{"contacts --select repeated-role --unique --addresses", inspectMail, `"addresses":["sam@home.invalid"]`, 0},
		{"contacts --domain-tree work.invalid", "To: a@notwork.invalid\n\nx", `"total":0`, 0},
		{"contacts --select plus", "To: \"test + tag\"@example.invalid\n\nx", `"total":1`, 0},
		{"parts --under 1.1 --wire-sizes --digests", sampleEML, `"sha256":`, 0},
		{"parts --select duplicate-digest --type application/pdf --ids", inspectMail, `"ids":["2"]`, 0},
		{"parts --kind body --wire-sizes", "Subject: empty\n\n", `"wireBytes":0`, 0},
		{"body --part 4", sampleEML, "validation_error", 2},
		{"body --part 1.2 --format plain", sampleEML, "validation_error", 2},
		{"body --unquote --trim-lines --unique --number --reverse --tail 1", "Subject: hi\n\n> café\ncafé\n> second\n", `"text":"1: café"`, 0},
		{"body --after-signature", "Subject: none\n\ntext", `"text":""`, 0},
		{"body --regex " + strings.Repeat("x", 4097), sampleEML, "validation_error", 2},
		{"body --reverse", "Subject: big\n\n" + strings.Repeat("x\n", 100001), "validation_error", 2},
		{"check --max-attachment-count 0 --only too_many_attachments", sampleEML, `"total":1`, 0},
		{"check --require-header x-blank --only required_header", inspectMail, `"total":0`, 0},
		{"check --max-subject 8 --only long_subject", sampleEML, `"total":0`, 0},
		{"check --max-domains 2 --only too_many_domains --counts", sampleEML, `"counts":{}`, 0},
	})
}

func TestEMLInactiveLineOptions(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"body --reverse=false", "Subject: test\n\nHi\n", `"text":"Hi\n"`, 0},
	})
}

func TestEMLUnboundedSelection(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"body --from-line 60000000", inspectMail, `"text":""`, 0},
		{"body --min-length 60000000", inspectMail, `"text":""`, 0},
		{"body --to-line 0", inspectMail, "validation_error", 2},
		{"body --max-length 0 --number", inspectMail, `"text":"4: "`, 0},
		{"parts --min-depth 13", inspectMail, `"total":0`, 0},
		{"parts --max-depth 0", inspectMail, "validation_error", 2},
		{"parts --group encoding", inspectMail, `"7bit":5`, 0},
		{"parts --encoding 7bit", inspectMail, `"total":5`, 0},
		{"contacts --domains --sort name", inspectMail, `"domains":[{"count":1,"domain":"east.work.invalid"}`, 0},
		{"check --max-header-chars 1 --only long_header", "X-Y: mid\nX-Y: e\nX-Y: end\n\nx", `"total":2`, 0},
	})
}
