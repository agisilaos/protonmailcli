package app

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"protonmailcli/internal/bridge"
)

func uidAsInt(uid string) int {
	n, err := strconv.Atoi(strings.TrimSpace(uid))
	if err != nil {
		return 0
	}
	return n
}

func parsePage(cursor string, limit int) (int, int) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	start := 0
	if strings.TrimSpace(cursor) != "" {
		if n, err := strconv.Atoi(cursor); err == nil && n >= 0 {
			start = n
		}
	}
	return start, limit
}

// imapPage consumes the ascending UID list returned by ListMessages.
func imapPage[T any](items []bridge.DraftMessage, since, cursor string, limit int, record func(*bridge.DraftMessage) T) ([]T, int, string) {
	// IMAP n:* can return the highest UID even when it is below n.
	if strings.TrimSpace(since) != "" {
		lower := uidAsInt(since)
		first := sort.Search(len(items), func(i int) bool { return uidAsInt(items[i].UID) >= lower })
		items = items[first:]
	}
	total := len(items)
	start, limit := parsePage(cursor, limit)
	if start >= total {
		return []T{}, total, ""
	}
	count := min(limit, total-start)
	next := ""
	if start+count < total {
		next = strconv.Itoa(start + count)
	}
	end := total - start
	begin := end - count
	out := make([]T, count)
	if pageHasTies(items, begin, end) {
		// Equal UIDs can have different fetched contents. Preserve the previous
		// sort's tie order, which depends on the entire filtered input.
		sort.Slice(items, func(i, j int) bool { return uidAsInt(items[i].UID) > uidAsInt(items[j].UID) })
		for i := range out {
			out[i] = record(&items[start+i])
		}
	} else {
		for i := range out {
			out[i] = record(&items[end-1-i])
		}
	}
	return out, total, next
}

// Include both adjacent rows to catch ties that straddle a cursor.
func pageHasTies(items []bridge.DraftMessage, begin, end int) bool {
	first := max(0, begin-1)
	prev := uidAsInt(items[first].UID)
	for i := first + 1; i < len(items) && i <= end; i++ {
		uid := uidAsInt(items[i].UID)
		if uid == prev {
			return true
		}
		prev = uid
	}
	return false
}

func messagePage(items []bridge.DraftMessage, mailbox, since, cursor string, limit int) messageListResponse {
	out, total, next := imapPage(items, since, cursor, limit, func(m *bridge.DraftMessage) messageRecord {
		return messageRecord{ID: imapMessageIDForMailbox(mailbox, m.UID), UID: m.UID, From: m.From, To: m.To, Subject: m.Subject, Date: m.Date.UTC().Format(time.RFC3339)}
	})
	return messageListResponse{Messages: out, Count: len(out), Total: total, NextCursor: next, Mailbox: mailbox, Source: "imap"}
}

func draftPage(items []bridge.DraftMessage, mailbox, since, cursor string, limit int, includeContent bool) draftListResponse {
	out, total, next := imapPage(items, since, cursor, limit, func(m *bridge.DraftMessage) draftRecord {
		d := draftRecord{ID: imapMessageIDForMailbox(mailbox, m.UID), UID: m.UID, To: m.To, From: m.From, Subject: m.Subject, Date: m.Date.UTC().Format(time.RFC3339)}
		if includeContent {
			d.Body = m.Body
			d.Flags = m.Flags
		}
		return d
	})
	return draftListResponse{Drafts: out, Count: len(out), Total: total, NextCursor: next, Source: "imap"}
}
