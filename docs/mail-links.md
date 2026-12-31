# Inspect web links in mail

Use `--view links` on `message get`, `draft get`, `draft list`, `search messages`
and `search drafts`. The default fields are `line,host`. Full URLs, paths,
parameters and fragments can include private data. Review output before
sharing it. No links are opened. Bridge still fetches the usual mail.

With a local simulation already configured, try these examples.

```bash
PMAIL_USE_LOCAL_STATE=1 ./protonmailcli --json --no-input --config ./simulation.toml --state ./simulation.json search messages --view links --link-unique host
PMAIL_USE_LOCAL_STATE=1 ./protonmailcli --json --no-input --config ./simulation.toml --state ./simulation.json draft list --view links --link-match http --link-count
PMAIL_USE_LOCAL_STATE=1 ./protonmailcli --json --no-input --config ./simulation.toml --state ./simulation.json search messages --match has-url=campaign --view ids
```

## Choosing links

On searches and draft lists, use `--match has-url=TEST`, `--any has-url=TEST`
or `--exclude has-url=TEST` to test whole records before clustering, reports
or paging. Each test can match a different URL. Existing `has-link` still
checks for a literal scheme marker.

All `--link-*` options require `--view links` and operate separately on each
returned record. Records with no matches still appear. The CLI applies
the following steps in order.

1. Require every `--link-match` and at least one `--link-any` if supplied on
   the same link. Discard links matching any `--link-exclude`. Only these
   three link options can repeat. Without filters all parsed links match.
2. Optionally keep the first match per `--link-unique url`, `host`, `origin`
   or `base`. Equality uses the corresponding field exactly.
3. Use `--link-sort position` (default), `host`, `path`, `length`, `depth`,
   `port` (effective port) or `params` (pair count). Prefix with a minus for
   descending order. Text sorts by byte, ties keep source order.
4. Skip `--link-offset` links (default 0) and return up to `--link-limit`
   (1–500, default 50). Use the row's `nextLinkOffset` for another page
   of that record. Outer paging always applies to records.

JSON rows include `id`, `matches` before deduplication, `selected` after
deduplication, `links` and, when more remain, `nextLinkOffset`. Use
`--link-count` for only the ID and counts. It rejects link fields, sorting
and paging. Invalid options exit 2 before configuration or mail access.

## What counts as a link

The scanner reads decoded body text, including quoted history and any
fallback HTML, literally. It does not interpret HTML entities, Markdown,
relative links or wrapped lines. This is a text heuristic and cannot
establish where a browser will navigate. Use it for inspection only.

A candidate begins with HTTP:// or HTTPS:// ignoring ASCII case at a line
start, after whitespace, an angle bracket, single or double quote,
backtick or one of `([{=:*`. It ends before whitespace, an angle bracket,
quote or backtick. The first scheme marker in a token consumes the rest of
that token. Trailing periods, commas and surplus closing parentheses,
brackets or braces are stripped, even when intended as URL data.
Go's net/url parser must accept the result. Missing hosts, user information,
escaped hosts, invalid query escapes and ports outside 1–65535 are skipped.
Hosts use lowercase without DNS lookups, IDNA conversion or removing a
trailing dot. IPv6 hosts omit brackets in `host` and retain them in `authority`.

Lines start at one and split at LF. Quoted lines begin with `>` at column
one. Lengths and offsets count bytes in the decoded body. Paths retain
original escapes and may be empty. Segments exclude empty components.
The filename is the part after the last slash. A suffix starts at the
last dot with text on both sides. It does not establish file type.
Split queries at ampersands and ignore empty pieces. Split each piece at
the first equals sign. Missing values are empty. Decode percent escapes
and turn plus signs into spaces in parameter names and values. Fragments
decode percent escapes and preserve plus signs.

## Tests

Use marker names alone or pass `name=value`. Quote arguments containing
shell syntax or spaces. Values must be nonempty. Comparisons are exact
unless indicated. Host, domain, origin and extension tests ignore case using Unicode simple folding after lowercasing.
Domain includes the named host and dot-separated subdomains. Ports use
80 for HTTP and 443 for HTTPS when omitted. Bounds are inclusive except
for before and after. Integers are decimal from 0 to 2147483647 with
positive line numbers and ports restricted to 1–65535.

| Test | Use |
| --- | --- |
| `https` | Find HTTPS references |
| `http` | Locate plain HTTP references |
| `ip` | Collect links with numeric IP hosts |
| `ipv4` | Identify dotted IPv4 destinations |
| `ipv6` | Identify IPv6 destinations |
| `explicit-port` | Find manually specified ports |
| `custom-port` | Find ports other than the scheme default |
| `root` | List home page references |
| `directory` | Collect non-root paths ending in a slash |
| `extension` | Find filenames with a suffix |
| `query` | Find nonempty query text |
| `fragment` | Find nonempty fragments |
| `campaign` | Find decoded parameter names starting with lowercase `utm_` |
| `quoted` | Isolate links in quoted lines |
| `escaped-path` | Find percent escapes in paths |
| `escaped-query` | Find percent escapes in query strings |
| `repeated-key` | Detect repeated query parameter names |
| `empty-value` | Find parameters without values |
| `multi-key` | Locate queries with several distinct keys |
| `no-port` | Find links using implicit ports |
| `host=docs.example.invalid` | Match a host regardless of case |
| `domain=example.invalid` | Include a domain and its subdomains |
| `host-prefix=shop.` | Select a named host prefix |
| `port=443` | Match the effective service port |
| `path=/help` | Select an exact escaped path |
| `path-prefix=/a/` | Select a path subtree |
| `path-contains=Blue` | Search inside a path |
| `extension-is=pdf` | Match filename extensions ignoring case |
| `filename=Note.PDF` | Locate a specific file across hosts |
| `query-key=id` | Find a named parameter |
| `query-value=a+b` | Match a decoded query value |
| `fragment-is=more` | Select an anchor by name |
| `line=5` | Inspect links on one source line |
| `min-depth=2` | Select nested paths |
| `min-length=70` | Find long references |
| `max-length=20` | Select short references |
| `regex=feed[.]xml` | Apply a Go pattern to original URLs |
| `segment=api` | Match a whole path component |
| `key-prefix=utm_` | Select a family of parameter names |
| `origin=http://shop.example.invalid` | Match a scheme and authority together |
| `path-suffix=/help` | Select a shared endpoint suffix |
| `host-contains=shop` | Search hostnames for a substring |
| `max-depth=1` | Limit the path hierarchy depth |
| `min-params=2` | Find parameter-heavy links |
| `max-params=0` | Exclude parameterized URLs |
| `after-line=5` | Read links below a line |
| `before-line=4` | Read links above a line |
| `stem=Note` | Find a file across extensions |
| `first-segment=a` | Select a top-level path family |
| `param=id=8` | Match a specific key and value pair |

## Fields

Use a comma-separated list of distinct names with `--link-fields`. Missing text is empty. Source positions refer to the unfiltered body. The origin retains explicit default ports.

| Field | Use |
| --- | --- |
| `position` | Number parsed links from one in source order |
| `line` | Report the body line number |
| `column` | Return the one-based Unicode code point column |
| `offset` | Return the zero-based byte offset |
| `length` | Measure URL length in bytes |
| `scheme` | Extract the lowercase scheme |
| `host` | Export host names alone |
| `port` | Return the explicit port |
| `effective-port` | Resolve default or explicit port numbers |
| `authority` | Keep host and explicit port together |
| `origin` | Extract a scheme and authority |
| `path` | Keep the escaped path |
| `decoded-path` | Decode path escapes for inspection |
| `depth` | Count nonempty path segments |
| `segments` | Split paths without decoding separators |
| `filename` | Extract a final filename |
| `stem` | Remove the last filename extension |
| `extension` | Normalize a file suffix |
| `query` | Preserve the raw query |
| `keys` | List sorted unique parameter names |
| `values` | Read decoded values in source order |
| `pairs` | Preserve ordered parameter pairs |
| `query-count` | Count parameters including repeats |
| `fragment` | Extract the decoded anchor |
| `url` | Preserve the complete matched URL |
| `base` | Drop query and fragment while keeping original spelling |
| `directory` | Read the parent directory path |
| `first-segment` | Return the top-level path component |
| `last-segment` | Return the last nonempty path segment |
| `quoted` | Report whether the source line is quoted |
