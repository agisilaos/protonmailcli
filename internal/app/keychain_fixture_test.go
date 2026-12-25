package app

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"protonmailcli/internal/keychain"
)

type memoryVault struct {
	items                            map[keychain.Item]string
	denied, corrupt, ui, unsupported bool
	reads, writes, deletes           int
}

func (*memoryVault) Lock(keychain.Item) (io.Closer, error) {
	return io.NopCloser(strings.NewReader("")), nil
}

func (v *memoryVault) Replace(i keychain.Item, password string, ui bool) error {
	if _, ok := v.items[i]; !ok {
		return keychain.ErrMissing
	}
	return v.Save(i, password, ui)
}

func (v *memoryVault) Supported() bool { return !v.unsupported }

func (v *memoryVault) Read(i keychain.Item, ui bool) (string, error) {
	v.ui = v.ui || ui
	v.reads++
	if v.denied {
		return "", keychain.ErrAccess
	}
	s, ok := v.items[i]
	if !ok {
		return "", keychain.ErrMissing
	}
	if v.corrupt {
		return "wrong", nil
	}
	return s, nil
}

func (v *memoryVault) Add(i keychain.Item, s string, ui bool) error {
	if _, ok := v.items[i]; ok {
		return keychain.ErrExists
	}
	return v.Save(i, s, ui)
}

func (v *memoryVault) Save(i keychain.Item, s string, ui bool) error {
	v.ui = v.ui || ui
	v.writes++
	v.items[i] = s
	return nil
}

func (v *memoryVault) Delete(i keychain.Item, ui bool) error {
	v.ui = v.ui || ui
	v.deletes++
	if v.denied {
		return keychain.ErrAccess
	}
	delete(v.items, i)
	return nil
}

func newKeychainApp(t *testing.T) (App, *memoryVault) {
	t.Helper()
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	v := &memoryVault{items: map[keychain.Item]string{}}
	return App{vault: v}, v
}

func fileAuthApp(t *testing.T) App {
	t.Helper()
	v := &memoryVault{items: map[keychain.Item]string{}}
	t.Cleanup(func() {
		if v.reads != 0 || v.writes != 0 || v.deletes != 0 {
			t.Error("file authentication accessed Keychain")
		}
	})
	return App{vault: v}
}

func (a App) runAuthFixture(t *testing.T, prefix []string, want int, args ...string) string {
	t.Helper()
	var out, diag bytes.Buffer
	code := a.runCLI(append(append([]string{}, prefix...), args...), strings.NewReader(""), &out, &diag)
	if code != want || strings.Contains(out.String()+diag.String(), "fixture-password") {
		t.Fatalf("unexpected result for %q: exit %d %s %s", args, code, &out, &diag)
	}
	return out.String()
}

type editDuringSetup struct {
	*strings.Reader
	edit func()
}

func (r *editDuringSetup) Read(p []byte) (int, error) {
	if r.edit != nil {
		r.edit()
		r.edit = nil
	}
	return r.Reader.Read(p)
}

type editCloser func()

func (edit editCloser) Close() error { edit(); return nil }
