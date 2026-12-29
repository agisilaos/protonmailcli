package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func nestedMail(depth int) string {
	s := "Content-Type: text/plain\n\nx"
	for i := 0; i < depth; i++ {
		s = fmt.Sprintf("Content-Type: multipart/mixed; boundary=z%d\n\n--z%d\n%s\n--z%d--", i, i, s, i)
	}
	return s
}
func manyParts(n int) string {
	return "Content-Type: multipart/mixed; boundary=z\n\n" + strings.Repeat("--z\n\nx\n", n) + "--z--"
}
func TestEMLLimits(t *testing.T) {
	const small = "From: x@y\n\nx"
	large := small + strings.Repeat("x", (16<<20)-len(small))
	for _, tc := range []struct{ args, input, code string }{
		{"headers --stdin", large, ""},
		{"headers --stdin", large + "x", "validation_error"},
		{"parts --stdin", nestedMail(12), ""},
		{"parts --stdin", nestedMail(13), "validation_error"},
		{"parts --stdin", manyParts(256), ""},
		{"parts --stdin", manyParts(257), "validation_error"},
		{"headers", "", "validation_error"},
		{"headers --stdin --file unused", small, "validation_error"},
		{"headers --stdin --first --last", small, "validation_error"},
		{"thread --stdin", "bogus", "validation_error"},
		{"lists --stdin --scheme file", small, "validation_error"},
		{"contacts --stdin", "From: broken\n\nx", "validation_error"},
		{"parts --stdin", "Content-Type: multipart/mixed\n\nx", "validation_error"},
		{"parts --stdin", "Content-Transfer-Encoding: base64\n\n!", "validation_error"},
		{"body --stdin", "Content-Type: text/plain; charset=bogus\n\nx", "validation_error"},
		{"body --stdin --head 1 --tail 2", small, "validation_error"},
		{"extract --stdin --name x", fileEML, "validation_error"},
		{"extract --stdin --cid a", fileEML, "validation_error"},
		{"extract --stdin --part 7", fileEML, "validation_error"},
		{"extract --stdin --part 1 --text --digest", fileEML, "validation_error"},
		{"check --stdin --max-attachment -1", small, "validation_error"},
		{"bad --stdin", small, "usage_error"},
		{"body --stdin --bad", small, "usage_error"},
	} {
		t.Run(tc.args, func(t *testing.T) {
			var out, stderr bytes.Buffer
			args := append([]string{"--json", "eml"}, strings.Fields(tc.args)...)
			exit := Run(args, strings.NewReader(tc.input), &out, &stderr)
			var env struct {
				OK    bool
				Error struct{ Code string }
			}
			want := 0
			if tc.code != "" {
				want = 2
			}
			if json.Unmarshal(out.Bytes(), &env) != nil || exit != want || env.OK != (want == 0) || env.Error.Code != tc.code {
				t.Fatalf("exit %d %s %s", exit, &out, &stderr)
			}
		})
	}
}
func TestEMLFileAndControls(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", mode)
		dir := t.TempDir()
		file := filepath.Join(dir, "saved mail.eml")
		if err := os.WriteFile(file, []byte("Subject: Test\n\n\u202e\x1b"), 0600); err != nil {
			t.Fatal(err)
		}
		var out, stderr bytes.Buffer
		args := []string{"--config", dir, "--state", dir, "eml", "body", "--file", file}
		if Run(args, nil, &out, &stderr) != 0 || !strings.Contains(out.String(), `\u202e\u001b`) {
			t.Fatalf("unsafe output %q %s", out.String(), &stderr)
		}
	}
}

func TestEMLDisplayAndEmptyRecipients(t *testing.T) {
	for _, args := range [][]string{{"eml", "contacts", "--stdin"}, {"eml", "body", "--stdin"}, {"--plain", "eml", "body", "--stdin"}} {
		var out, stderr bytes.Buffer
		exit := Run(args, strings.NewReader("To: me@work.invalid\nBcc: \n\n<x>\u202e"), &out, &stderr)
		if exit != 0 || strings.Contains(out.String(), "\u202e") || args[1] == "body" && !strings.Contains(out.String(), "<x>") {
			t.Errorf("%v exit %d %q", args, exit, out.String())
		}
	}
}
func TestEMLRepeatedFieldsAndInlineText(t *testing.T) {
	for _, tc := range []struct{ args, input, match string }{
		{"thread --id first@b", "In-Reply-To: <first@b> <second@b>\n\nx", `"matches":true`},
		{"check", "Bcc:\nBcc: someone@b\n\nx", "bcc_present"},
		{"body", "Content-Type: multipart/related; boundary=m\n\n--m\nContent-Type: text/html\nContent-ID: <root>\nContent-Disposition: inline\n\nHello\n--m--", `"text":"Hello"`},
	} {
		var out, stderr bytes.Buffer
		args := append([]string{"--json", "eml"}, strings.Fields(tc.args)...)
		if Run(append(args, "--stdin"), strings.NewReader(tc.input), &out, &stderr) != 0 || !strings.Contains(out.String(), tc.match) {
			t.Errorf("%v %s", args, &out)
		}
	}
}

func TestEMLRelatedRootAndValidation(t *testing.T) {
	const root = "Content-Type: text/html\nContent-ID: <main>\n\nHello"
	const resource = "Content-Type: text/plain\nContent-ID: <note>\n\nResource"
	const related = "Content-Type: multipart/related; boundary=m"
	const explicit = related + "; start=\"<main>\"\n\n--m\n" + resource + "\n--m\n" + root + "\n--m--"
	const implicit = related + "\n\n--m\n" + root + "\n--m\n" + resource + "\n--m--"
	for _, tc := range []struct {
		args, input, match string
		exit               int
	}{
		{"body", explicit, `"text":"Hello"`, 0},
		{"body", implicit, `"text":"Hello"`, 0},
		{"parts --kind inline", explicit, `"cid":"note"`, 0},
		{"check", implicit, "no_plain", 0},
		{"contacts --role=", sampleEML, "validation_error", 2},
		{"parts", "Content-Type: nonsense\n\nHi", "validation_error", 2},
	} {
		var out, stderr bytes.Buffer
		args := append([]string{"--json", "eml"}, strings.Fields(tc.args)...)
		if Run(append(args, "--stdin"), strings.NewReader(tc.input), &out, &stderr) != tc.exit || !strings.Contains(out.String(), tc.match) {
			t.Errorf("%v %s", args, &out)
		}
	}
}
func TestEMLNamedRootsAndRecipients(t *testing.T) {
	const related = "Content-Type: multipart/related; boundary=m\n\n--m\nContent-Type: text/html\nContent-ID: <main>\nContent-Disposition: inline; filename=index.html\n\nHello\n--m--"
	const file = "Content-Disposition: attachment; filename*=iso-8859-1''caf%E9.txt\n\nHi"
	const quoted = `To: "first last"@example.org` + "\n\nHi"
	for _, tc := range []struct {
		args         []string
		input, match string
		exit         int
	}{
		{[]string{"body"}, related, `"text":"Hello"`, 0},
		{[]string{"parts"}, file, `"name":"café.txt"`, 0},
		{[]string{"contacts", "--exclude", `"first last"@example.org`}, quoted, `"total":0`, 0},
		{[]string{"contacts", "--role", "cc"}, "Cc:\n\nx", "validation_error", 2},
		{[]string{"check"}, "Cc:\n\nx", "invalid_address", 0},
	} {
		var out, stderr bytes.Buffer
		args := append([]string{"--json", "eml"}, tc.args...)
		if Run(append(args, "--stdin"), strings.NewReader(tc.input), &out, &stderr) != tc.exit || !strings.Contains(out.String(), tc.match) {
			t.Errorf("%v %s", args, &out)
		}
	}
}
func TestEMLReplyAndRelatedNames(t *testing.T) {
	const related = "Content-Type: multipart/related; boundary=m\n\n--m\nContent-Type: text/html; name=index.html\n\nHello\n--m--"
	const quoted = `To: "first last"@example.org` + "\n\nHi"
	for _, tc := range []struct {
		args, input, match string
		exit               int
	}{
		{"body", related, `"text":"Hello"`, 0},
		{"contacts --role reply", "From: user@b\nReply-To:\n\nx", "validation_error", 2},
		{"contacts --addresses", quoted, `\"first last\"@example.org`, 0},
	} {
		var out, stderr bytes.Buffer
		args := append([]string{"--json", "eml"}, strings.Fields(tc.args)...)
		if Run(append(args, "--stdin"), strings.NewReader(tc.input), &out, &stderr) != tc.exit || !strings.Contains(out.String(), tc.match) {
			t.Errorf("%v %s", args, &out)
		}
	}
}
func TestEMLContinuedNamesAndMailboxIdentity(t *testing.T) {
	const file = "Content-Disposition: attachment; filename*0*=utf-8''bad%FF; filename*1*=.txt\n\nx"
	const sender = "Sender: a@example.org, b@example.org\n\nx"
	const repeated = "To: Σ@example.org, ς@example.org\n\nx"
	for _, tc := range []struct {
		args, input, match string
		exit               int
	}{
		{"parts", file, "validation_error", 2},
		{"parts", strings.Replace(file, "%FF", "%C3%A9", 1), "badé.txt", 0},
		{"contacts", sender, "validation_error", 2},
		{"check", sender, "invalid_address", 0},
		{"contacts --unique", repeated, `"total":1`, 0},
		{"check", repeated, "repeated_recipient", 0},
	} {
		var out, stderr bytes.Buffer
		args := append([]string{"--json", "eml"}, strings.Fields(tc.args)...)
		if Run(append(args, "--stdin"), strings.NewReader(tc.input), &out, &stderr) != tc.exit || !strings.Contains(out.String(), tc.match) {
			t.Errorf("%v %s", args, &out)
		}
	}
}

type emlExample struct {
	args, input, match string
	exit               int
}

func checkSavedMessages(t *testing.T, tests []emlExample) {
	t.Helper()
	for _, tc := range tests {
		var out, stderr bytes.Buffer
		args := append([]string{"--json", "eml"}, strings.Fields(tc.args)...)
		if Run(append(args, "--stdin"), strings.NewReader(tc.input), &out, &stderr) != tc.exit || !strings.Contains(out.String(), tc.match) {
			t.Errorf("%v %s", args, &out)
		}
	}
}
func TestEMLCommentsAndLiteralNames(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"contacts --role sender", "Sender: one@x\nSender: two@x\n\nx", "validation_error", 2},
		{"thread", "In-Reply-To: <real@host> (copy (see <note@host>))\n\nx", `"parent":"real@host"`, 0},
		{"parts", "Content-Disposition: attachment; filename*=utf-8''%3D%3FUTF-8%3FQ%3Freport%3F%3D\n\nx", "=?UTF-8?Q?report?=", 0},
		{"contacts --contains ς", "From: Σ@x\n\nx", `"total":1`, 0},
	})
}
func TestEMLHeaderSemantics(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"headers --omit Bcc", "Bcc : private@example.org\n\nx", "validation_error", 2},
		{"parts", "Content-Disposition: attachment; filename*=Shift_JIS''%81\n\nx", "validation_error", 2},
		{"contacts --role recipients", "Bcc: (undisclosed)\n\nx", `"total":0`, 0},
		{"check", "Bcc: (undisclosed)\nFrom: a@b\n" + normalFields + "\nx", `"total":0`, 0},
		{"lists", "List-Id: \"Team <old.example>\" <new.example>\n\nx", `"id":"new.example"`, 0},
		{"contacts --domains", "To: a@Σ.example, b@ς.example\n\nx", `"count":2`, 0},
	})
}
func TestEMLMailtoAndDomainGroups(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <mailto:a@b?Subject=a+b>\n\nx", `"subject":"a+b"`, 0},
		{"lists", "List-Post: NO (disabled)\n\nx", `"postingDisabled":true`, 0},
		{"parts", "Content-Disposition: attachment; filename*=utf-8''a%0D%0Ab\n\nx", `"name":"a\r\nb"`, 0},
		{"contacts --domain i.example", "To: a@İ.example\n\nx", `"total":0`, 0},
	})
}
func TestEMLChildHeadersAndSpelling(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"body", "Content-Type: multipart/mixed; boundary=z\n\n--z\nContent-Disposition : attachment\n\nx\n--z--", "validation_error", 2},
		{"parts", "Content-Disposition: attachment; filename=\"=?UTF-8?B?/w==?=\"\n\nx", "validation_error", 2},
		{"contacts --domains --sort address", "To: z@Example.org, a@example.org\n\nx", "Example.org", 0},
	})
}
func TestEMLMailZonesAndContinuedLegacyText(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"parts", "Content-Disposition: attachment; filename*0*=iso-8859-1''caf; filename*1*=%E9.txt\n\nx", "café.txt", 0},
		{"thread", "Date: 2 Jan 2025 10:30:00 EST\n\nx", "2025-01-02T15:30:00Z", 0},
		{"headers --repeated", "X/Tag: one\nx/tag: two\n\nx", `"total":2`, 0},
	})
}
func TestEMLContentIdentifiersAndMailboxSyntax(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"extract --cid main", "Content-ID: <main> (root)\n\nx", `"part":"1"`, 0},
		{"contacts", "Sender: Team: a@b;\n\nx", "validation_error", 2},
		{"parts", "Content-Disposition: attachment; filename=\"�.txt\"\n\nx", "�.txt", 0},
	})
}
func TestEMLFoldedAddressesAndFilenameCharsets(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"contacts", "To: \"first\r\n  last\"@example.org\r\n\r\nx", "first  last", 0},
		{"parts", "Content-Disposition: attachment; filename=\"=?US-ASCII?B?/w==?=\"\n\nx", "validation_error", 2},
		{"parts", "Content-Disposition: attachment; filename*=UTF-16BE''%FF%FD%00a\n\nx", "�a", 0},
		{"contacts", "Sender: Team: <\"a>b\"@x>; (office)\n\nx", "validation_error", 2},
	})
}
func TestEMLExcludeGroup(t *testing.T) {
	var out, stderr bytes.Buffer
	if Run([]string{"--json", "eml", "contacts", "--stdin", "--exclude", "Team: me@example.org;"}, strings.NewReader(sampleEML), &out, &stderr) != 2 {
		t.Fatal("accepted group as a mailbox")
	}
}
func TestEMLLiteralWordPrefix(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"parts", "Content-Disposition: attachment; filename=\"=?utf-8?Q?literal\"\n\nx", "=?utf-8?Q?literal", 0},
	})
}
func TestEMLFoldedPartAndList(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"parts", "Content-Type: multipart/mixed; boundary=z\r\n\r\n--z\r\nContent-Disposition: attachment; filename=\"first\r\n  last.txt\"\r\n\r\nx\r\n--z--", `"name":"first  last.txt"`, 0},
		{"contacts --role reply", "Reply-To: (desk) desk@example.org\n\nx", "desk@example.org", 0},
		{"lists", "List-Unsubscribe: <https://news.invalid/\n leave>\n\nx", "https://news.invalid/leave", 0},
	})
}
func TestEMLOpaqueDispositionAndRepeatedParameters(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"body", "Content-Type: multipart/mixed; boundary=z\nContent-Disposition: custom\n\n--z\n\nx\n--z--", "validation_error", 2},
		{"contacts", "To: alice@example.org, (desk) bob@example.org\n\nx", `"total":2`, 0},
		{"parts", "Content-Disposition: attachment; filename*0=a; filename*0=a; filename*1=b\n\nx", "validation_error", 2},
	})
}
func TestEMLExtendedParameterValidation(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"body", "Content-Type: text/plain; name=private.txt; name*=utf-8''\n\nx", "validation_error", 2},
		{"parts", "Content-Type: text/plain; charset*0=utf-8; charset*2=other\n\nx", "validation_error", 2},
		{"body", "Content-Transfer-Encoding: base64 (binary data)\n\neA==", `"text":"x"`, 0},
	})
}
func TestEMLFilenameIntegrity(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"body", "Content-Type: text/plain; name=\"=?UTF-8?B??=\"\n\nx", "validation_error", 2},
		{"parts", "Content-Disposition: attachment; filename=\"bad\xff(x)\"\n\nx", "validation_error", 2},
	})
}
func TestEMLExactPayloadAndDates(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"extract --part 1", "Content-Type: multipart/mixed; boundary=z\r\n\r\n--z\r\nContent-Type: application/octet-stream\r\n\r\nx\n--z\nfoo\n bar\r\n--z--", `"bytes":14`, 0},
		{"body", "Content-Type: text/plain; name=\"\"\n\nx", "validation_error", 2},
		{"contacts", "Reply-To: <desk@example.org (office)>\n\nx", "desk@example.org", 0},
		{"check", "Date: 2 Jan 2025 10:30:00 +0200 +0000\n\nx", "invalid_date", 0},
	})
}
func TestEMLSenderFallbackAndMessageIDs(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"contacts", "Sender: <desk@example.org (office)>\n\nx", "desk@example.org", 0},
		{"parts", "Content-Disposition: attachment; filename=\"\"; filename*=utf-8''report.txt\n\nx", "validation_error", 2},
		{"check", "Message-ID: <a,b@example.org>\n\nx", "invalid_id", 0},
	})
}
func TestEMLDateAndFilenameBoundaries(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"check", "Date: 2 Jan 2025 10:30:00 +0200 11:30:00 +0000\n\nx", "invalid_date", 0},
		{"parts", "Content-Disposition: attachment; filename*0*=utf-8''report; filename*1*=\"\"\n\nx", "validation_error", 2},
		{"check", "Content-Disposition: attachment; filename=\"a\u202eb.txt\"\n\nx", "unsafe_name", 0},
	})
}
func TestEMLReplyCommentsAndLiterals(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"contacts", "Reply-To: <desk(office)@example.org>\n\nx", "desk@example.org", 0},
		{"thread", "Message-ID: <a@[x<other@host>y]>\n\nx", `"id":"a@[x\u003cother@host\u003ey]"`, 0},
	})
}
func TestEMLRepeatedInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.eml")
	if err := os.WriteFile(path, []byte(sampleEML), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--file=", "--file", path}, {"--file", path, "--file", path}, {"--stdin", "--stdin"}} {
		var out, stderr bytes.Buffer
		if Run(append([]string{"--json", "eml", "headers"}, args...), strings.NewReader(sampleEML), &out, &stderr) != 2 {
			t.Errorf("accepted %v", args)
		}
	}
}
func TestEMLFoldedMailAndContainerIDs(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"contacts", "Reply-To: <desk@example.org\r\n >\r\n\r\nx", "desk@example.org", 0},
		{"thread", "References: <real@[a\"b]> (copy <note@host>)\n\nx", `"parent":"real@[a\"b]"`, 0},
		{"check", "Content-Type: multipart/mixed; boundary=z\nContent-ID: <a>\n\n--z\nContent-ID: <a>\n\nx\n--z--", "duplicate_cid", 0},
	})
}
func TestEMLSelectorAmbiguityAndNames(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"extract --cid a", "Content-Type: multipart/mixed; boundary=z\nContent-ID: <a>\n\n--z\nContent-ID: <a>\n\nx\n--z--", "validation_error", 2},
		{"lists", "List-Help: <mailto:bad%ZZ@example.org>\n\nx", `"total":0`, 0},
		{"headers", "x/FOO: a\n\nx", `"name":"X/foo"`, 0},
	})
}
func TestEMLTruncatedMultipartAndYear(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"parts", "Content-Type: multipart/mixed; boundary=z\n\n--z\n\nx\n--z\n", "validation_error", 2},
		{"thread", "Date: 2 Jan 60 10:30 +0000\n\nx", "1960-01-02T10:30:00Z", 0},
	})
}
func TestEMLExplicitStartsAndEmptyBody(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"parts", "Content-Type: multipart/related; boundary=m; start=\"<>\"\n\n--m\n\nx\n--m--", "validation_error", 2},
		{"parts", "Content-Disposition: attachment; filename*0*=utf-8''report; filename*1*=utf-8''final.txt\n\nx", "validation_error", 2},
		{"body --quote --stats", "Subject: Test\n\n", `"characters":0`, 0},
	})
}
func TestEMLRepeatedThreadFieldsAndLeadingFolds(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <one@x>\nReferences: <two@x>\nIn-Reply-To: <three@x>\nIn-Reply-To: <four@x>\n\nx", `"ancestors":4`, 0},
		{"thread", "Date: Thu,2 Jan 2025 10:30 +0000\n\nx", "2025-01-02T10:30:00Z", 0},
		{"headers --raw", "X-Note:\r\n\t  value\r\n\r\nx", `"value":"\t  value"`, 0},
	})
}
func TestEMLMailtoQueryAndLanguages(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Help: <mailto:?to=help+desk@example.org&subject=A+B>\n\nx", "help+desk@example.org", 0},
		{"parts", "Content-Disposition: attachment; filename*=utf-8'bad%ZZ'report.txt\n\nx", "validation_error", 2},
	})
}
func TestEMLMailTargetsAndBase64(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"body", "Content-Transfer-Encoding: base64\n\neA== \t", "\"text\":\"x\"", 0},
		{"lists", "List-Help: <mailto:a@b?to=c@d&TO=e@f>\n\nx", "a@b,c@d,e@f", 0},
	})
}
func TestEMLExactIdsAndMailtoLists(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Help: <mailto:a@b?to=bad>\n\nx", `"total":0`, 0},
		{"extract --cid invoice", "Content-ID: <<invoice>>\n\nx", "validation_error", 2},
		{"thread --id <<a@b>", "Message-ID: <a@b>\n\nx", "validation_error", 2},
	})
}
func TestEMLLegacyBodyAndNestedIDs(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"body", "Content-Type: text/plain; charset=Shift_JIS\n\n\x81", "validation_error", 2},
		{"lists", "List-Help: <mailto:a@b,,c@d>\n\nx", `"total":0`, 0},
		{"thread", "References: <<false@x>><one@x><two@x>\n\nx", `"ancestors":2`, 0},
	})
}
func TestEMLMailTargetsAndNestedAncestors(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Help: <mailto:Team:a@b;(office)>\n\nx", `"total":0`, 0},
		{"parts", "Content-ID: <a\xff>\n\nx", "validation_error", 2},
		{"thread", "References: <bad<false@example.org>tail><one@x>\n\nx", `"ancestors":1`, 0},
	})
}
func TestEMLOuterListTokens(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <<https://example.org/leave>>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
		{"lists", "List-Help: <mailto:a@example.org?to>\n\nx", `"total":0`, 0},
	})
}
func TestEMLListTargetValidity(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <https://example.org:99999/leave>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
		{"lists", "List-Help: <mailto:a@b?subject=%FF>\n\nx", `"total":0`, 0},
	})
}
func TestEMLLinksAndOutput(t *testing.T) {
	var stderr bytes.Buffer
	if Run([]string{"eml", "body", "--stdin"}, strings.NewReader(sampleEML), &failingOutput{}, &stderr) != 1 || strings.Count(stderr.String(), "sink closed") != 1 {
		t.Errorf("%s", &stderr)
	}
}
func TestEMLLinksAndOutputFields(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Help: <mailto:a@b?cc=bad>\n\nx", `"total":0`, 0},
		{"lists", "List-Help: <mailto:a@b?body=%00>\n\nx", `"total":0`, 0},
	})
}
func TestEMLMixedLinesAndLinkSyntax(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"contacts", "Subject: hello\n\r\nTo: body@example.org\n\ntext", `"total":0`, 0},
		{"lists", "List-Help: <https://example.org/leave%00>\n\nx", `"total":0`, 0},
		{"lists", "List-Help: <mailto://?to=a@example.org>\n\nx", `"total":0`, 0},
	})
}
func TestEMLRawFieldsAndContentComments(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Help: <mailto:a@b?subject=x=y>\n\nx", `"total":0`, 0},
		{"lists", "List-Help: <mailto:a@b?subject=x%3Dy>\n\nx", "x=y", 0},
		{"extract --cid desk@example.org", "Content-ID: <desk(office)@example.org>\n\nx", `"part":"1"`, 0},
	})
}
func TestEMLExtensionFields(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"body", "Content-Type: multipart/mixed; boundary=z\n\n--z\nX/Tag: value\n\nHello\n--z--", "Hello", 0},
	})
}
func TestEMLFallbackSafetyAndQuotedCIDs(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"check", "Content-Disposition: attachment; filename=\"../report.txt\"; filename*=utf-8''report.txt\n\nx", "unsafe_name", 0},
		{"lists", "List-Help: <mailto:a@b?subject=one?two>\n\nx", `"total":0`, 0},
		{"parts", "Content-ID: <\"first last\"@example.org>\n\nx", "first last", 0},
	})
}
func TestEMLHeaderSizeAndSender(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Help: <mailto:a@b?sender=x@y,z@w>\n\nx", `"total":0`, 0},
		{"headers --counts", "X:" + strings.Repeat("x", (1<<20)-2) + "\r\n\r\nx", `"total":1`, 0},
	})
}
func TestEMLMailPathsAndQuotedIds(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Help: <mailto:a@b&cc=other>\n\nx", `"total":0`, 0},
		{"parts", "Content-ID: \"\" <desk@example.org>\n\nx", "validation_error", 2},
	})
}
func TestEMLPartialContacts(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"check", "To: a@b\nTo: broken\nCc: a@b\n\nx", "repeated_recipient", 0},
	})
}
func TestEMLListRecovery(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <mailto:bad\"@example.org>, <https://example.org/leave>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":true`, 0},
	})
}
func TestEMLListTargetComments(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <mailto:bad\"@x>, (see <https://example.org/leave>)\n\nx", `"total":0`, 0},
		{"lists", "List-Help: <https://example.org/help>, (unfinished\n\nx", `"total":1`, 0},
	})
}
func TestEMLMissingTargetClose(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <mailto:broken, <https://example.org/leave>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":true`, 0},
	})
}
func TestEMLInterveningComments(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <mailto:broken, (alternative) <https://example.org/leave>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":true`, 0},
		{"thread", "References: <root@example.org> (unfinished\n\nx", "root@example.org", 0},
	})
}
func TestEMLLiteralURLPunctuation(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <https://example.org/a,(b>, <https://example.org/leave>\n\nx", `"total":2`, 0},
	})
}
func TestEMLQuotedListAndTextBytes(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: \"broken, <https://example.org/leave>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":true`, 0},
		{"lists", "List-Help: \"hidden, <https://example.org/help>\"\n\nx", `"total":0`, 0},
		{"extract --part 1 --text", "Content-Type: text/plain\r\n\r\none\r\ntwo", `"text":"one\r\ntwo"`, 0},
	})
}
func TestEMLCommentWhitespace(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: (note\\ (inner) <https://example.org/leave>)\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
	})
}
func TestEMLMalformedTransferAndQuoteRecovery(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: \"broken, <https://example.org/leave>, (see \"notes\")\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":true`, 0},
		{"extract --digest --part 1", "Content-Transfer-Encoding: quoted-printable\n\nx=", "validation_error", 2},
		{"extract --digest --part 1", "Content-Transfer-Encoding: quoted-printable\n\nx=ZZ", "validation_error", 2},
	})
}
func TestEMLTrailingCommentsAndEncodedSegments(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: \"broken, <https://example.org/leave> (see \"notes\")\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":true`, 0},
		{"parts", "Content-Disposition: attachment; filename*0=report; filename*1*=%C3%A9.txt\n\nx", "validation_error", 2},
	})
}
func TestEMLQuotedProseAndSeparatorComments(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: \"hidden, <https://example.org/leave> (draft\"\n\nx", `"total":0`, 0},
		{"lists", "List-Unsubscribe: <mailto:broken, (see > <https://example.org/old>) <mailto:leave@example.org>\n\nx", `"total":1`, 0},
	})
}
func TestEMLIndependentLiteralParentheses(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <https://example.org/a,(b>, <https://example.org/c)>\n\nx", `"total":2`, 0},
	})
}
func TestEMLIndependentQuotesAndNestedComments(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: \"hidden, <https://old.example> (draft\", <http://real.example/c)>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
		{"thread", "References: <bad(comment > <fake@x> )@x> <real@x>\n\nx", `"root":"real@x"`, 0},
	})
}
func TestEMLTerminalSeparatorComments(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <mailto:broken, (see > <https://old.example>)\n\nx", `"total":0`, 0},
		{"lists", "List-Unsubscribe: \"hidden, <https://old.example> (draft\" (note), <http://real.example/c)>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
	})
}
func TestEMLCompleteTargetsWithCommas(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Help: <https://a.example/a,(b>, <https://b.example/c),d>\n\nx", `"total":2`, 0},
		{"lists", "List-Unsubscribe: <mailto:broken, \"hidden, <https://old.example>\", <http://real.example>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
	})
}
func TestEMLQuotedSeparatorNotes(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <mailto:broken, (see > <https://old.example>) \"label\" <http://real.example>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
		{"lists", "List-Unsubscribe: \"broken, <https://real.example>, (see \"notes\", text)\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":true`, 0},
	})
}
func TestEMLInertCommentAndOpenLiteral(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <mailto:broken, (see >, <https://old.example>) <http://real.example>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
		{"thread", "References: <bad@[oops> <real@example.org>\n\nx", "real@example.org", 0},
	})
}
func TestEMLInertAnglesAndLaterLiterals(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <mailto:broken, (see >, <https://old.example> if x < y)\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
		{"thread", "References: <bad@[oops> <real@[127.0.0.1]>\n\nx", "real@[127.0.0.1]", 0},
	})
}
func TestEMLURLBeforeDescription(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Help: <https://a.example/a,(b>, \"topic)\" <https://b.example/>\n\nx", `"total":2`, 0},
	})
}
func TestEMLFoldedSchemes(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Help: <https:\r\n //a.example/a,(b>, <https:\r\n //b.example/c)>\r\n\r\nx", `"total":2`, 0},
	})
}
func TestEMLLaterQuotes(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: \"broken, <https://real.example>, \"label\" <mailto:a@b>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":true`, 0},
		{"thread", "References: <bad\"@x> <real@example.org>\n\nx", "real@example.org", 0},
	})
}
func TestEMLPaddedDescriptions(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: \"broken, <https://real.example>, \" label\" <mailto:a@b>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":true`, 0},
	})
}
func TestEMLBalancedQuotesAndDots(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: \"hidden, <https://old.example>,\", \"label\" <mailto:a@b>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
		{"extract --cid desk.sales@example.org", "Content-ID: <desk(note).sales@example.org>\n\nx", `"part":"1"`, 0},
	})
}
func TestEMLQuotedListURLAfterBrokenText(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: \"broken, <mailto:real@x>, \"see <https://old.example>\" <mailto:other@x>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
	})
}
func TestEMLCommasAndLiteralEnds(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: \"broken, <mailto:real@x>, \"<https://old.example/a,b>\" <mailto:other@x>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
		{"thread", "References: <bad@[oops><real@x>(note])\n\nx", "real@x", 0},
	})
}
func TestEMLNestedListCommentsAndPreflight(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <mailto:broken, (see <https://old.example/(> nested), <https://hidden.example>) <http://real.example>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
		{"thread --id invalid", "", "invalid message ID selector", 2},
	})
}
func TestEMLQuotesAcrossComments(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: \"hidden, <https://old.example> (draft\", (see <https://x/(>)) <mailto:a@b>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
	})
}
func TestEMLQuotedNotesAndCID(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: \"hidden, <https://old.example> (draft\", (5\") <http://real.example/c)>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
		{"extract --cid img@[a(b)c]", "Content-ID: <img@(note)[a(b)c]>\n\nx", `"part":"1"`, 0},
	})
}
func TestEMLLiteralQuotesAndReferences(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <\"(\"@example.org> <real@example.org>\n\nx", "real@example.org", 0},
		{"extract --cid img@[a\"b]", "Content-ID: <img@[a\"b] (note)>\n\nx", `"part":"1"`, 0},
	})
}
func TestEMLDescriptionsAndUTF16(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Help: \"open (\" <https://a.example/a,(b>, <https://b.example/c)>\n\nx", `"total":2`, 0},
		{"body", "Content-Type: text/plain; charset=UTF-16\n\n\xff\xfe\xfd\xffa\x00", "�a", 0},
		{"body", "Content-Type: text/plain; charset=UTF-16\n\n\xff\xfd\x00a", "�a", 0},
	})
}
func TestEMLInvalidLocalBoundary(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <bad\"@x> (quote \"@y > <fake@x>) <real@x>\n\nx", `"root":"real@x"`, 0},
	})
}
func TestEMLQuotedLiteralCID(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"parts", "Content-ID: <\"first last\"@[example]>\n\nx", "first last", 0},
		{"parts", "Content-ID: <\"first last\"@[a(b)c]>\n\nx", "first last", 0},
	})
}
func TestEMLOpaqueIDsAndDescriptions(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <\"old\"@[a>b<fake@x>c]> <real@x>\n\nx", `"root":"real@x"`, 0},
		{"lists", "List-Unsubscribe: \"broken, <https://real.example>, \" <https://old.example>, text\" <mailto:a@b>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", "real.example", 0},
	})
}
func TestEMLMalformedNeighbors(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <\"bad@x> (quote \"@y > <fake@x>) <real@x>\n\nx", `"root":"real@x"`, 0},
		{"lists", "List-Unsubscribe: \"hidden, <https://old.example>,\" <mailto:a@b>, broken, \"more\" <mailto:b@c>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
	})
}
func TestEMLDescriptionsAfterEntries(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <\"(\"@ example.org> <real@x>\n\nx", "real@x", 0},
		{"lists", "List-Unsubscribe: \"hidden, <https://old.example>,\" <mailto:a@b>, <mailto:b@c> \"more\"\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
	})
}
func TestEMLIndependentDescriptionsAndQuotedCFWS(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <\"a> <fake@x>\"(note)@example.org> <real@x>\n\nx", `"root":"real@x"`, 0},
		{"lists", "List-Unsubscribe: \"hidden, <https://old.example>,\" <mailto:a@b>, \"open (\" <http://real.example/)>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
	})
}
func TestEMLTrailingCommentsAndUnfinishedText(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <\"" + strings.Repeat("(", 80000) + "\"@example.org> <real@x>" + strings.Repeat(")", 80000) + "\n\nx", "real@x", 0},
		{"thread", "References: <\"a> <fake@x>\"@example.org(note)> <real@x>\n\nx", `"root":"real@x"`, 0},
		{"lists", "List-Unsubscribe: \"hidden, <https://old.example>,\" <mailto:a@b>, \"unfinished\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
	})
}
func TestEMLLeadingNotesAndMailFragments(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <(note)\"a> <fake@x>\"@example.org> <real@x>\n\nx", `"root":"real@x"`, 0},
		{"lists", "List-Help: <mailto:user@example.org?subject=hello#>\n\nx", `"total":0`, 0},
		{"lists", "List-Help: <mailto:user@example.org?subject=hello%23>\n\nx", "hello#", 0},
	})
}
func TestEMLTerminalQuoteAndNeighbors(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <\"a>(b\"@x> <real@x> <\"c)\"@x>\n\nx", "real@x", 0},
		{"lists", "List-Unsubscribe: \"hidden, <https://old.example>,\" <mailto:a@b>, \"\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
	})
}
func TestEMLInertNotesAndURLBoundaries(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <\"bad@x> (quote \"@y > <fake@x> \"note\") <real@x>\n\nx", `"root":"real@x"`, 0},
		{"lists", "List-Unsubscribe: <mailto:bad,(x>, <https://good.example/)>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":true`, 0},
	})
}
func TestEMLConsecutiveReferenceNotes(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <\"bad@x> (first) (quote \"@y > <fake@x>) <real@x>\n\nx", `"root":"real@x"`, 0},
	})
}
func TestEMLNonMailboxNotes(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <\"bad> (quote \"@y > <fake@x>) <real@x>\n\nx", `"root":"real@x"`, 0},
	})
}
func TestEMLInterveningText(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <\"bad> junk (quote \"@y > <fake@x>) <real@x>\n\nx", `"root":"real@x"`, 0},
	})
}
func TestEMLLaterDomainsAndWebLinks(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <\"a>(b\"@x> <real@x> <user@[)]>\n\nx", `"ancestors":2`, 0},
		{"lists", "List-Unsubscribe: \"hidden, <https://old.example> (draft\" \"label\" <http://real.example/c)>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
	})
}
func TestEMLLiteralContextAndStarQuotes(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"thread", "References: <\"bad> (quote \"@y > <fake@x> @[)] <real@x>\n\nx", `"root":"real@x"`, 0},
		{"thread", "References: <\"bad> (quote \"@y > <fake@x> @[)]> <real@x>\n\nx", `"root":"real@x"`, 0},
		{"parts", "Content-Disposition: attachment; filename*0*=\"utf-8''report\"; filename*1*=\".txt\"\n\nx", "validation_error", 2},
		{"parts", "Content-Disposition: attachment; filename*0=\"report\"; filename*1=\".txt\"\n\nx", "report.txt", 0},
	})
}
func TestEMLNotesInsideBadTargets(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <mailto:bad (see > <https://old.example>)>, <mailto:real@example.org>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
	})
}
func TestEMLDescriptionsInsideBadTargets(t *testing.T) {
	checkSavedMessages(t, []emlExample{
		{"lists", "List-Unsubscribe: <mailto:bad \"see > <https://old.example> text\">, <mailto:real@example.org>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n\nx", `"oneClick":false`, 0},
	})
}
