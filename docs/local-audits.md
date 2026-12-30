# Local filter and tag audits

Use `--audit NAME` to investigate saved rules, preview tag changes or trace label use.
These reads use local state. They never query Bridge or change tags.
Filters always use local messages. For tag audits set `PMAIL_USE_LOCAL_STATE=1`.
The Bridge tag command rejects this option. Omit the option for the original list or count output.

```bash
export PMAIL_USE_LOCAL_STATE=1
protonmailcli --state ./simulation.json --json filter list --audit partial
protonmailcli --state ./simulation.json --json filter test --filter-id f_123 --audit pending
protonmailcli --state ./simulation.json --json filter test --filter-id f_123 --audit by-field
protonmailcli --state ./simulation.json --json tag list --audit uncataloged
```

Replace `f_123` with a saved filter ID. Use one report per command.
Repeated `--audit` flags, unknown names and empty audit names exit with code 2.
In JSON, `data` includes `source` (local), `audit`, `count` (returned rows),
`ids` and corresponding `rows`. Empty selections return empty arrays.
Breakdowns return groups instead. Reports can include sensitive identifiers,
rule text, labels and, for address breakdowns, addresses. They omit message text.

Lists accept the usual query flags. Those narrow the returned rows while
peer comparisons use the full local inventory. Tag membership is exact.
Case comparisons use Unicode simple folding except for rule patterns, which
use the [filter engine’s lowercase matching](local-command-behavior.md#local-search-and-filters).
A tag on a message does not establish how it got there.

## Rule health

`filter list --audit impact` scans all messages for each selected rule.
Narrow a large scan with `--query`, `--contains` or `--add-tag`.
All rule reports follow list order, including `--sort created`.
`covered`, `all-pending`, `universal` and `target-exact` require at least one match.
Rows identify the rule, pattern and target. Peer counts exclude the current rule.
An action peer has the same lowercase pattern and exact target.
`total` counts all messages, `targetUses` counts messages bearing the tag
and `outside` counts those bearing it without matching. Other message
counters refer to hits. `pending` counts hits missing the exact tag.
`linked` includes missing draft references. `undated` counts hits where
either timestamp is unknown.

| Audit | Use |
| --- | --- |
| `impact` | Compare match counts and pending changes for every rule |
| `dormant` | Find rules with no matching mail |
| `pending` | Preview rules that would add tags |
| `partial` | Spot rules with a mix of tagged and pending hits |
| `covered` | Check rules whose matches all have the target |
| `all-pending` | Find rules where every hit needs a tag |
| `universal` | Catch rules that match the entire mailbox |
| `single-hit` | Isolate rules matching a single message |
| `majority` | Find rules reaching more than half of all mail |
| `unregistered` | List rules targeting names outside the tag catalog |
| `untouched` | Find targets absent from all messages |
| `outside` | Check target tags also found on nonmatching mail |
| `target-exact` | Find nonempty match sets that exactly equal the tagged set |
| `same-name` | Find rule names that collide ignoring case |
| `same-pattern` | Find repeated lowercase match text |
| `same-action` | Identify equivalent patterns adding the same exact tag |
| `fan-out` | Find patterns adding several different tags |
| `shared-target` | Locate multiple rules feeding one tag |
| `multiple-patterns` | Check tags fed by different patterns |
| `padded-name` | Find rule names with outer whitespace |
| `padded-target` | Inspect target tags with outer whitespace |
| `padded-pattern` | Catch patterns requiring leading or trailing whitespace |
| `phrase` | Review multiword patterns containing a space |
| `single-rune` | Flag broad one-character patterns |
| `subject-only` | Find rules with hits in the subject alone |
| `body-only` | Find rules with hits in the body alone |
| `both-fields` | Find rules repeated in both fields of a message |
| `boundary` | Detect matches requiring the subject and body separator |
| `older-mail` | Find rules matching mail sent before rule creation |
| `newer-mail` | Check for hits at or after rule creation |
| `case-gap` | Find pending hits with a different case spelling of the tag |
| `untagged` | Find rules reaching mail without any tags |
| `other-tags` | Find rules that would add a tag beside existing ones |
| `draft-linked` | Track rules matching messages with a draft reference |
| `missing-draft` | Find rules matching mail with a dangling draft reference |

## Tag usage

`tag list --audit footprint` includes catalog entries and every exact name
observed on messages, drafts or rule targets. IDs are the names themselves,
in lexical order. Counts refer to distinct records. Duplicate counters count
records containing a repeated label. A draft counts as sent when it has a
sent timestamp. For each message with a resolvable draft reference, compare
the two current tag sets. Count each pair once per tag in `shared`,
`mailSide` or `draftSide`. No history is inferred.

| Audit | Use |
| --- | --- |
| `footprint` | Compare catalog status and use across mail, drafts and rules |
| `uncataloged` | Find observed tags missing from the catalog |
| `unused` | List catalog entries unused anywhere |
| `unassigned` | Find registered names absent from both mail and drafts |
| `rule-only` | Identify tags found only in rule definitions |
| `draft-only` | Find labels confined to drafts |
| `mail-only` | Find message tags absent from drafts and rules |
| `everywhere` | Trace tags present across all three inventories |
| `unmanaged` | Find message tags with no targeting rule |
| `rule-mail` | Check which rule targets appear on mail |
| `shared-target` | Find tags targeted by multiple filters |
| `unknown-target` | List filter targets missing from the catalog |
| `unknown-draft` | Locate uncataloged labels on drafts |
| `unknown-mail` | Locate uncataloged labels on messages |
| `open-drafts` | Check tags on drafts without a sent timestamp |
| `sent-drafts` | Review tags on drafts marked sent |
| `mixed-drafts` | Find labels shared by sent and open drafts |
| `draft-repeat` | Find labels reused across drafts |
| `mail-repeat` | Find labels reused across messages |
| `single-mail` | Isolate labels appearing on one message |
| `solo` | Find tags acting as the only distinct label on a message |
| `companions` | Find tags used alongside other labels |
| `always-paired` | Find message tags never used alone |
| `duplicate-mail` | Detect repeated copies of a label on one message |
| `duplicate-draft` | Detect repeated copies of a label on one draft |
| `case-variants` | Locate separate spellings differing only in case |
| `catalog-case` | Find unregistered spellings matching a catalog name by case |
| `space-variants` | Locate names that coincide after trimming whitespace |
| `padded` | Inspect names with outer whitespace |
| `linked-both` | Find labels on both a message and its referenced draft |
| `linked-added` | Find labels only on the message side of a linked pair |
| `linked-absent` | Find labels only on the draft side of a linked pair |
| `missing-draft` | Trace labels on mail with an unresolved draft reference |
| `no-reference` | Check tags on mail without a draft reference |
| `no-catalog-peer` | Find names absent even after a case-insensitive catalog lookup |

## Match evidence

`filter test --filter-id ID --audit matches` shows hits sorted lexically by message ID.
Rows include whether the message matched, where, and whether it has the exact
target. Tag and recipient counts include repeated entries. The field is
`subject`, `body`, `both`, `boundary` (neither field matches alone)
or `none`. Timing compares sent time to rule creation and is `before`,
`since` (including equality) or `unknown`. Draft status is `none`, `missing`,
`open` or `sent`. The two nonmatch reports are `outside` and `untouched`.

| Audit | Use |
| --- | --- |
| `matches` | List every matching message ID |
| `pending` | Preview the exact messages that would gain the tag |
| `covered` | Identify matching messages that already have the target |
| `outside` | Inspect nonmatching messages carrying the target |
| `untouched` | Find mail outside both the rule and its target |
| `subject-only` | Isolate matches confined to the subject |
| `body-only` | Isolate matches confined to the body |
| `both-fields` | Locate matches repeated in both fields |
| `boundary` | Inspect hits that rely on the joining space |
| `case-gap` | Catch pending hits with a case variant of the target |
| `untagged` | Find hits that would receive their first tag |
| `other-tags` | Preview additions alongside existing labels |
| `duplicate-target` | Detect duplicate target entries on matching messages |
| `older-mail` | Review hits sent before this rule was created |
| `newer-mail` | Review hits sent since the rule was created |
| `no-reference` | Inspect hits with no draft reference |
| `open-draft` | Inspect hits referencing an open draft |
| `sent-draft` | Inspect hits referencing a draft marked sent |
| `no-recipient` | Catch hits with an empty To list |
| `multi-recipient` | Review hits with multiple To entries |

## Breakdowns

For `filter test --filter-id ID --audit by-action` and the other breakdowns,
`matched` counts all hits, `count` counts groups and `groups` lists each
`key`, message `count` and lexically sorted `ids` in lexical key order. Each hit counts
once per distinct key. A message can belong to several groups or none.
Missing timestamps skip time groups. Empty strings and empty lists contribute no keys.
Address keys use the full stored strings, including display names and case.

| Audit | Use |
| --- | --- |
| `by-day` | Compare matches by UTC calendar day |
| `by-month` | Track monthly match volume in UTC |
| `by-weekday` | Check which weekdays produce matches in UTC |
| `by-hour` | Compare hits by hour of day in UTC |
| `by-sender` | Group hits by stored sender |
| `by-recipient` | Trace matches to individual To entries |
| `by-tag` | Count matched messages by exact existing tag |
| `by-draft` | Compare draft reference status across hits |
| `by-field` | Compare where matches occur |
| `by-action` | Compare pending and already tagged hits |
