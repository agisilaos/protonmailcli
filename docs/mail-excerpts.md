# Read body excerpts

Use `--view excerpts` on `message get`, `draft get`, `draft list`,
`search messages` and `search drafts`. It returns selected lines of
decoded text, which may include fallback HTML and private quoted history.
Line numbers and byte offsets refer to the decoded body. Bridge still
fetches the usual data. No links are opened.

For example, try these commands with an existing local simulation.

```bash
PMAIL_USE_LOCAL_STATE=1 ./protonmailcli --json --no-input --config ./simulation.toml --state ./simulation.json draft list --view excerpts --line-any placeholder --line-any unchecked
PMAIL_USE_LOCAL_STATE=1 ./protonmailcli --json --no-input --config ./simulation.toml --state ./simulation.json search messages --match has-line=question --view excerpts --line-match question --line-exclude quoted --line-before 1
PMAIL_USE_LOCAL_STATE=1 ./protonmailcli --json --no-input --config ./simulation.toml --state ./simulation.json search messages --view excerpts --line-match link --line-count
```

## Selecting records and lines

On searches and draft lists, `--match has-line=TEST` tests whether any
line in a record passes TEST. The same condition works with `--any` and
`--exclude`, including for other views and reports. Each condition can
match a different line. It runs before clustering, sorting and paging.
For example, `--match 'has-line=contains=release notes'` filters messages
without choosing which lines to display.

The `--line-*` options require `--view excerpts`. They affect the lines
within each returned record. A message with no hits still appears.
Combine these options in this order.

1. With no tests, all lines qualify. Require all `--line-match` tests and
   at least one `--line-any` test if supplied, on the same line. Discard
   hits matching any `--line-exclude` test.
2. Add up to `--line-before N` preceding and `--line-after N` following
   physical lines per hit (0–100 each, default 0). Merge overlapping
   ranges, skipping excluded lines even inside context. Context may
   reveal other private text. Exclusion is a filter, not redaction.
3. `--line-unique` keeps the first selected occurrence of each exact raw
   line in source order. Line endings do not participate.
4. `--line-sort` accepts `number` (default), `characters`, `words`, `depth`
   or `text` (raw, ignoring case). Prefix with a minus for descending
   order, for example `--line-sort=-number`. Ties keep source order.
5. Apply `--line-offset` (default 0) and `--line-limit` (1–500, default 50)
   separately to each record. Use the same options and a row's
   `nextLineOffset` to continue reading that record.

In JSON each row contains `id`, `matches` (hits before context and
deduplication), `selected` (lines before paging) and `excerpts` (the
current line page, possibly empty). `nextLineOffset` is present only
when more lines remain. `--line-count` returns just the ID and the two
counts and rejects line fields, ordering and paging. The outer
[mail view](mail-views.md) counts and cursors always refer to records.

Only match, any and exclude can repeat among line options. Invalid options
exit 2 before configuration or mail access. Integers use nonnegative
decimal notation up to 2147483647 unless a smaller limit is given.

## Markers

Use these names without a value. A line ends at LF or CRLF. A terminal
newline adds no extra line and an empty body has no lines. A blank line
contains only whitespace or is empty. A paragraph is a run of nonblank
lines, including any quoted lines. Quotes are consecutive `>` markers
at column one. Indentation and trailing counts use ASCII spaces and tabs.

These are literal text tests. A link contains `http://` or `https://`
ignoring case. A label uses letters, decimal digits, hyphens or underscores
followed by a colon, a space and content. Trim outer whitespace for labels,
list items, headings, postscripts and fence markers. A bullet marker is
`-`, `+` or `*` followed by a space and content. A numbered item uses
ASCII digits, a period, a space and content. Task boxes after bullets
can be `[ ]`, `[x]` or `[X]`. A literal `TODO:` marker starts the trimmed line or item,
ignoring case. A heading has one to six leading hashes followed by a space
and content. A fence starts with three backticks or tildes. The signature
separator is exactly two hyphens and one space.

| Name | Use |
| --- | --- |
| `question` | Extract questions including quoted history |
| `exclamation` | Find lines containing an exclamation mark |
| `link` | Locate HTTP and HTTPS markers |
| `address` | Find tokens containing an at sign |
| `placeholder` | Locate opening template braces |
| `todo` | Find TODO markers on plain lines or bullets |
| `bullet` | Collect dash, plus and star list items |
| `numbered` | Extract numbered instructions |
| `unchecked` | Collect unchecked Markdown tasks |
| `checked` | Collect completed Markdown tasks |
| `heading` | Extract hash-prefixed Markdown headings |
| `fence` | Find backtick and tilde code fence markers |
| `signature` | Locate exact signature separators |
| `after-signature` | Inspect the footer after the first separator |
| `postscript` | Find P.S. or PS: notes |
| `quoted` | See column-one quoted history |
| `nested` | Find nested quote markers |
| `quote-empty` | Locate empty quote separators |
| `quote-start` | Find the beginning of each quoted block |
| `quote-end` | Find the final line of each quoted block |
| `blank` | Find empty or whitespace-only lines |
| `first` | Read the opening line |
| `last` | Read the final physical line |
| `paragraph-start` | Collect paragraph openings |
| `paragraph-end` | Collect paragraph endings |
| `indented` | Find lines with leading spaces or tabs |
| `tab` | Locate embedded tab characters |
| `trailing` | Find trailing spaces or tabs outside signature separators |
| `crlf` | Inspect lines ending in CRLF |
| `unterminated` | Locate a final line missing a newline |
| `non-ascii` | Find lines containing non-ASCII text |
| `number` | Locate lines containing a decimal digit |
| `caps` | Find uppercase lines without lowercase letters |
| `label` | Find simple key and value labels |
| `comma-list` | Locate lines with at least two commas |
| `parentheses` | Find a pair of parentheses in order |
| `brackets` | Find a pair of square brackets in order |
| `repeated` | See all nonblank exact duplicate lines |
| `repeat-copy` | Find only later copies of a repeated line |
| `adjacent-repeat` | Find consecutive nonblank repeats |

## Tests with values

Use `name=value`. Text matches ignore case except for regular expressions.
Quote the whole test when it contains spaces or shell syntax. Values
must be nonempty. Only the first equals sign separates name and value.
Line, paragraph and tail numbers start at one. Ranges include both ends.
Lengths exclude line endings. Words are separated by Unicode whitespace
and include punctuation.

| Name | Use |
| --- | --- |
| `contains=SHIP` | Search each line for a case-insensitive substring |
| `exact=done.` | Find whole raw lines ignoring case |
| `prefix=hi` | Search the start of raw lines |
| `suffix=reply` | Search the end of raw lines |
| `word=REVIEW` | Match a whitespace-delimited token |
| `regex=PR-[0-9]+` | Find patterns with a Go regular expression |
| `clean-prefix=Prior` | Match a prefix after removing quote markers and spacing |
| `clean-exact=build()` | Match a complete stripped line |
| `item-prefix=todo` | Find list items by content after their marker |
| `at=9` | Jump to a source line number |
| `range=3-5` | Read an inclusive line range |
| `tail=3` | Select the final N physical lines |
| `paragraph=1` | Extract a nonblank paragraph by number |
| `depth=1` | Select a precise quote depth |
| `indent=2` | Find a specific number of indentation characters |
| `min-words=5` | Find lines meeting a word threshold |
| `max-words=0` | Select lines within a word budget |
| `min-chars=23` | Find lines reaching a Unicode length threshold |
| `max-chars=2` | Find short separators by character count |
| `min-bytes=24` | Find lines reaching a decoded byte threshold |

## Excerpt fields

Use `--line-fields number,text` (the default) or another comma-separated
list of distinct field names. Fields use the original body before line
filtering. Missing strings are empty. Blank lines have paragraph zero.
Clean text removes adjacent column-one quote markers and then trims outer
whitespace. A checkbox marker uses one space between bullet and box.

| Name | Use |
| --- | --- |
| `text` | Preserve original indentation and spacing |
| `trimmed` | Strip outer whitespace |
| `clean` | Remove leading quote markers and surrounding whitespace |
| `compact` | Collapse whitespace runs for display |
| `item` | Read task text without its list marker |
| `marker` | Extract the list or checkbox marker |
| `label` | Extract a simple label before the colon |
| `value` | Extract text after a recognized label |
| `first-word` | Read the opening token |
| `last-word` | Read the closing token |
| `words` | Count tokens on a line |
| `characters` | Measure a line in Unicode code points |
| `bytes` | Measure a line in UTF-8 bytes |
| `offset` | Return a zero-based byte offset in the decoded body |
| `ending` | Identify the exact line ending |
| `paragraph` | Map a line to its one-based paragraph |
| `depth` | Measure leading quote depth |
| `indent` | Count leading spaces and tabs |
| `trailing` | Measure trailing spaces and tabs |
| `questions` | Count question marks |
| `digits` | Count decimal digits |
| `longest-word` | Measure the longest token in code points |
| `occurrences` | Count identical raw lines across the body |
| `first-number` | Find the earliest occurrence of a raw line |
| `number` | Return the original one-based line number |
