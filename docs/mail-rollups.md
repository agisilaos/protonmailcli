# Filter and rank groups of messages

On `search messages`, `search drafts` and `draft list`, use a grouped
`--report` to see which sites appear in mail or which topics carry open
tasks. All existing groupings also accept the new totals and filters.
The following examples use an existing local simulation.

```bash
PMAIL_USE_LOCAL_STATE=1 ./protonmailcli --json --no-input --config ./simulation.toml --state ./simulation.json search messages --report url-host --min-count 2
PMAIL_USE_LOCAL_STATE=1 ./protonmailcli --json --no-input --config ./simulation.toml --state ./simulation.json search messages --report topic --group-fields line-unchecked,line-checked --group-match above=line-unchecked:line-checked
PMAIL_USE_LOCAL_STATE=1 ./protonmailcli --json --no-input --config ./simulation.toml --state ./simulation.json draft list --report tag --group-fields last,line-placeholder --group-match min=line-placeholder:1 --group-order asc:last
```

## How records contribute

Record conditions and [clustering](mail-clusters.md) run first. Each
remaining record contributes once per distinct nonempty key. A message
with three links to one host and one to another contributes **one** to
each host's count and **four** to each host's `urls` total. All columns
describe whole records. Adding totals across groups can double-count mail.
JSON `total` includes records without group keys and stays unchanged by
group filters and limits. Bridge still fetches the usual mail. No links
are opened.

The [link scanner](mail-links.md) and [line markers](mail-excerpts.md)
work on decoded text, including quoted history and any fallback HTML.
Keys such as filenames, path components, labels and parameter names can
contain private text. Inspect output before sharing.

## Select and order groups

Use these options only on grouped reports. They reject `count` and
`summary`. Invalid options exit 2 before configuration or mail access.

1. Apply the inclusive `--min-count` and `--max-count` limits. Require all
   repeated `--group-match` tests and at least one `--group-any` if given.
   A matching `--group-exclude` always removes a group.
2. Sort with `--group-order`. Defaults remain descending count, descending
   selected numeric fields and ascending key. Use `asc:` or `desc:` before
   any of those names to choose direction explicitly. For selected dates
   use `asc:first`, `desc:first`, `asc:last` or `desc:last`. Missing dates
   sort last in both directions. Ties use ascending keys.
3. Apply `--top` to the remaining groups.

Key tests use the exact output text and preserve everything after the
first equals sign. Quote shell syntax and spaces. Empty values are invalid.

| Test | Meaning |
| --- | --- |
| `key=work` | Exact key |
| `prefix=team/` | Starts with the given text |
| `suffix=.invalid` | Ends with the given text |
| `contains=ops` | Contains a substring |
| `regex=^team[0-9]` | Go regular expression, case sensitive by default |
| `min=urls:2` | At least two links |
| `max=urls:4` | At most four links |
| `eq=urls:0` | Exactly zero links |
| `above=urls:count` | Left column strictly greater than right |
| `below=urls:count` | Left column strictly less than right |
| `same=urls:count` | Both totals equal |

Numeric tests accept `count` and numeric columns selected in
`--group-fields`. Literal thresholds are decimal integers from 0 to
9223372036854775807. Date columns support ordering only.

## Group keys

URL hosts, origins and extensions use Unicode case folding. Explicit ports
remain in origins. Paths retain escapes and case. Query names are decoded
and case sensitive. Body report keys with invalid UTF-8 are skipped.
Host and origin keys and distinct host counts require valid UTF-8 in the
original authority. A malformed path does not remove a valid host.
File extensions require valid suffix bytes, even when the stem is malformed. Line labels
preserve case. Quote depth starts at one. Lists include task boxes as
bullets. Volume bands are `0`, `1`, `2-5`, `6-10` and `11+`.
Task status is `none`, `open`, `closed` or `mixed`. Repeat status is
`adjacent` if any consecutive nonblank lines match exactly, otherwise
`separated` for other repeated nonblank lines or `none`.

| Report | Use |
| --- | --- |
| `url-host` | Rank web hosts by message reach |
| `url-origin` | Separate sites by scheme and explicit port |
| `url-scheme` | Compare HTTPS and HTTP usage |
| `url-port` | Group destinations by effective port |
| `url-extension` | Inventory referenced file suffixes |
| `url-filename` | Find repeated filenames across hosts |
| `url-key` | List query parameter names without values |
| `url-section` | Compare top-level path sections |
| `url-host-kind` | Separate named hosts and IP families |
| `url-volume` | Bucket messages by parsed URL volume |
| `url-sources` | Compare current and quoted link sources |
| `url-host-count` | Group by distinct destination count |
| `line-label` | Discover body labels such as Owner |
| `heading-level` | Find messages by heading level |
| `quote-level` | Group messages by observed quote depths |
| `task-status` | Separate open, closed and mixed checklists |
| `open-tasks` | Group by number of unchecked tasks |
| `list-style` | Compare bullet and numbered lists |
| `code-fence` | Distinguish tilde and backtick code fences |
| `line-repeat` | Identify messages with consecutive or separated repeated lines |

## Group fields

Select comma-separated names with `--group-fields`. Each `line-` or `url-` marker counts occurrences using the corresponding line or link test. A line with several hits counts once for that line test. The `max-` fields measure peaks across the group.

| Field | Use |
| --- | --- |
| `line-exclamation` | Count lines with exclamation marks |
| `line-link` | Count lines containing web scheme markers |
| `line-address` | Count lines with address markers |
| `line-placeholder` | Locate unresolved template lines by group |
| `line-todo` | Count explicit TODO markers |
| `line-numbered` | Measure numbered list entries |
| `line-unchecked` | Sum unchecked task boxes |
| `line-checked` | Total completed task boxes |
| `line-heading` | Count Markdown heading lines |
| `line-fence` | Count code fence markers |
| `line-signature` | Count signature delimiters |
| `line-after-signature` | Measure lines below signature delimiters |
| `line-postscript` | Count postscripts |
| `line-nested` | Measure deeply quoted lines |
| `line-quote-empty` | Count empty quoted separators |
| `line-quote-start` | Count separate quotation blocks |
| `line-indented` | Count lines with leading indentation |
| `line-tab` | Track lines containing tabs |
| `line-trailing` | Count lines with trailing whitespace |
| `line-crlf` | Count CRLF line endings |
| `line-unterminated` | Count final lines missing a newline |
| `line-non-ascii` | Measure lines with non-ASCII text |
| `line-caps` | Count uppercase lines |
| `line-label` | Total structured key and value labels |
| `line-parentheses` | Count lines with paired parentheses |
| `line-brackets` | Count lines with paired square brackets |
| `line-repeated` | Measure all instances of repeated nonblank lines |
| `line-repeat-copy` | Count redundant copies beyond the first |
| `line-adjacent-repeat` | Count immediately repeated lines |
| `line-number` | Count lines containing decimal digits |
| `url-https` | Sum HTTPS references |
| `url-http` | Sum plain HTTP references |
| `url-ip` | Count numeric IP destinations |
| `url-ipv4` | Count IPv4 references |
| `url-ipv6` | Count IPv6 references |
| `url-explicit-port` | Count references with stated ports |
| `url-custom-port` | Count nondefault service ports |
| `url-root` | Count links to site roots |
| `url-directory` | Measure non-root directory references |
| `url-extension` | Count URLs with file suffixes |
| `url-query` | Count URLs carrying query text |
| `url-fragment` | Count links with anchors |
| `url-campaign` | Measure URLs with campaign keys |
| `url-quoted` | Count web references in quoted history |
| `url-escaped-path` | Count percent-escaped paths |
| `url-escaped-query` | Count percent-escaped queries |
| `url-repeated-key` | Find URLs with duplicate parameter names |
| `url-empty-value` | Count URLs with missing parameter values |
| `url-multi-key` | Count links with multiple parameter names |
| `url-no-port` | Count references with implicit ports |
| `urls` | Count all parsed URL occurrences |
| `url-hosts` | Sum distinct hosts per message |
| `url-params` | Total query pairs including repeated keys |
| `url-repeats` | Count exact URL copies after the first per message |
| `max-urls` | Find peak links in one message |
| `max-url-hosts` | Find the widest destination spread |
| `max-url-depth` | Find the deepest referenced path |
| `max-url-params` | Find the largest parameter list on one URL |
| `max-open-tasks` | Find the largest unchecked list |
| `max-line-repeat` | Find the most copies of a nonblank line in one message |
