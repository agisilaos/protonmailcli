package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"protonmailcli/internal/model"
)

func TestAuditValidationBeforeConfig(t *testing.T) {
	for _, tc := range []struct{ local, cmd string }{
		{"0", "filter list --audit unknown"},
		{"1", "filter list --audit= --audit impact"},
		{"1", "tag list -audit unknown --audit=footprint"},
		{"0", "filter test --filter-id f --audit matches --audit pending"},
		{"1", "tag list --audit unused --audit unused"},
		{"1", "tag list --audit="},
		{"1", "filter test --audit footprint"},
		{"0", "tag list --audit footprint"},
		{"1", "filter apply --filter-id a --audit pending"},
		{"1", "filter delete --filter-id a --audit matches"},
	} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", tc.local)
		args := append([]string{"--json", "--config", t.TempDir() + "/missing"}, strings.Fields(tc.cmd)...)
		if code, out := runWorkflow(t, args, ""); code != 2 || !strings.Contains(out, "audit") {
			t.Fatal(tc.cmd, code, out)
		}
	}
}

func TestAuditNoState(t *testing.T) {
	c := newRegressionCLI(t)
	for _, cmd := range []string{"filter list --audit impact", "tag list --audit footprint"} {
		code, out := c.run("", strings.Fields(cmd)...)
		if code != 0 {
			t.Fatal(code, out)
		}
		checkJSONPath(t, regressionData(t, out), "ids", "[]")
	}
	if _, err := os.Stat(filepath.Dir(c.state)); !os.IsNotExist(err) {
		t.Fatal("unexpected state directory", err)
	}
}

func TestAuditMatchesApply(t *testing.T) {
	var st model.State
	if err := json.Unmarshal([]byte(auditSample), &st); err != nil {
		t.Fatal(err)
	}
	for _, f := range st.Filters {
		impact := auditRules(&st, []model.Filter{f}, "impact").Rows[0]
		messages := make(map[string]model.Message)
		for id, m := range st.Messages {
			m.Tags = append([]string(nil), m.Tags...)
			messages[id] = m
		}
		applied := runFilter(f, "apply", messages)
		if impact.Matched != applied.Matched || impact.Pending != applied.Changed {
			t.Fatalf("%v vs %v", impact, applied)
		}
	}
}

func TestAuditScope(t *testing.T) {
	c := viewFixture(t)
	if err := os.WriteFile(c.state, []byte(auditSample), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ local, cmd, path, want string }{
		{"0", "filter list --query Copy --audit same-action", "rows.0.actionPeers", "1"},
		{"1", "filter list --add-tag Pay --sort created --audit impact", "ids", `["a","c","d"]`},
		{"1", "filter list --query Bills --contains voi --audit partial", "rows.0.pending", "3"},
		{"1", "tag list --prefix pay --audit footprint", "rows.0.messages", "3"},
		{"1", "tag list --prefix Red --audit space-variants", "ids", `["Red"]`},
		{"0", "filter test --filter-id f --audit matches", "rows.0.field", `"boundary"`},
		{"1", "filter test --filter-id a --audit by-tag", "matched", "4"},
	} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", tc.local)
		code, out := c.run("", strings.Fields(tc.cmd)...)
		if code != 0 {
			t.Fatal(tc.cmd, code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
}

func TestAuditSparseGroups(t *testing.T) {
	c := viewFixture(t)
	const sparse = `{"auth":{"loggedIn":true},"filters":{"f":{"id":"f","contains":"a","addTag":"K"}},"messages":{
 "9":{"subject":"a","to":["","x","x"],"tags":["","K"]},
 "10":{"body":"a","to":["x"],"tags":["K"]}}}`
	if err := os.WriteFile(c.state, []byte(sparse), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, path, want string }{
		{"by-sender", "groups", "[]"},
		{"by-tag", "groups", `[{"key":"K","count":1,"ids":["10"]},{"key":"K","count":1,"ids":["9"]}]`},
		{"by-recipient", "groups", `[{"key":"x","count":2,"ids":["10","9"]}]`},
		{"by-day", "groups", "[]"},
		{"case-gap", "ids", `["9"]`},
	} {
		code, out := c.run("", "filter", "test", "--filter-id", "f", "--audit", tc.name)
		if code != 0 {
			t.Fatal(code, out)
		}
		checkJSONPath(t, regressionData(t, out), tc.path, tc.want)
	}
}
