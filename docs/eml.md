# Inspect saved email offline

Use the checkout build with one RFC 5322 message. These commands never
connect to Bridge, load preferences, open state, send mail, follow links,
render HTML or save attachments. Treat every value as untrusted and private.
A mail file can include blind recipients, tracking URLs and private content.

```sh
./protonmailcli eml headers --file message.eml --name Subject
./protonmailcli eml contacts --file message.eml --role reply-all --unique --exclude me@example.invalid
./protonmailcli eml thread --file message.eml
./protonmailcli eml lists --file message.eml --action unsubscribe --scheme https
./protonmailcli eml parts --file message.eml --kind attachment --sort size
./protonmailcli --json eml body --stdin --no-quotes --no-signature --head 5 < message.eml
./protonmailcli --json eml extract --file message.eml --part 2 --digest
./protonmailcli eml check --file message.eml --max-attachment 1048576
```

Global flags retain the usual CLI behavior. After the action, specify
each option at most once. Repeating an action option exits 2 with
`usage_error`. Empty string values for action options are invalid. Choose
exactly one regular file with `--file` or pipe a message using
`--stdin`. Use `eml <action> --help` for all options. The normal JSON and
plain formats apply. Human output is indented JSON with terminal controls
escaped. The limit is 16 MiB including headers. Include the blank line
before the body. The first empty line ends the headers with LF or CRLF line
endings. Field names must have no whitespace before the colon. Top-level headers
are limited to 1 MiB before the final field terminator and 4096 fields.
Invalid input, unreadable files, conflicting options and missing or ambiguous
extraction targets exit 2 with `validation_error`. Unknown options and
actions exit 2 with `usage_error`.

## Headers and people

These actions can inspect headers even if the body cannot be decoded.

- `headers` preserves field order and repeats. Field names capitalize the first
  letter of each hyphen-separated token when it starts with a letter. `--raw`
  keeps encoded words after unfolding. Raw values preserve continuation
  whitespace. Combine case-insensitive name, prefix, omit and substring filters.
  Repeated means repeated in the input. Select the first or last match or return
  just counts.
- `contacts` parses From, Sender, Reply-To, To, Cc and Bcc in that order.
  Visible means To and Cc. Recipients also includes Bcc. Reply uses Reply-To
  when present and From only if absent. A blank Reply-To fails. Reply-all adds
  To and Cc to reply. Review the results before use. Matching and deduplication
  are case-insensitive across the whole mailbox. Exclude yourself explicitly.
  Duplicates are counted after filtering. Unique keeps the first before sorting.
  Domain counts sort by folded domain and show the first spelling in each group.
  Bad selected address lists fail the action. Only Bcc can be blank or contain
  just comments. Sender takes one mailbox and cannot be a group. Export
  preserves required mailbox quotes. Supply a complete mailbox with any required
  quotes to `--exclude`.
- `thread` reads bracketed IDs outside comments. IDs in comments are ignored even inside malformed references. It accepts dot-atom local parts
  and dot-atom or bracketed domains. It reads all References before In-Reply-To
  values in field order. The last In-Reply-To ID or last reference is the
  parent. The first distinct ancestor or current ID is the root. Reply
  references put the current ID last. Invalid `--id` selectors fail before reading input. Topic drops initial Re, Fw and Fwd
  prefixes. Timestamps require a parseable date with one numeric zone, UT, UTC,
  GMT or a standard US mail abbreviation such as EST or PDT. Two-digit years use
  the 1950–2049 range.
- `lists` reads bracketed HTTP, HTTPS and mailto targets. Folded URLs ignore
  spaces and tabs. Each comma-separated target is checked separately, including after comments. Commas and parentheses inside complete URLs are literal. The parser ignores comments and quoted descriptions. Recovery from malformed
  entries is best effort. If unmatched delimiters make boundaries ambiguous,
  inspect the original field with `eml headers --raw` before using any link. Mailto accepts bare mailboxes in canonical form. Malformed
  query fields, NUL bytes and invalid recipient lists are skipped. Web targets
  require a hostname and any explicit port must be in the range 1–65535. Mailto
  combines path recipients and all to query fields with commas. Recipients and
  subjects preserve literal plus signs. One-click indicates a matching
  declaration with an HTTPS unsubscribe target. It does not verify sender
  identity or link safety.

## Content

Content actions reject duplicate MIME classification fields and malformed child
field names. Valid mail extension fields are accepted inside parts.
Malformed quoted-printable escapes fail validation. Multipart messages require a closing boundary. MIME traversal accepts up to 256
leaves and 12 nested multipart levels.
A standalone part is 1. Mixed children are 1, 2 and so on. Nested IDs
use dots. Named multipart containers, containers with non-inline dispositions
and forwarded messages
stay opaque. In multipart/related the start parameter selects the root,
defaulting to the first child only when omitted. Other children are inline
resources. Content actions decode the entire tree, so an unsupported
transfer encoding or malformed multipart can fail even a filtered request.

- `parts` filters before stable sorting and limiting. Ties keep message order.
  Counts and byte totals describe returned leaves after the limit. Use `--type
  'text/*'` to select a family. Names are decoded metadata. Extended filenames
  can use legacy charsets. Continuations are assembled before charset
  conversion. Repeated parameters, empty names including fallbacks, empty
  continuation segments and malformed segments fail the command.
- `body` selects the first plain body or falls back to HTML source. Explicit
  format disables fallback. Text rejects lossy legacy decoding, uses UTF-8 by
  default and normalizes CRLF. Quote and signature removal are line heuristics.
  Quoting an empty body leaves it empty. Line filters discard a final newline.
  The character limit applies after line selection and quoting. Stats count the
  resulting text.
- `extract` takes one exact part ID, filename or Content-ID without brackets.
  Content-ID comments are ignored, including comments inside the brackets. IDs
  in mail may be bare or wrapped once in angle brackets. IDs shared with
  containers are ambiguous. Binary output is base64 in the data object. Use
  `--encoded` to select original transfer bytes including base64 whitespace
  before slicing or hashing. Offset is zero-based. Digest returns SHA-256 for
  the selected bytes. Text mode preserves line endings and converts a whole text part to UTF-8. Never use a
  supplied filename as a destination path.
- `check` reports common missing, duplicate and malformed fields, recipient
  overlap, Bcc, unsafe names including fallbacks and direction controls,
  duplicate names, empty or oversized attachments, duplicate content IDs across
  leaves and containers and absent plain bodies. Each issue includes a code and
  a field or part ID. Valid fields still count toward recipient overlap when another field fails. Findings exit 0. Check the total in scripts. This is a
  heuristic report and cannot certify a message as safe.

## Inspect a saved message in detail

These examples work without setup. Use synthetic input for shared logs.
A list of names, a digest or a count can still reveal private information.

```sh
./protonmailcli --json eml headers --file message.eml --select folded --number
./protonmailcli --json eml contacts --file message.eml --role recipients --select cross-role --unique
./protonmailcli --json eml parts --file message.eml --kind attachment --digests --wire-sizes
./protonmailcli --json eml body --file message.eml --regex '(?i)invoice' --number --head 10
./protonmailcli --json eml check --file message.eml --require-attachment --max-attachment-count 3 --counts
```

All filters on an action must match. Specify at most one `--select` value
per action. Regular expressions use Go syntax and match substrings by
default. Quote patterns in the shell. Use `(?i)` for case-insensitive
matching and anchors for whole values. Each expression allows up to 4096
bytes. Invalid patterns fail before input is read. Character counts use
Unicode code points. Sorting is stable. Examples use unpadded decimal
arguments for integer flags.

### Header selection

Use `--name-regex` on canonical names or `--suffix` for an ending such as
`-Id`. Apply `--value-regex`, `--equals`, `--starts-with`, `--ends-with`
or `--without` to the displayed value. Literal filters ignore case.
`--without` excludes a substring.

| Selection | Fields retained |
| --- | --- |
| `blank`, `non-ascii` | Whitespace-only or empty values, or values with non-ASCII characters, respectively. |
| `folded`, `decoded` | Original fields with continuation lines, or fields changed by MIME word decoding. These tests are independent of `--raw`. |
| `trace`, `addressing` | Received and Return-Path, or the six address fields supported by contacts. |
| `mime`, `list` | MIME-Version and Content-* fields, or List-* fields. |

After filtering, `--unique` keeps the first exact canonical name and value
pair. Use `--sort length` for longest values first or `--sort name` for
ascending canonical names. Then apply `--first` or `--last`. Use `--number`
to add the original one-based field number. Alternatively `--names` or
`--values` returns the corresponding string array. Choose only one of
these three options or `--counts`. Counts cannot be sorted.

### Contact selection

Use `--role originators` for From, Sender and Reply-To, or `--role copies`
for Cc and Bcc. `--name-contains` searches display names. `--name-regex`
and `--address-regex` match parsed names and exported mailboxes, respectively.
`--address-is` takes a complete mailbox like `--exclude`. `--local` matches
the unquoted local part including any plus suffix. `--domain-tree` matches
a domain and its subdomains at a dot boundary. `--exclude-domain` excludes
one exact domain. These comparisons ignore case except regular expressions.

- `--select named` and `unnamed` distinguish nonblank and blank display
  names. `plus` finds a plus sign in the local part.
- `cross-role` keeps occurrences of mailboxes represented in two or more
  selected roles. `repeated-role` keeps only occurrences in a role where
  that mailbox occurs at least twice. `singletons` keeps mailboxes occurring
  exactly once and conflicts with `--duplicates`. Counts use all occurrences
  after text and role filters, before `--unique`.
- `--sort domain` orders by folded domain. `--sort frequency` orders by
  descending mailbox count. Both preserve input order on ties.
- Choose one output shortcut. `--names` returns display names, including
  empty strings. `--roles` counts rows by role, omitting zero counts.
  `--total-only` returns just the total. The latter two reject sorting.
  Existing `--addresses` and `--domains` are also mutually exclusive with
  these shortcuts. Domain counts always use folded domain order and ignore
  the row sort option.

### Part inventories

`--under 1.2` matches that path and descendants like 1.2.1, never 1.20.
Paths use positive decimal components without leading zeros. Use inclusive
`--min-depth` and `--max-depth` bounds, counting components from one.
`--disposition` matches an explicitly declared disposition ignoring case.
`--name-is` matches the exact decoded filename, `--name-prefix` ignores
case and `--name-regex` searches the decoded name.

Choose `--select named`, `unnamed`, `has-cid` or `no-cid` to check metadata.
`duplicate-name` and `duplicate-digest` identify every member of a repeated
set across **all** leaves before filtering. The first uses nonempty displayed
names ignoring case. The second uses SHA-256 of transfer-decoded payloads
including empty ones. `--sha256` takes exactly 64 hexadecimal digits.

Add `--digests` for `sha256` and `--wire-sizes` for `wireBytes` on each
returned part. Wire sizes count transfer payload bytes excluding headers
and multipart framing. Alternatively use `--ids` for an array of part paths
or `--group extension`, `encoding` or `charset` for counts. Extension is
the lowercased suffix after the last noninitial dot in the displayed name.
Missing extensions or charsets use the empty key. Absent transfer encoding
defaults to 7bit. All modes include the returned count and decoded bytes.

### Body line selection

Use `--part` to select an exact body leaf compatible with `--format`.
Attachments and inline resources are ineligible. HTML stays source text.
The following steps run in order.

1. `--from-line` and `--to-line` use one-based inclusive source positions.
   `--after-signature` keeps only text after the first exact two-hyphen,
   one-space delimiter in the original body. Without a delimiter it returns
   empty text. It conflicts with `--no-signature`.
2. Apply `--only-quotes` or `--no-quotes` using the first non-whitespace
   character. `--no-blank` removes whitespace-only and empty source lines.
   Match the original line with `--regex`, `--starts-with`, `--ends-with`,
   `--contains` or `--without`. Literal matches ignore case. `--min-length`
   and `--max-length` include their bounds and exclude line endings.
3. `--unquote` strips indentation before one leading quote marker, that
   marker and one optional following space. `--trim-lines` trims both
   edges. `--collapse-space` joins whitespace-separated words with single
   spaces. `--unique` keeps the first exact transformed line. `--longest`
   keeps just the first longest transformed line.
4. Apply `--reverse`, then `--skip`, then `--head` or `--tail`.
   `--number` adds the original line number and a colon before each line.
   Quoting, character limits and stats apply to the resulting text.

Extended line operations retain at most 100,000 selected lines after
transformation and deduplication, before paging. Exceeding that limit
fails with exit 2. Narrow the source range first. The original options
alone and body selection by part alone do not add this limit.

### Custom checks

`--counts` replaces the issue list with a map of code to count, omitting
zeros. `--only CODE` filters findings and the total to a known issue code.
It does not enable that check. Findings still exit 0. Custom maxima below
take decimal integers from 0 to 2147483647 and flag values strictly above
the limit. Omitting a limit disables it. The original `--max-attachment`
is a per-attachment byte limit and still treats zero as disabled.

| Options | Issue codes and scope |
| --- | --- |
| `--require-header`, `--forbid-header` | `required_header`, `forbidden_header` check presence by case-insensitive name, even for an empty value. |
| `--max-headers`, `--max-header-chars`, `--max-subject` | `too_many_headers` counts all top-level occurrences. `long_header` and `long_subject` check each decoded value. |
| `--require-to`, `--max-recipients`, `--max-domains` | `missing_to` needs a parsed To recipient. `too_many_recipients` and `too_many_domains` count distinct parsed mailboxes and domains across To, Cc and Bcc ignoring case. |
| `--max-parts`, `--max-attachment-count` | `too_many_parts` counts leaves. `too_many_attachments` counts attachment leaves only. |
| `--max-total-bytes`, `--max-body-bytes`, `--max-inline-bytes` | `large_message`, `large_body`, `large_inline` sum all leaves, body alternatives or inline resources after transfer decoding, before charset conversion. |
| `--require-type`, `--forbid-type` | `missing_type` for an absent leaf media type or `forbidden_type` per matching leaf. Use exact types without parameters or wildcards. |
| `--require-attachment`, `--require-names`, `--duplicate-digest` | `missing_attachment` for none, `unnamed_attachment` for each unnamed attachment or `duplicate_digest` for each subsequent attachment with the same decoded digest. |
