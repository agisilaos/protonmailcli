# Read mail with filters, views and reports

Use `search messages`, `search drafts` or `draft list` to narrow a result,
choose its order and decide which fields to print. Both `message get` and
`draft get` also accept `--view` or `--fields`. Run the command with `--help`
to see the options for the current backend.

From a checkout build configured for Bridge, set `BRIDGE_ACCOUNT` to the
exact selected username. These examples use your configured mail account.

```bash
./protonmailcli --json --expect-account "${BRIDGE_ACCOUNT:?}" search messages \
  --query invoice --match from-domain=example.invalid --sort=-date --view snippet
./protonmailcli --json --expect-account "${BRIDGE_ACCOUNT:?}" search drafts \
  --any no-subject --any no-body --fields id,subject
./protonmailcli --json --expect-account "${BRIDGE_ACCOUNT:?}" search messages \
  --unread --report from-domain --top 10
```

Bridge still fetches every server match with `BODY.PEEK[]`. Narrow the
server search first with `--query`, `--after` or other [Bridge flags](cli-spec.md#search-messagesdrafts).
A report or short page limits output only. A failed fetch fails the command.
The CLI applies the inclusive `--since-id` bound and decoded conditions
before counting, reporting or paging. Matching and reading never mark mail
as read. Local mode uses the selected state file and needs no Bridge.

## Combine conditions

Repeat `--match` for requirements that must all hold. Repeat `--any` to
require at least one alternative. Each `--exclude` removes matching rows.
All three sets apply together. For example, `--match tag=work --any no-body
--any no-subject --exclude to-domain=example.invalid` finds incomplete work
mail with no To addresses at that domain.

Use a bare switch or `name=value`. Quote the entire argument in your shell
if it contains spaces, angle brackets or regular expression syntax. The
first equals sign separates the key and its nonempty value. Unsupported
conditions, unavailable fields and incompatible options exit 2 before
configuration or mail access.

| Applies to | Conditions | Meaning |
| --- | --- | --- |
| All | `subject=`, `body=` | Case-insensitive substring in the decoded field. A body can contain fallback HTML. |
| All | `subject-regex=`, `body-regex=`, `to-regex=`, `tag-regex=` | Go regular expressions, case sensitive unless prefixed with `(?i)`. Match each recipient or tag separately. |
| All | `to-is=`, `to-domain=`, `tag=` | Exact address, domain or user tag, ignoring case. Domains exclude subdomains. |
| All | `no-body`, `no-subject`, `undated` | Blank after trimming whitespace, or no usable date. |
| All | `plus-to`, `duplicate-to`, `multi-domain` | A plus in a recipient's local part, a repeated address ignoring case, or multiple recipient domains. |
| All | `has-link`, `quoted` | Body contains HTTP(S) followed by `://`, ignoring case, or a line starts with `>`. These are text checks. No links are opened. |
| All | `min-to=`, `max-to=`, `min-tags=` | Inclusive bounds on To entries or distinct nonempty user tags ignoring case. |
| All | `min-bytes=`, `max-bytes=`, `min-lines=`, `max-line-over=` | Inclusive bounds on decoded body bytes or lines. The last condition selects a line strictly longer than the given number of Unicode code points. |
| All | `weekday=`, `date-since=`, `date-before=` | Full English weekday, inclusive start or exclusive end. |
| All except local drafts | `from-is=`, `from-domain=`, `participant=` | Exact parsed sender, sending domain or address in From or To, ignoring case. |
| All except local drafts | `from-name=`, `from-regex=` | Case-insensitive substring in the parsed display name, or regular expression over the sender address. |
| All except local drafts | `no-from`, `self-copy`, `external` | Blank From, sender also in To, or a To domain different from the sender domain. |
| Bridge | `flagged`, `answered`, `seen`, `deleted`, `draft` | Corresponding IMAP system flag. |
| Bridge | `uid-max=` | Inclusive upper bound on the numeric UID in this mailbox. |
| Bridge | `message-id=`, `in-reply-to=`, `references=` | Exact Message-ID header or whitespace-separated token in the other two headers. Include angle brackets when present. Case sensitive. |
| Bridge | `reply`, `missing-message-id` | Nonblank In-Reply-To or References header, or blank Message-ID. |
| Local messages | `draft-id=` | Exact source draft ID. |
| Local drafts | `edited`, `changed-after-send` | Updated after creation or after the recorded send time. |
| Local drafts | `updated-since=`, `updated-before=`, `sent-since=` | Inclusive start or exclusive end for the update or send timestamp. |

Recipient operations cover **To only**. Never use them to rule out copies
to Cc or Bcc. Sender operations parse one From address. Missing or
unparseable addresses contribute no domain. These checks do not establish
sender identity. Numeric bounds accept unsigned decimal values through
4294967295. UIDs start at 1. Lines use LF or CRLF and a final line break
does not add an extra line.

Dates use the sender-supplied Date header on Bridge, the send timestamp on
local messages and the creation timestamp on local drafts. This differs
from server date criteria. Use `YYYY-MM-DD` for midnight UTC or RFC3339
for an instant with up to nine fractional digits. Missing dates do not match time bounds.

## Order and page

Use `--sort date`, `subject`, `from`, `to` (first recipient), `recipients`
(To count), `bytes` or `tags` (distinct nonempty tags ignoring case). Local drafts also support
`updated` and have no `from`. Prefix with a minus for descending order,
as in `--sort=-bytes`. Text sorts ignore case. Missing dates sort last
in either direction. Default order and tie breaks use descending numeric
UID on Bridge and ascending ID locally. Equal UIDs retain input order.

Local results are unlimited unless you pass `--limit`. Bridge defaults to
50. With the new options an explicit limit must be 1–500. Pass the decimal
`nextCursor` offset back as `--cursor` with the same account, mailbox,
conditions and order. The cursor does not bind or freeze a result set.
Restart if records change between pages to avoid skips or repeats.

## Output

Without new options, existing commands keep their previous formats.
On search and draft listings, new conditions, sorting, views or fields
opt into the following format. Local paging and local `draft list --query`
also opt in. In JSON, `data` contains `source` (`imap` or `local`), Bridge
`mailbox`, `total` after filtering, page `count`, optional `nextCursor`,
`view` and `rows`. A successful get with a view returns one row.

| View | Contents |
| --- | --- |
| `envelope` (default) | ID, date, subject, To and From where available |
| `ids` | A string array at `data.ids` instead of rows |
| `full` | All fields available to `--fields`, including decoded body |
| `body`, `lines` | ID and decoded text or a line array |
| `snippet` | ID, subject and up to 120 Unicode code points with whitespace collapsed, followed by an ellipsis if truncated |
| `metrics` | ID, body bytes, Unicode code points, lines and To count |
| `addresses`, `domains` | ID and distinct recipient addresses or domains, plus sender address and name or sender domain where available |
| `flags` | ID, tags and Bridge flags where available |
| `thread` | ID and the three threading headers on Bridge |

Use `--fields id,subject` instead of `--view` for a custom projection.
Each row contains exactly the selected keys and `view` is `fields`.
All records support `id,date,to,subject,tags,body`. All except local drafts
support `from`. Bridge adds `uid,flags,message-id,in-reply-to,references`.
Local messages add `draft-id` and local drafts add `updated,sent`.
Missing timestamps are empty strings. An available field can be empty.
Body output can include private text, hidden HTML and quoted history.

## Reports

Use `--report` instead of sorting, paging, views or fields. JSON data
contains `source`, Bridge `mailbox`, `total` and `report`. The `count` report
stops there. The `summary` report adds `summary` with decoded `bytes`,
`recipients`, `missingSubject`, `undated`, `earliest` and `latest`.

Other reports add `groups`, an array of `{"key":"work","count":2}` records.
Each matching record counts once per distinct nonempty key. A record can
belong to several groups or none. Order is descending count then ascending
key. Use `--min-count 2` to remove singletons and `--top 10` to limit the
remaining groups. Both take positive integers.

- `to`, `to-domain`, `tag` and exact `subject` work everywhere. Subject groups
  preserve case and whitespace. Only the empty string is skipped.
- `from`, `from-domain`, `contacts` (From and To together) and `route`
  (sender domain → recipient domain) require sender support.
- `day`, `month`, `weekday` and `hour` group dated records in UTC.
- Bridge adds `flag` for system flags and `thread` for the first whitespace
  token of References, then In-Reply-To, then Message-ID. Thread grouping
  is a header-based approximation.

Address, domain, tag and system flag keys use Unicode simple case folding\nwith lowercase ASCII. For example, Greek final sigma and sigma group together.
