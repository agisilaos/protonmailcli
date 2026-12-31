# Inspect and rank mail

Use these options with [mail views](mail-views.md) on either backend.
The examples read an existing local simulation. For Bridge, omit the
environment override and select the intended account and mailbox first.

```bash
export PMAIL_USE_LOCAL_STATE=1
./protonmailcli --json draft list --any placeholder --any todo-line --fields id,subject
./protonmailcli --json search messages --report from --group-fields words,active-days --group-order words --top 10
./protonmailcli --json search messages --report topic-rest --group-fields active-days,with-questions --group-order active-days
```

These checks use decoded text. They do not reconstruct original wire bytes,
render HTML or determine who wrote a line. Tokens, labels, tags, addresses
and excerpts can expose private content. A signature, URL or quoted text
may appear in an excerpt or a count.

## Conditions

Use these bare names with `--match`, `--any` or `--exclude`. Topic rules
use the existing trimmed topic after repeated Re, Fw or Fwd prefixes.
A label starts with `[` and ends at the first `]` with nonblank text inside.
Punctuation and list markers are literal ASCII. A quoted line starts with
`>` at column one. Bullet, numbered and TODO tests skip these lines and
trim whitespace. TODO matching ignores case and accepts a leading bullet.
A list marker needs a space followed by content. Newlines are LF or CRLF,
including a terminal newline. A lone carriage return counts as whitespace, without starting a new line.

| Name | Meaning |
| --- | --- |
| `no-topic` | Find subjects empty after stripping reply and forward prefixes |
| `stacked-subject` | Find subjects with at least two reply or forward prefixes |
| `topic-question` | Find topics ending in a question mark |
| `topic-exclamation` | Find topics ending in an exclamation mark |
| `topic-caps` | Find topics with uppercase letters and no lowercase letters |
| `topic-label` | Find topics starting with a nonblank square bracket label |
| `subject-padding` | Detect outer whitespace on subjects |
| `placeholder` | Find double opening braces that may mark template placeholders |
| `todo-line` | Locate a TODO: marker at the start of a line or bullet |
| `numbered-list` | Detect lines starting with decimal digits followed by a period and space |
| `nested-quote` | Find lines beginning with at least two adjacent quote markers |
| `quote-only` | Find bodies made entirely of quoted lines and whitespace |
| `tab-indent` | Find body lines starting with a tab |
| `trailing-space` | Spot trailing spaces or tabs outside signature separator lines |
| `mixed-endings` | Locate messages mixing LF and CRLF line breaks |
| `no-to` | Find records with no To entries |
| `same-domain-list` | Find several distinct recipients all at one domain |
| `repeated-tag` | Find repeated nonempty tags ignoring case |
| `hierarchical-tag` | Find tags with at least two nonempty slash-separated segments |
| `month-end` | Find messages dated on the final UTC day of a month |

## Columns

Select a comma-separated list with `--fields`. These columns also work
on individual gets. Words and tokens use Unicode whitespace. Line excerpts
are trimmed. Missing strings and lists give empty strings and arrays.
Missing signature separators give zero, otherwise line numbers start at one.
Times use UTC and an absent minute of day gives null. Recipient local parts
come from parsed To addresses. Lists of tags, local parts and plus suffixes
deduplicate ignoring case and preserve the first spelling.

| Name | Meaning |
| --- | --- |
| `subject-words` | Count whitespace-separated subject words |
| `topic-length` | Measure the stripped topic in Unicode code points |
| `prefix-chain` | Read reply and forward prefixes from outermost to innermost |
| `topic-label` | Extract the first square bracket label from a topic |
| `topic-rest` | Read the topic without its leading label |
| `first-token` | Extract the first body token |
| `last-token` | Extract the final body token |
| `first-unquoted` | Preview the first nonblank line outside column-one quotes |
| `last-unquoted` | Preview the last nonblank line outside column-one quotes |
| `quote-depth` | Measure the longest run of leading quote markers |
| `paragraphs` | Count runs of nonblank body lines |
| `question-lines` | Count body lines containing a question mark |
| `bullet-lines` | Count lines beginning with a dash, star or plus bullet after indentation |
| `signature-line` | Locate the first exact signature separator by line number |
| `longest-word` | Measure the largest whitespace-separated body token in code points |
| `to-locals` | List distinct recipient local parts in first-seen order |
| `plus-labels` | Extract distinct nonempty recipient suffixes after the first plus |
| `unique-tags` | Return nonempty tags once using their first spelling |
| `week-start` | Return the UTC Monday date for the message week |
| `minute-of-day` | Return elapsed whole minutes since UTC midnight |

## Reports

Use one key with `--report`. Groups exclude empty keys and count each
message at most once per key. Labels, remaining topics, tag segments
and plus suffixes ignore case. Single-segment tags supply both root and
leaf. Ignore empty slash segments. The remaining topic is the whole
stripped topic when no label exists. A prefix path uses slash-separated
`reply` and `forward` or `none`. Use the first To entry for
`first-to-domain`, skipping the record if that address has no parsed domain.

On Bridge the decoder uses the first To header. A nonempty header that
fails address-list parsing gives `unparsed` and is excluded from `no-to`
and `missing-to`. Its decoded To array stays empty. An absent header or
a valid empty group has no recipients.

Audience is `none` for no recipients, `unparsed` if any lacks a domain,
then `one-domain` or `multiple-domains`. Duplicate status is `repeated`
or `unique` even for an empty list. Signature status is `separator` or
`none`. Question source uses the literal question mark anywhere in the
subject or body. Body character categories describe decoded text, including
an empty body in `ascii`. All calendar keys skip undated mail and use UTC.

| Name | Meaning |
| --- | --- |
| `topic-label` | Group mail by folded leading topic label |
| `topic-rest` | Group related topics across different bracket labels |
| `prefix-path` | Compare reply and forward chains in order |
| `topic-words` | Group by word count after subject prefix removal |
| `tag-root` | Roll up slash-separated tags by first segment |
| `tag-leaf` | Compare tag names across different parent paths |
| `plus-label` | Compare mail delivered through recipient plus aliases |
| `first-to-domain` | Group mail by the domain of the first To entry |
| `audience` | Compare absent, unparsed, single and multi-domain audiences |
| `duplicate-status` | Compare repeated and unique recipient lists |
| `line-endings` | Group by LF, CRLF, mixed or no line breaks |
| `quote-layout` | Separate empty, quote-only, mixed and unquoted bodies |
| `signature-status` | Compare presence of an exact signature separator |
| `question-source` | Separate questions in the subject, body, both or neither |
| `body-charset` | Compare ASCII-only and non-ASCII bodies |
| `week-start` | Bucket messages under the Monday starting each UTC week |
| `half-year` | Compare calendar half years |
| `month-of-year` | Compare seasonal volume across years by UTC month |
| `month-week` | Group by seven-day blocks within a UTC month |
| `hour-block` | Compare four six-hour UTC delivery windows |

## Group metrics

Select additional comma-separated `--group-fields` with any grouped
report. Set `--group-order` to any selected numeric field to rank the
largest values first with ascending lexical key ties. The existing
`count` and `key` orders still work. Selected `first` and `last` dates require
an explicit `asc:` or `desc:` prefix, such as `--group-order desc:last`.
Missing dates sort last. See [group filters and ordering](mail-rollups.md)
for additional metrics and comparisons. Count limits and group filters
apply before ordering and `--top` applies last.
Each group uses the whole message for its metrics, even when only one
recipient or tag placed it there. Distinct dates skip undated records.
Distinct topics and recipient comparisons ignore case. The unquoted line
count includes signatures and any indented quotations.

For consistency with `plus-labels`, `plus-addressed` requires a parsed
address and a nonempty suffix. The existing `plus-to` filter also accepts
an empty suffix and can match raw text before the last @ when a local
address fails to parse. This can yield more hits than the metric counts.

| Name | Meaning |
| --- | --- |
| `lines` | Sum body lines across each group |
| `characters` | Sum decoded body code points including line endings |
| `blank-lines` | Sum blank body lines |
| `subject-words` | Total subject words across messages |
| `subject-characters` | Total subject length in code points |
| `tag-uses` | Sum distinct nonempty tag counts per message |
| `recipient-domains` | Sum distinct recipient domain counts per message |
| `recipient-repeats` | Count extra copies of repeated To addresses |
| `max-words` | Find the largest body word count |
| `max-lines` | Find the largest body line count |
| `max-line-length` | Find the longest individual line across messages |
| `max-subject-length` | Find the longest subject in code points |
| `max-recipients` | Find peak To list size |
| `max-tags` | Find the largest distinct tag count |
| `max-quote-depth` | Measure deepest nested quoting across a group |
| `min-bytes` | Find the smallest decoded body size including empty mail |
| `active-days` | Count distinct UTC dates with activity |
| `active-months` | Count distinct UTC calendar months with activity |
| `topics` | Count distinct nonempty folded topics |
| `undated` | Count records without a usable date |
| `weekend` | Count mail dated Saturday or Sunday in UTC |
| `missing-body` | Count messages with blank bodies |
| `missing-to` | Count messages without To entries |
| `untagged` | Count messages without nonempty user tags |
| `replies` | Count subjects starting with a reply prefix |
| `forwards` | Count subjects starting with a forward prefix |
| `multi-domain` | Count messages spanning multiple recipient domains |
| `plus-addressed` | Count messages with a nonempty plus suffix in a parsed To local part |
| `with-links` | Count messages containing HTTP or HTTPS markers |
| `with-questions` | Count messages containing body question marks |
| `with-lists` | Count messages containing bullet markers including quoted lists |
| `with-code` | Count messages containing code fence markers |
| `with-signatures` | Count messages containing signature separators |
| `with-quotes` | Count messages containing quoted body lines |
| `new-text-lines` | Sum nonblank body lines outside column-one quotes |
| `max-domains` | Measure the widest recipient domain spread |
| `question-lines` | Total body lines containing questions |
| `bullet-lines` | Total indented or plain bullet lines outside column-one quotes |
| `paragraphs` | Sum nonblank paragraph runs across a group |
| `non-ascii-subjects` | Count subjects containing non-ASCII text |
