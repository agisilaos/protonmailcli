package app

import (
	"flag"
	"slices"
	"testing"
)

func TestMailFlagBindingsArePerInvocation(t *testing.T) {
	first, draft := newLocalDraftCreateFlags()
	second, other := newLocalDraftCreateFlags()
	if err := first.Parse([]string{"--to", "one", "--to", "two", "--tag", "a", "--tag", "b", "--body-file", "-"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(draft.to, sliceFlag{"one", "two"}) || !slices.Equal(draft.tags, sliceFlag{"a", "b"}) || draft.bodyFile != "-" {
		t.Fatalf("first draft: %+v", draft)
	}
	if len(other.to) != 0 || len(other.tags) != 0 || other.bodyFile != "" || second.NFlag() != 0 {
		t.Fatalf("flags leaked: %+v", other)
	}
	if err := second.Parse([]string{"--stdin"}); err != nil || !other.stdinBody || draft.stdinBody {
		t.Fatalf("independent body input: %+v, %+v, %v", draft, other, err)
	}
}

func TestMailFlagModeBoundaries(t *testing.T) {
	for _, tc := range []struct {
		path, name    string
		local, bridge bool
	}{
		{"draft create", "tag", true, false},
		{"draft create", "idempotency-key", false, true},
		{"draft create-many", "idempotency-key", false, true},
		{"message send", "idempotency-key", false, true},
		{"message send-many", "idempotency-key", false, true},
		{"message send", "smtp-password-file", true, true},
		{"message send-many", "smtp-password-file", false, true},
		{"message follow-up", "idempotency-key", true, true},
		{"draft list", "limit", false, true},
		{"search messages", "cursor", false, true},
	} {
		for _, local := range []bool{false, true} {
			want := tc.bridge
			if local {
				want = tc.local
			}
			if got := leafFlags(tc.path, local).Lookup(tc.name) != nil; got != want {
				t.Errorf("%s --%s local=%t: present=%t, want %t", tc.path, tc.name, local, got, want)
			}
		}
	}
}

func TestBatchFlagInputsStayIndependent(t *testing.T) {
	create, drafts := newLocalDraftCreateManyFlags()
	send, messages := newLocalMessageSendManyFlags()
	if err := create.Parse([]string{"--file", "drafts.json"}); err != nil {
		t.Fatal(err)
	}
	if err := send.Parse([]string{"--stdin"}); err != nil {
		t.Fatal(err)
	}
	if drafts.file != "drafts.json" || drafts.fromStdin || messages.file != "" || !messages.fromStdin {
		t.Fatalf("batch inputs: drafts=%+v messages=%+v", drafts, messages)
	}
}

func TestDraftListAndSearchFlagDefaults(t *testing.T) {
	list, drafts := newIMAPDraftListFlags()
	search, messages := newIMAPSearchFlags()
	if drafts.limit != 50 || messages.limit != 50 || drafts.cursor != "" || messages.cursor != "" {
		t.Fatalf("pagination defaults: drafts=%+v messages=%+v", drafts, messages)
	}
	if list.Lookup("query").Usage != "text query" || search.Lookup("query").Usage != "query" {
		t.Fatal("draft list and search must retain their distinct query help")
	}
	if err := search.Parse([]string{"--from", "sender", "--to", "recipient", "--limit", "3", "--cursor", "6"}); err != nil {
		t.Fatal(err)
	}
	if messages.from != "sender" || messages.to != "recipient" || messages.limit != 3 || messages.cursor != "6" || drafts.limit != 50 || drafts.cursor != "" {
		t.Fatalf("list bindings: drafts=%+v messages=%+v", drafts, messages)
	}
}

func leafFlags(path string, local bool) *flag.FlagSet {
	cmd := leafCommand{local: local}
	return cmd.bindFlags(path)
}
