package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

// encoding/json silently turns a null element in []string into an empty
// string. Those values have different meanings in a draft edit fixture.
type contractStrings []string

func (values *contractStrings) UnmarshalJSON(data []byte) error {
	var entries []*string
	if err := json.Unmarshal(data, &entries); err != nil {
		return err
	}
	if entries == nil {
		return fmt.Errorf("expected an array of strings")
	}
	parsed := make(contractStrings, len(entries))
	for i, value := range entries {
		if value == nil {
			return fmt.Errorf("expected a string at index %d", i)
		}
		parsed[i] = *value
	}
	*values = parsed
	return nil
}

type contractFixture struct {
	Name     string          `json:"name"`
	Argv     contractStrings `json:"argv"`
	Stdin    string          `json:"stdin,omitempty"`
	Expected struct {
		ExitCode          *int            `json:"exitCode"`
		StdoutJSON        map[string]any  `json:"stdoutJson"`
		StateUnchanged    bool            `json:"stateUnchanged"`
		StderrEmpty       bool            `json:"stderrEmpty"`
		StderrContains    contractStrings `json:"stderrContains"`
		StderrNotContains contractStrings `json:"stderrNotContains"`
	} `json:"expected"`
}

func (fx contractFixture) arguments(cfg, state string) ([]string, error) {
	args := append([]string{"--config", cfg, "--state", state}, fx.Argv...)
	// Use the CLI parser so literal flag-shaped values stay valid. A parse
	// error already stops the CLI before it can load either file.
	g, _, err := parseGlobal(args)
	if err == nil && (g.config != cfg || g.statePath != state) {
		return nil, fmt.Errorf("contract cannot override the temporary config or state path")
	}
	return args, nil
}

func TestContractPaths(t *testing.T) {
	for _, argv := range [][]string{{"--json", "--state", "", "draft", "list"}, {"--config", "outside", "draft", "list"}} {
		fx := contractFixture{Argv: argv}
		if _, err := fx.arguments("config", "state"); err == nil {
			t.Errorf("accepted path override %q", argv)
		}
	}
	for _, argv := range [][]string{{"draft", "create", "--body", "--state"}, {"--profile", "--config", "draft", "list"}} {
		fx := contractFixture{Argv: argv}
		if _, err := fx.arguments("config", "state"); err != nil {
			t.Errorf("rejected literal value %q: %v", argv, err)
		}
	}
}

func TestContractFixtures(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	_, here, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(here), "..", ".."))
	files, err := filepath.Glob(filepath.Join(root, "tests", "contracts", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no contract fixtures found")
	}

	for _, f := range files {
		f := f
		t.Run(filepath.Base(f), func(t *testing.T) {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			fx, err := readContract(filepath.Base(f), b)
			if err != nil {
				t.Fatal(err)
			}

			tmp := t.TempDir()
			cfg := filepath.Join(tmp, "config.toml")
			statePath := filepath.Join(tmp, "state.json")

			setupExit := Run([]string{"--json", "--config", cfg, "--state", statePath, "setup", "--non-interactive", "--username", "agent@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{})
			if setupExit != 0 {
				t.Fatalf("setup failed: %d", setupExit)
			}
			seedContractState(t, statePath)

			before, err := os.ReadFile(statePath)
			if err != nil {
				t.Fatal(err)
			}
			args, err := fx.arguments(cfg, statePath)
			if err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			exit := Run(args, strings.NewReader(fx.Stdin), &stdout, &stderr)
			if exit != *fx.Expected.ExitCode {
				t.Fatalf("exit mismatch: got=%d want=%d stdout=%s stderr=%s", exit, *fx.Expected.ExitCode, &stdout, &stderr)
			}
			if fx.Expected.StateUnchanged {
				after, err := os.ReadFile(statePath)
				if err != nil || !bytes.Equal(before, after) {
					t.Fatalf("expected unchanged state, read error: %v", err)
				}
			}
			if fx.Expected.StderrEmpty && stderr.Len() != 0 {
				t.Fatalf("unexpected stderr: %s", &stderr)
			}
			if !json.Valid(stdout.Bytes()) {
				t.Fatalf("expected one JSON document: %s", &stdout)
			}
			dec := json.NewDecoder(bytes.NewReader(stdout.Bytes()))
			dec.UseNumber()
			var got any
			if err := dec.Decode(&got); err != nil {
				t.Fatal(err)
			}
			if ok, path, reason := subsetMatch(fx.Expected.StdoutJSON, got, "$"); !ok {
				t.Fatalf("stdout json mismatch at %s: %s\nstdout=%s", path, reason, &stdout)
			}

			for _, s := range fx.Expected.StderrContains {
				if !strings.Contains(stderr.String(), s) {
					t.Fatalf("stderr missing %q. stderr=%s", s, stderr.String())
				}
			}
			for _, s := range fx.Expected.StderrNotContains {
				if strings.Contains(stderr.String(), s) {
					t.Fatalf("stderr contains forbidden %q. stderr=%s", s, stderr.String())
				}
			}
		})
	}
}

func seedContractState(t *testing.T, statePath string) {
	t.Helper()
	now := time.Now().UTC()
	st := model.State{
		Drafts: map[string]model.Draft{
			"d_123": {
				ID:        "d_123",
				To:        []string{"a@example.com"},
				Subject:   "fixture",
				Body:      "fixture body",
				CreatedAt: now,
				UpdatedAt: now,
			},
		},
		Messages: map[string]model.Message{
			"m_123": {
				ID:      "m_123",
				From:    "sender@example.com",
				To:      []string{"a@example.com"},
				Subject: "fixture msg",
				Body:    "fixture",
				SentAt:  now,
			},
		},
		Tags:    map[string]string{},
		Filters: map[string]model.Filter{},
	}
	if err := store.New(statePath).Save(st); err != nil {
		t.Fatal(err)
	}
}

func readContract(name string, data []byte) (contractFixture, error) {
	var fx contractFixture
	if !json.Valid(data) {
		return fx, fmt.Errorf("expected a single JSON document")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(&fx); err != nil {
		return fx, err
	}
	if fx.Name == "" || fx.Name+".json" != name {
		return fx, fmt.Errorf("fixture name %q does not match %s", fx.Name, name)
	}
	if len(fx.Argv) == 0 || fx.Expected.ExitCode == nil || len(fx.Expected.StdoutJSON) == 0 {
		return fx, fmt.Errorf("require argv, expected.exitCode and nonempty expected.stdoutJson")
	}
	return fx, nil
}

func TestReadContract(t *testing.T) {
	const valid = `{"name":"sample","argv":["--json","draft","list"],"expected":{"exitCode":0,"stdoutJson":{"id":9007199254740993}}}`
	fx, err := readContract("sample.json", []byte(valid))
	if err != nil || fx.Expected.StdoutJSON["id"] != json.Number("9007199254740993") {
		t.Fatalf("number lost: %v %v", fx, err)
	}
	for _, bad := range []string{
		strings.Replace(valid, `"list"`, "null", 1),
		strings.Replace(valid, "sample", "other", 1),
		strings.Replace(valid, "exitCode", "exitCodes", 1),
		strings.Replace(valid, `"exitCode":0,`, "", 1),
		strings.Replace(valid, `"id":9007199254740993`, "", 1),
		strings.Replace(valid, `"expected"`, `"typo":1,"expected"`, 1),
		valid + valid,
	} {
		if _, err := readContract("sample.json", []byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func subsetMatch(expected, got any, path string) (bool, string, string) {
	switch e := expected.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return false, path, "type mismatch, expected object"
		}
		for k, ev := range e {
			gv, exists := g[k]
			if !exists {
				return false, path + "." + k, "missing key"
			}
			if ok, p, reason := subsetMatch(ev, gv, path+"."+k); !ok {
				return false, p, reason
			}
		}
		return true, "", ""
	case []any:
		g, ok := got.([]any)
		if !ok {
			return false, path, "type mismatch, expected array"
		}
		if len(e) != len(g) {
			return false, path, fmt.Sprintf("expected %d rows, got %d", len(e), len(g))
		}
		for i := range e {
			if ok, p, reason := subsetMatch(e[i], g[i], fmt.Sprintf("%s[%d]", path, i)); !ok {
				return false, p, reason
			}
		}
		return true, "", ""
	default:
		if expected != got {
			return false, path, "value mismatch"
		}
		return true, "", ""
	}
}

func TestContractArrayMismatch(t *testing.T) {
	if ok, _, _ := subsetMatch([]any{"one"}, []any{"one", "two"}, "$.rows"); ok {
		t.Error("extra result went unnoticed")
	}
	if _, path, _ := subsetMatch([]any{"one"}, []any{"two"}, "$.rows"); path != "$.rows[0]" {
		t.Errorf("missing index in %s", path)
	}
}
