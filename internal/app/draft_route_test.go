package app

import (
	"io"
	"slices"
	"strings"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

// Invalidating the raw arguments makes a second parse observable.
func validatedDraftRoute(t *testing.T, command string) commandRoute {
	t.Helper()
	leaf := newLeafCommand(strings.Fields(command))
	if _, handled, err := leaf.offlineHelp(globalOptions{}, io.Discard); handled || err != nil {
		t.Fatal(command, handled, err)
	}
	if err := leaf.validateArguments(); err != nil {
		t.Fatal(command, err)
	}
	if len(leaf.args) > 2 {
		leaf.args[2] = "--invalid"
	}
	return leaf.route()
}

func TestDraftRouteReusesInputs(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	st := &model.State{Drafts: map[string]model.Draft{"d": {ID: "d", Subject: "old", Body: "old"}}}
	in := strings.NewReader("body\n")
	a := App{Stdin: in}
	route := validatedDraftRoute(t, "draft create --to a,b --to c --subject --help --tag one,two --tag three --body-file -")
	data, dirty, err := a.cmdDraft(route, globalOptions{}, st)
	if err != nil || !dirty {
		t.Fatal(data, dirty, err)
	}
	d := data.(localDraftResponse).Draft
	if !slices.Equal(d.To, []string{"a,b", "c"}) || !slices.Equal(d.Tags, []string{"one,two", "three"}) || d.Subject != "--help" || d.Body != "body\n" || in.Len() != 0 {
		t.Fatalf("created %+v", d)
	}
	route = validatedDraftRoute(t, "draft update --draft-id missing --draft-id d --subject= --body=")
	if _, dirty, err = a.cmdDraft(route, globalOptions{}, st); err != nil || !dirty || st.Drafts["d"].Subject != "" || st.Drafts["d"].Body != "" {
		t.Fatalf("update: %+v %v", st.Drafts["d"], err)
	}
	for _, action := range []string{"get", "delete"} {
		route = validatedDraftRoute(t, "draft "+action+" --draft-id d")
		if _, _, err = a.cmdDraft(route, globalOptions{}, st); err != nil {
			t.Fatal(action, err)
		}
	}
	if _, ok := st.Drafts["d"]; ok {
		t.Fatal("draft not deleted")
	}
	in.Reset(`[{"to":["a"],"body":"hello"}]`)
	route = validatedDraftRoute(t, "draft create-many --stdin")
	data, _, err = a.cmdDraft(route, globalOptions{dryRun: true}, st)
	if err != nil || data.(batchResultResponse).Success != 1 || in.Len() != 0 {
		t.Fatal(data, err)
	}
}

func TestDraftRouteInputOrder(t *testing.T) {
	st := &model.State{Drafts: map[string]model.Draft{"d": {ID: "d"}}, Idempotency: map[string]model.IdempotencyRecord{
		"single": {Operation: "draft.create", Status: "pending"},
		"batch":  {Operation: "draft.create-many", Status: "pending"},
	}}
	for _, tc := range []struct{ mode, command, code string }{
		{"1", "draft update --draft-id absent --body=a --stdin", "not_found"},
		{"1", "draft update --draft-id d --body= --stdin", "validation_error"},
		{"1", "draft create --stdin", "validation_error"},
		{"1", "draft create --to a --body a --stdin", "validation_error"},
		{"1", "draft create-many --file x --stdin", "validation_error"},
		{"0", "draft create --to a --stdin --idempotency-key single", "imap_draft_create_uncertain"},
		{"0", "draft create-many --stdin --idempotency-key batch", "imap_draft_create_uncertain"},
		{"0", "draft create-many --stdin --idempotency-key single", "idempotency_conflict"},
		{"0", "draft list --after bad", "validation_error"},
	} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", tc.mode)
		in := strings.NewReader("untouched")
		a := App{Stdin: in, loadState: func(bool, string, ...string) error { return nil }}
		r := validatedDraftRoute(t, tc.command)
		_, dirty, err := a.dispatch(r, globalOptions{}, config.Config{}, st)
		if dirty || errorCodeFromErr(err, "") != tc.code || int64(in.Len()) != in.Size() {
			t.Fatalf("%s: dirty=%v, err=%v, remaining=%d", tc.command, dirty, err, in.Len())
		}
	}
}

func TestBareDraftDefaults(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", mode)
		for _, action := range []string{"create", "create-many", "update", "get", "delete"} {
			r := validatedDraftRoute(t, "draft "+action)
			a := App{loadState: func(bool, string, ...string) error { return nil }}
			if _, _, err := a.dispatch(r, globalOptions{}, config.Config{}, new(model.State)); errorCodeFromErr(err, "") != "validation_error" {
				t.Fatalf("mode %s %s: %v", mode, action, err)
			}
		}
		r := validatedDraftRoute(t, "draft list")
		data, dirty, err := (App{}).dispatch(r, globalOptions{}, config.Config{}, new(model.State))
		if mode == "1" {
			if r.draftList != nil || dirty || err != nil || data.(localDraftListResponse).Count != 0 {
				t.Fatalf("local list: data=%v dirty=%v err=%v", data, dirty, err)
			}
		} else if r.draftList == nil || r.draftList.limit != 50 || dirty || errorCodeFromErr(err, "") != "config_error" {
			t.Fatalf("Bridge list: flags=%+v dirty=%v err=%v", r.draftList, dirty, err)
		}
	}
}
