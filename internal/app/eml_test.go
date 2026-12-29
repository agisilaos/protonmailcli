package app

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const sampleEML = `Received: from second
Received: from first
Subject: Re: =?utf-8?Q?Caf=C3=A9?=
X-Note: one
 two
From: =?utf-8?Q?Ren=C3=A9?= <author@news.invalid>
Reply-To: desk@news.invalid
To: me@work.invalid, alex@home.invalid
Cc: me@work.invalid
Bcc: private@home.invalid
Date: Thu, 2 Jan 2025 10:30:00 +0200
Message-ID: <current@news.invalid>
In-Reply-To: <parent@news.invalid>
References: <root@news.invalid> <parent@news.invalid> <root@news.invalid>
List-Id: Team <team.news.invalid>
List-Post: NO
List-Unsubscribe: <mailto:leave@news.invalid?subject=leave%20now>, <https://news.invalid/leave>
List-Unsubscribe-Post: List-Unsubscribe=One-Click
List-Subscribe: <mailto:join@news.invalid>
List-Archive: <https://news.invalid/archive>
List-Help: <mailto:help@news.invalid>
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary=a

--a
Content-Type: multipart/alternative; boundary=b

--b
Content-Type: text/plain; charset=iso-8859-1
Content-Transfer-Encoding: quoted-printable

Caf=E9
> old
--=20
Sig
--b
Content-Type: text/html

<p>Longer HTML message</p>
--b--
--a
Content-Type: image/png
Content-ID: <logo>
Content-Disposition: inline
Content-Transfer-Encoding: base64

UE5H
--a
Content-Type: application/pdf
Content-Disposition: attachment; filename*=utf-8''caf%C3%A9.pdf
Content-Transfer-Encoding: base64

AAECAw==
--a
Content-Type: text/plain
Content-Disposition: attachment; filename=a.txt

Note
--a--`

const normalFields = "Date: Thu, 2 Jan 2025 10:30:00 +0200\nMessage-ID: <a@b>\nSubject: Notice\n"
const fileEML = normalFields + `From: a@b
Content-Type: multipart/mixed; boundary=z

--z
Content-Disposition: attachment; filename=x
Content-ID: <a>

one
--z
Content-Disposition: attachment; filename=x

two
--z
Content-Disposition: attachment; filename="../x"
Content-ID: <a>


--z--`

func TestEML(t *testing.T) {
	fixtures := map[string]string{
		"sample":  sampleEML,
		"missing": "To: me@work.invalid\n\nHi",
		"bad":     "Date: bad\nMessage-Id: bad\nSubject: one\nSubject: two\nFrom: broken\n\nHi",
		"multi":   normalFields + "From: a@b, c@d\n\nHi",
		"files":   fileEML,
	}
	cases := []struct{ fixture, command, path, want string }{
		{"sample", "eml headers --stdin --name subject", "headers.0.value", `"Re: Café"`},
		{"sample", "eml headers --stdin --name subject --raw", "headers.0.value", `"Re: =?utf-8?Q?Caf=C3=A9?="`},
		{"sample", "eml headers --stdin --prefix x-", "headers.0.name", `"X-Note"`},
		{"sample", "eml headers --stdin --contains café", "headers.0.name", `"Subject"`},
		{"sample", "eml headers --stdin --repeated", "headers.0.name", `"Received"`},
		{"sample", "eml headers --stdin --counts", "counts.Received", `2`},
		{"sample", "eml headers --stdin --name received --last", "headers.0.value", `"from first"`},
		{"sample", "eml headers --stdin --name received --first", "headers.0.value", `"from second"`},
		{"sample", "eml headers --stdin --name x-note", "headers.0.value", `"one two"`},
		{"sample", "eml headers --stdin --omit bcc", "total", `21`},
		{"sample", "eml contacts --stdin --role from", "contacts.0.name", `"René"`},
		{"sample", "eml contacts --stdin --role reply", "contacts.0.address", `"desk@news.invalid"`},
		{"sample", "eml contacts --stdin --role visible", "total", `3`},
		{"sample", "eml contacts --stdin --role recipients", "total", `4`},
		{"sample", "eml contacts --stdin --role recipients --unique", "total", `3`},
		{"sample", "eml contacts --stdin --role visible --exclude me@work.invalid", "total", `1`},
		{"sample", "eml contacts --stdin --domain work.invalid", "total", `2`},
		{"sample", "eml contacts --stdin --domains", "domains.2.count", `2`},
		{"sample", "eml contacts --stdin --contains ren", "contacts.0.address", `"author@news.invalid"`},
		{"sample", "eml contacts --stdin --role bcc --addresses", "addresses", `["private@home.invalid"]`},
		{"sample", "eml contacts --stdin --role visible --sort address", "contacts.0.address", `"alex@home.invalid"`},
		{"sample", "eml contacts --stdin --duplicates", "total", `2`},
		{"sample", "eml contacts --stdin --role reply-all --exclude me@work.invalid --unique", "total", `2`},
		{"sample", "eml thread --stdin", "topic", `"Café"`},
		{"sample", "eml thread --stdin", "root", `"root@news.invalid"`},
		{"sample", "eml thread --stdin", "parent", `"parent@news.invalid"`},
		{"sample", "eml thread --stdin", "replyReferences", `["root@news.invalid","parent@news.invalid","current@news.invalid"]`},
		{"sample", "eml thread --stdin", "replySubject", `"Re: Café"`},
		{"sample", "eml thread --stdin", "sentUTC", `"2025-01-02T08:30:00Z"`},
		{"sample", "eml thread --stdin", "unix", `1735806600`},
		{"sample", "eml thread --stdin --id root@news.invalid", "matches", `true`},
		{"sample", "eml thread --stdin", "selfReference", `false`},
		{"sample", "eml thread --stdin", "ancestors", `2`},
		{"sample", "eml lists --stdin", "id", `"team.news.invalid"`},
		{"sample", "eml lists --stdin", "name", `"Team"`},
		{"sample", "eml lists --stdin", "postingDisabled", `true`},
		{"sample", "eml lists --stdin", "oneClick", `true`},
		{"sample", "eml lists --stdin --scheme https --action unsubscribe", "links.0.target", `"https://news.invalid/leave"`},
		{"sample", "eml lists --stdin --action subscribe", "links.0.mailbox", `"join@news.invalid"`},
		{"sample", "eml lists --stdin --action archive", "links.0.target", `"https://news.invalid/archive"`},
		{"sample", "eml lists --stdin --action help", "links.0.mailbox", `"help@news.invalid"`},
		{"sample", "eml lists --stdin --scheme mailto", "total", `3`},
		{"sample", "eml lists --stdin --action unsubscribe", "links.0.subject", `"leave now"`},
		{"sample", "eml parts --stdin", "parts.0.id", `"1.1"`},
		{"sample", "eml parts --stdin --kind attachment", "total", `2`},
		{"sample", "eml parts --stdin --kind inline", "parts.0.cid", `"logo"`},
		{"sample", "eml parts --stdin --kind body", "total", `2`},
		{"sample", "eml parts --stdin --type text/html", "total", `1`},
		{"sample", "eml parts --stdin --type text/*", "total", `3`},
		{"sample", "eml parts --stdin --name café", "parts.0.id", `"3"`},
		{"sample", "eml parts --stdin --kind attachment", "parts.0.name", `"café.pdf"`},
		{"sample", "eml parts --stdin --ext PDF", "total", `1`},
		{"sample", "eml parts --stdin --cid logo", "parts.0.id", `"2"`},
		{"sample", "eml parts --stdin --min-bytes 5", "total", `2`},
		{"sample", "eml parts --stdin --max-bytes 3", "total", `1`},
		{"sample", "eml parts --stdin --sort size", "parts.0.id", `"1.2"`},
		{"sample", "eml parts --stdin --kind attachment --sort name", "parts.0.id", `"4"`},
		{"sample", "eml parts --stdin --encoding base64", "total", `2`},
		{"sample", "eml parts --stdin --charset iso-8859-1", "total", `1`},
		{"sample", "eml parts --stdin --group type", "counts.text/plain", `2`},
		{"sample", "eml parts --stdin --group kind", "counts.body", `2`},
		{"sample", "eml parts --stdin --kind attachment", "bytes", `8`},
		{"sample", "eml parts --stdin --kind attachment --sort size --limit 1", "parts.0.id", `"3"`},
		{"sample", "eml body --stdin", "text", `"Café\n> old\n-- \nSig"`},
		{"sample", "eml body --stdin --format html", "text", `"<p>Longer HTML message</p>"`},
		{"sample", "eml body --stdin --format plain", "charset", `"iso-8859-1"`},
		{"sample", "eml body --stdin --chars 4", "text", `"Café"`},
		{"sample", "eml body --stdin --head 2", "text", `"Café\n> old"`},
		{"sample", "eml body --stdin --tail 1", "text", `"Sig"`},
		{"sample", "eml body --stdin --no-quotes", "text", `"Café\n-- \nSig"`},
		{"sample", "eml body --stdin --no-signature", "text", `"Café\n> old"`},
		{"sample", "eml body --stdin --contains OLD", "text", `"> old"`},
		{"sample", "eml body --stdin --quote --head 1", "text", `"> Café"`},
		{"sample", "eml body --stdin --stats", "words", `5`},
		{"sample", "eml body --stdin --stats", "lines", `4`},
		{"sample", "eml body --stdin --stats", "characters", `18`},
		{"sample", "eml extract --stdin --part 3", "base64", `"AAECAw=="`},
		{"sample", "eml extract --stdin --name a.txt", "base64", `"Tm90ZQ=="`},
		{"sample", "eml extract --stdin --cid logo", "base64", `"UE5H"`},
		{"sample", "eml extract --stdin --part 4 --text", "text", `"Note"`},
		{"sample", "eml extract --stdin --part 3 --encoded", "base64", `"QUFFQ0F3PT0="`},
		{"sample", "eml extract --stdin --part 3 --offset 1 --length 2", "base64", `"AQI="`},
		{"sample", "eml extract --stdin --part 4 --digest", "sha256", `"d8da2c49df39d91df7ecd199b92da7bf264f026242ccc69b08daeadfe587c45b"`},
		{"missing", "eml check --stdin", "issues.0.code", `"missing_from"`},
		{"missing", "eml check --stdin", "issues.1.code", `"missing_date"`},
		{"missing", "eml check --stdin", "issues.2.code", `"missing_id"`},
		{"missing", "eml check --stdin", "issues.3.code", `"empty_subject"`},
		{"bad", "eml check --stdin", "issues.0.code", `"invalid_date"`},
		{"bad", "eml check --stdin", "issues.1.code", `"invalid_id"`},
		{"bad", "eml check --stdin", "issues.2.code", `"duplicate_header"`},
		{"bad", "eml check --stdin", "issues.3.code", `"invalid_address"`},
		{"multi", "eml check --stdin", "issues.0.code", `"missing_sender"`},
		{"sample", "eml check --stdin", "issues.0.code", `"bcc_present"`},
		{"sample", "eml check --stdin", "issues.1.code", `"repeated_recipient"`},
		{"files", "eml check --stdin", "issues.0.code", `"duplicate_name"`},
		{"files", "eml check --stdin", "issues.1.code", `"unsafe_name"`},
		{"files", "eml check --stdin", "issues.2.code", `"empty_attachment"`},
		{"files", "eml check --stdin", "issues.3.code", `"duplicate_cid"`},
		{"files", "eml check --stdin", "issues.4.code", `"no_plain"`},
		{"sample", "eml check --stdin --max-attachment 3", "issues.2.code", `"large_attachment"`},
	}
	for _, tc := range cases {
		t.Run(tc.command+"/"+tc.path, func(t *testing.T) {
			var out, stderr bytes.Buffer
			args := append([]string{"--json"}, strings.Fields(tc.command)...)
			exit := Run(args, strings.NewReader(strings.ReplaceAll(fixtures[tc.fixture], "\n", "\r\n")), &out, &stderr)
			var result struct {
				OK   bool
				Data map[string]any
			}
			if exit != 0 || stderr.Len() != 0 || json.Unmarshal(out.Bytes(), &result) != nil || !result.OK {
				t.Fatalf("exit %d %s %s", exit, &out, &stderr)
			}
			checkJSONPath(t, result.Data, tc.path, tc.want)
		})
	}
}
