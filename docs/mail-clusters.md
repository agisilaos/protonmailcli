# Work with related messages

Use `--cluster-by` on `search messages`, `search drafts` or `draft list`.
A cluster is a set of matching rows with the same key. This is a read-only
comparison of decoded mail. Topic similarities and subject prefixes do
not establish actual threading, delivery or whether anyone answered.

For example, use an existing local simulation to find the newest message
on each recurring topic, compare copies of a draft, or count retained
messages by sender domain.

```bash
export PMAIL_USE_LOCAL_STATE=1
./protonmailcli --json search messages --cluster-by topic --cluster-match repeated --keep newest --fields id,subject,cluster-count,cluster-first-id
./protonmailcli --json draft list --cluster-by content --cluster-match repeated --view ids
./protonmailcli --json search messages --cluster-by topic --keep newest --report from-domain
```

## Order of operations

1. The usual search, UID bound and [row conditions](mail-views.md) select
   candidates. Bridge still fetches all server matches using body peeks.
2. Each candidate joins at most one cluster. Missing or empty keys drop
   out. With clustering enabled, JSON data includes `clustered` and
   `unclustered` row counts at this point, before cluster conditions.
3. All `--cluster-match` tests must pass. Use each test once. Cluster fields
   and tests use all members before `--keep`, even if the output shows just one.
4. Without `--keep`, retain all members of qualifying clusters. With it,
   retain one eligible member per cluster and skip clusters without one.
5. The usual `total`, sorting, cursor offsets, page limits and reports
   operate on retained rows. Reuse the same options when paging. A report
   counts retained messages and can regroup them under different keys.

By default rows retain the usual ordering. Use `--sort cluster` to keep
members adjacent in anchor order or `--sort=-cluster` to reverse group
order. Within each cluster the usual ID tie order applies. A page can
split a cluster. Clusters with identical anchor UIDs use first encounter
as a secondary sort key.

Supply `--cluster-by` and `--keep` at most once each. Keep rules, cluster
conditions and cluster fields require a grouping key. Invalid options
exit 2 before configuration or mailbox access. Local drafts have no sender,
so sender-based keys, conditions and fields are unavailable there.

## Grouping keys

Pass one name to `--cluster-by`. Dates are UTC. A key with two components
requires both. Exact subject and body keys retain case, whitespace and line
endings. Only `trimmed-body` drops outer Unicode whitespace. Topics use the
existing [subject prefix and label rules](mail-insights.md) and ignore case.
Addresses, domains and tags ignore case. Sets discard order, duplicates and
empty strings. A complete To list has at least one entry and a parsed
domain for each. Audience and recipient domain keys require complete lists.
A sender key requires a parsed From address.

The examples in the following table assume `--keep newest`. Omit that
option to see every member, including undated rows with a usable key.

| Name | Use |
| --- | --- |
| `subject` | Keep the latest copy of each exact subject |
| `folded-subject` | Collapse subject case variations |
| `topic` | Combine replies and forwards under their topic |
| `topic-rest` | Connect topics across different bracket labels |
| `topic-label` | Pick the latest message per bracket label |
| `body` | Collapse identical decoded bodies |
| `trimmed-body` | Ignore outer whitespace when comparing bodies |
| `content` | Collapse exact subject and body duplicates |
| `sender` | Find the last message from each sender |
| `sender-domain` | Find the latest mail per sending domain |
| `audience` | Combine equivalent recipient lists despite ordering |
| `domains` | Compare identical sets of recipient domains |
| `tags` | Return the latest example of each tag combination |
| `day` | Choose one dated message per UTC day |
| `week` | Find the last activity in each ISO week |
| `month` | Find the last message each month |
| `quarter` | Compare the final message in each quarter |
| `year` | Read the most recent message of each year |
| `weekday` | Sample the latest mail for each weekday |
| `hour` | Compare activity by UTC hour across dates |
| `sender-topic` | Find the latest contribution per sender and topic |
| `sender-day` | Condense each sender’s daily traffic |
| `sender-body` | Find repeated content from the same sender |
| `domain-topic` | Compare the latest contributions by sender domain within a topic |
| `topic-day` | Follow daily updates within each topic |
| `topic-week` | Follow weekly updates within each topic |
| `topic-month` | Trace monthly activity per topic |
| `topic-audience` | Detect changes to the recipient list within a topic |
| `subject-audience` | Separate reused subjects sent to different audiences |
| `audience-day` | Identify the latest message per audience each day |

## Representative selection

Pass a name to `--keep`. Date-based choices require a usable date. Ties
use ascending local ID or descending numeric Bridge UID, then input order
for repeated UIDs, independently of final `--sort`. Text checks use the
[mail view definitions](mail-views.md). Recipient scores use the decoded
To list, including any raw unparsed local entries. Link checks look for
HTTP or HTTPS markers. Question checks use a literal question mark.

| Name | Use |
| --- | --- |
| `newest` | Retain the latest dated member of each cluster |
| `oldest` | Recover the earliest dated member |
| `largest` | Locate the largest body in bytes |
| `smallest` | Locate the shortest body in bytes |
| `most-words` | Find the most verbose message |
| `fewest-words` | Select a concise message by token count |
| `most-lines` | Find the longest message by line count |
| `most-recipients` | Identify the widest distinct distribution |
| `fewest-recipients` | Identify the narrowest distinct distribution |
| `most-tags` | Find the member with the most distinct tags |
| `most-domains` | Find the widest spread of recipient domains |
| `most-questions` | Find the most lines containing questions |
| `least-quoted` | Find a copy with the fewest quoted lines |
| `latest-reply` | Locate the latest reply by subject prefix |
| `first-original` | Find the earliest original subject |
| `latest-forward` | Find the most recent forwarded subject |
| `latest-question` | Surface the last message containing a body question |
| `latest-untagged` | Surface the most recent untagged message |
| `latest-link` | Locate the last message with a web link |
| `latest-text` | Skip blank bodies when choosing the latest message |

## Cluster conditions

Pass names to `--cluster-match`. Sender tests are `multiple-senders`,
`multiple-domains` and `shared-sender`. Conditions comparing distinct values
ignore missing values. Shared sender, shared audience and same-day tests
require at least two records, all with the specified property available.
Different tag sets include the empty set. Latest tests use the newest
dated member with the same ties as representative selection.

| Name | Use |
| --- | --- |
| `repeated` | Find groups with more than one member |
| `singleton` | Isolate one-off messages |
| `multi-day` | Find groups active on multiple UTC dates |
| `multi-month` | Find groups spanning calendar months |
| `same-day` | Catch repeated messages confined to one dated day |
| `multiple-senders` | Trace contributions by different sender addresses |
| `multiple-domains` | Find groups involving multiple sender domains |
| `shared-sender` | Find repeated mail entirely from one parsed address |
| `changed-audience` | Detect different complete recipient sets |
| `shared-audience` | Find repeated mail to a stable audience |
| `mixed-tags` | Find groups mixing tagged and untagged mail |
| `tag-changes` | Compare groups with different tag sets |
| `duplicate-body` | Find groups reusing a nonempty decoded body |
| `duplicate-content` | Identify duplicate subject and body pairs inside a group |
| `varied-bodies` | Isolate groups with differing nonempty decoded bodies |
| `varied-subjects` | Find groups with several nonempty exact subject lines |
| `has-reply` | Find groups containing a reply prefix |
| `has-forward` | Identify groups containing a forward prefix |
| `has-original` | Require a member with an original subject |
| `has-question` | Find groups containing a question in the body |
| `has-link` | Collect related mail around web links |
| `has-quote` | Find groups containing quoted text |
| `latest-question` | Find groups whose newest message contains a question |
| `latest-untagged` | Flag groups whose newest message has no tags |
| `latest-reply` | Find groups ending with a reply prefix |

## Cluster fields

Add these to `--fields`. Each retained member receives the same cluster
statistics. The anchor in `cluster-id` follows the ID tie rule above
and can change if the search changes. Repeated Bridge UIDs are separate
rows and may share an ID. Missing dated IDs and timestamps give empty
strings. Counts of distinct values skip missing values. To statistics
require complete lists. The fields never include raw grouping text.

| Name | Use |
| --- | --- |
| `cluster-id` | Identify the group by its default-order member |
| `cluster-count` | Count matching records in the group |
| `cluster-first-id` | Link directly to the earliest dated message |
| `cluster-last-id` | Link directly to the latest dated message |
| `cluster-first` | Show when the group first appeared |
| `cluster-last` | Show the most recent group timestamp |
| `cluster-days` | Count distinct active UTC days |
| `cluster-months` | Count distinct active UTC months |
| `cluster-senders` | Measure the number of distinct parsed senders |
| `cluster-sender-domains` | Count participating sender domains |
| `cluster-recipients` | Count unique recipients across complete To lists |
| `cluster-recipient-domains` | Measure domain reach across complete To lists |
| `cluster-audiences` | Count distinct complete recipient lists |
| `cluster-tags` | Count distinct nonempty tags across the group |
| `cluster-subjects` | Count different nonempty exact subjects |
| `cluster-topics` | Count distinct stripped topics |
| `cluster-bodies` | Count distinct nonempty bodies |
| `cluster-bytes` | Sum decoded body bytes |
| `cluster-words` | Total body word counts |
| `cluster-replies` | Count messages with reply prefixes |
| `cluster-forwards` | Count messages with forward prefixes |
| `cluster-questions` | Count members with a body question |
| `cluster-links` | Count messages containing web links |
| `cluster-untagged` | Count members without tags |
| `cluster-quoted` | Count messages with quoted lines |
