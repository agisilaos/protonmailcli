package config

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

type Config struct {
	AllowKeychainUI bool // Runtime permission, never serialized.
	Profile         string
	Output          string
	Timeout         string
	Bridge          Bridge
	Safety          Safety
}

type Bridge struct {
	CredentialStore string `toml:"credential_store,omitempty"`
	Host            string `toml:"host"`
	IMAPPort        int    `toml:"imap_port"`
	SMTPPort        int    `toml:"smtp_port"`
	SMTPImplicitTLS bool   `toml:"smtp_implicit_tls,omitempty"`
	TLS             bool   `toml:"tls"`
	Username        string `toml:"username"`
	PasswordFile    string `toml:"password_file"`
	TLSCertFile     string `toml:"tls_cert_file"`
}

type Safety struct {
	RequireConfirmSendNonTTY bool `toml:"require_confirm_send_non_tty"`
	AllowForceSend           bool `toml:"allow_force_send"`
}

type fileDefaults struct {
	Profile string `toml:"profile"`
	Output  string `toml:"output"`
	Timeout string `toml:"timeout"`
}

type configFile struct {
	Defaults fileDefaults `toml:"defaults"`
	Bridge   Bridge       `toml:"bridge"`
	Safety   Safety       `toml:"safety"`
}

func asFile(cfg Config) configFile {
	return configFile{Defaults: fileDefaults{cfg.Profile, cfg.Output, cfg.Timeout}, Bridge: cfg.Bridge, Safety: cfg.Safety}
}

func Default() Config {
	return Config{
		Profile: "default",
		Output:  "human",
		Timeout: "30s",
		Bridge:  Bridge{Host: "127.0.0.1", IMAPPort: 1143, SMTPPort: 1025, TLS: true},
		Safety:  Safety{RequireConfirmSendNonTTY: true, AllowForceSend: true},
	}
}

func Expand(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func DefaultConfigPath() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "protonmailcli", "config.toml")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "protonmailcli", "config.toml")
}

func DefaultStatePath() string {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "protonmailcli", "state.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "protonmailcli", "state.json")
}

func Load(path string) (Config, error) {
	cfg := Default()
	path = Expand(path)
	file, err := os.Open(path)
	if err != nil {
		return cfg, err
	}
	defer file.Close()

	parsed := asFile(cfg)
	if err := toml.NewDecoder(file).Decode(&parsed); err != nil {
		return cfg, err
	}
	cfg = Config{Profile: parsed.Defaults.Profile, Output: parsed.Defaults.Output, Timeout: parsed.Defaults.Timeout, Bridge: parsed.Bridge, Safety: parsed.Safety}
	if v := cfg.Bridge.CredentialStore; v != "" && v != "file" && v != "keychain" {
		return cfg, fmt.Errorf("unknown Bridge credential store")
	}
	if profile := os.Getenv("PMAIL_PROFILE"); profile != "" {
		cfg.Profile = profile
	}
	if output := os.Getenv("PMAIL_OUTPUT"); output != "" {
		cfg.Output = output
	}
	if timeout := os.Getenv("PMAIL_TIMEOUT"); timeout != "" {
		cfg.Timeout = timeout
	}
	if cfg.Output != "" && cfg.Output != "human" && cfg.Output != "json" && cfg.Output != "plain" {
		return cfg, fmt.Errorf("invalid output %q: use human, json, or plain", cfg.Output)
	}
	if timeout, err := time.ParseDuration(cfg.Timeout); cfg.Timeout != "" && (err != nil || timeout <= 0) {
		return cfg, fmt.Errorf("invalid timeout %q: use a positive duration", cfg.Timeout)
	}
	return cfg, nil
}

func Save(path string, cfg Config) error {
	path = Expand(path)
	if parent, _ := filepath.Split(path); parent != "" {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return err
		}
	}
	return SaveChecked(path, cfg, nil)
}

func SaveChecked(path string, cfg Config, check func() error) error {
	parent, name := filepath.Split(path)
	if parent == "" {
		parent = "."
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		return err
	}
	defer root.Close()
	content, err := toml.Marshal(asFile(cfg))
	if err != nil {
		return err
	}
	return saveContent(root, name, content, nil, check)
}

func saveContent(root *os.Root, name string, content []byte, original os.FileInfo, check func() error) error {
	tmp := ".config-" + rand.Text()
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	initial, err := f.Stat()
	if err != nil {
		return err
	}
	defer func() {
		if current, err := root.Lstat(tmp); err == nil && os.SameFile(initial, current) {
			_ = root.Remove(tmp)
		}
	}()
	if _, err := f.Write(content); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if check != nil {
		if err := check(); err != nil {
			return err
		}
	}
	// Authorization may have blocked. Check the descriptor and its name
	// while the staged file is still private.
	info, err := f.Stat()
	if err != nil {
		return err
	}
	named, err := root.Lstat(tmp)
	if err != nil || !SameFileAccess(initial, info) || !SameFileAccess(info, named) || info.Size() != int64(len(content)) {
		return ErrChanged
	}
	staged, err := io.ReadAll(io.NewSectionReader(f, 0, info.Size()))
	if err != nil || !bytes.Equal(staged, content) {
		return ErrChanged
	}
	if original != nil {
		if err := preserveAccess(f, original); err != nil {
			return err
		}
		if err := f.Sync(); err != nil {
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	return root.Rename(tmp, name)
}

var ErrChanged = errors.New("configuration changed during migration")

func SameFileAccess(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Mode() == b.Mode() && sameOwner(a, b)
}

// EnableKeychain changes only credential settings, preserving custom keys and
// the stored defaults (which may differ from environment overrides).
func EnableKeychain(path string, expected Bridge) error {
	return EnableKeychainChecked(Expand(path), expected, nil)
}

func EnableKeychainChecked(path string, expected Bridge, check func() error) error {
	parent, name := filepath.Split(path)
	if parent == "" {
		parent = "."
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		return err
	}
	defer root.Close()
	if check != nil {
		if err := check(); err != nil {
			return err
		}
	}
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("use the regular configuration file path for migration")
	}
	raw, err := root.ReadFile(name)
	if err != nil {
		return err
	}
	parsed := asFile(Default())
	if err := toml.Unmarshal(raw, &parsed); err != nil || parsed.Bridge != expected {
		return fmt.Errorf("Bridge configuration changed during migration")
	}
	var doc map[string]any
	if err := toml.Unmarshal(raw, &doc); err != nil {
		return err
	}
	var b map[string]any
	for name, section := range doc {
		if !strings.EqualFold(name, "bridge") {
			continue
		}
		table, ok := section.(map[string]any)
		if !ok || b != nil {
			return fmt.Errorf("ambiguous Bridge configuration")
		}
		b = table
	}
	if b == nil {
		b = map[string]any{}
		doc["bridge"] = b
	}
	for name := range b {
		if strings.EqualFold(name, "password_file") || strings.EqualFold(name, "credential_store") {
			delete(b, name)
		}
	}
	b["credential_store"] = "keychain"
	content, err := toml.Marshal(doc)
	if err != nil {
		return err
	}
	expected.CredentialStore = "keychain"
	expected.PasswordFile = ""
	parsed.Bridge = expected
	verified := asFile(Default())
	if err := toml.Unmarshal(content, &verified); err != nil || verified != parsed {
		return fmt.Errorf("cannot verify migrated configuration")
	}
	return saveContent(root, name, content, info, func() error {
		if check != nil {
			if err := check(); err != nil {
				return err
			}
		}
		now, err := root.Lstat(name)
		if err != nil || !SameFileAccess(info, now) {
			return ErrChanged
		}
		current, err := root.ReadFile(name)
		if err != nil || !bytes.Equal(raw, current) {
			return ErrChanged
		}
		return nil
	})
}
