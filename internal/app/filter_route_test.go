package app

import (
	"io"
	"os"
	"strings"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func BenchmarkFilterRoute(b *testing.B) {
	b.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	for _, tc := range []struct{ name, command string }{
		{"create", "filter create --name invoices --contains invoice --add-tag paid"},
		{"test", "filter test --filter-id f"},
		{"apply", "filter apply --filter-id f"},
		{"delete", "filter delete --filter-id f"},
		{"list", "filter list"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			args := strings.Fields(tc.command)
			g := globalOptions{dryRun: true}
			st := &model.State{Filters: map[string]model.Filter{"f": {ID: "f", Contains: "invoice", AddTag: "paid"}}}
			b.ReportAllocs()
			for b.Loop() {
				leaf := newLeafCommand(args)
				if _, handled, err := leaf.offlineHelp(g, io.Discard); handled || err != nil {
					b.Fatal(handled, err)
				}
				if err := leaf.validateArguments(); err != nil {
					b.Fatal(err)
				}
				if data, _, err := (App{}).dispatch(leaf.route(), g, config.Config{}, st); err != nil || data == nil {
					b.Fatal(data, err)
				}
			}
		})
	}
}

func BenchmarkFilterPreviewCLI(b *testing.B) {
	b.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	dir := b.TempDir()
	if err := os.WriteFile(dir+"/config.toml", nil, 0600); err != nil {
		b.Fatal(err)
	}
	args := []string{"--json", "--dry-run", "--config", dir + "/config.toml", "--state", dir + "/state.json", "filter", "create", "--name", "invoices", "--contains", "invoice", "--add-tag", "paid"}
	b.ReportAllocs()
	for b.Loop() {
		if code := Run(args, strings.NewReader(""), io.Discard, io.Discard); code != 0 {
			b.Fatal(code)
		}
	}
}

// Mutate the raw arguments after validation. Dispatch must use the original
// values, including repeated flags and a help token consumed as a value.
func TestFilterUsesValidatedFlags(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", mode)
		for _, action := range []string{"create", "test", "apply", "delete"} {
			t.Run(mode+"/"+action, func(t *testing.T) {
				args := []string{"filter", action, "--filter-id", "missing", "--filter-id", "f"}
				if action == "create" {
					args = []string{"filter", "create", "--name", "old", "--name", "--help", "--contains", "invoice", "--add-tag", "paid"}
				}
				leaf := newLeafCommand(args)
				if _, handled, err := leaf.offlineHelp(globalOptions{}, io.Discard); handled || err != nil {
					t.Fatal(handled, err)
				}
				if err := leaf.validateArguments(); err != nil {
					t.Fatal(err)
				}
				args[2] = "--invalid"
				st := &model.State{Filters: map[string]model.Filter{"f": {ID: "f", Contains: "invoice", AddTag: "paid"}}, Messages: map[string]model.Message{"m": {Subject: "invoice"}}}
				data, dirty, err := (App{}).dispatch(leaf.route(), globalOptions{}, config.Config{}, st)
				if err != nil || dirty != (action != "test") {
					t.Fatalf("dirty=%v err=%v", dirty, err)
				}
				switch action {
				case "create":
					f := data.(filterCreateResponse).Filter
					if f.Name != "--help" || f.Contains != "invoice" || f.AddTag != "paid" || st.Filters[f.ID].Name != f.Name {
						t.Fatalf("created %+v", f)
					}
				case "delete":
					if len(st.Filters) != 0 || data != (filterDeleteResponse{Deleted: true, FilterID: "f"}) {
						t.Fatalf("delete: %+v", data)
					}
				case "test", "apply":
					if result := data.(filterApplyResponse); result.Mode != action || result.FilterID != "f" || result.Matched != 1 {
						t.Fatalf("result: %+v", result)
					}
				}
			})
		}
	}
}

func TestFilterValidationOrder(t *testing.T) {
	for _, tc := range []struct {
		args, code string
		exit       int
	}{
		{"filter create", "validation_error", 2},
		{"filter delete", "not_found", 5},
		{"filter apply", "not_found", 5},
		{"filter test", "not_found", 5},
		{"filter unknown", "usage_error", 2},
	} {
		leaf := newLeafCommand(strings.Fields(tc.args))
		if err := leaf.validateArguments(); err != nil {
			t.Fatalf("%s rejected before dispatch: %v", tc.args, err)
		}
		_, dirty, err := (App{}).dispatch(leaf.route(), globalOptions{}, config.Config{}, new(model.State))
		if ce, ok := err.(cliError); dirty || !ok || ce.code != tc.code || ce.exit != tc.exit {
			t.Fatalf("%s: dirty=%v err=%v", tc.args, dirty, err)
		}
	}
}

func TestFilterDeletePreviewRetainsFilter(t *testing.T) {
	leaf := newLeafCommand([]string{"filter", "delete", "--filter-id", "f"})
	if err := leaf.validateArguments(); err != nil {
		t.Fatal(err)
	}
	f := model.Filter{ID: "f", Name: "keep"}
	st := &model.State{Filters: map[string]model.Filter{"f": f}}
	data, dirty, err := leaf.route().filter(globalOptions{dryRun: true}, st)
	if err != nil || !dirty || data != (filterDeleteResponse{Deleted: true, FilterID: "f"}) || st.Filters["f"] != f {
		t.Fatalf("preview: data=%v dirty=%v filters=%v err=%v", data, dirty, st.Filters, err)
	}
}
