package app

import (
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"protonmailcli/internal/config"
)

type imapTestEndpoint struct {
	port        int
	certificate []byte
}

func imapCommandArgs(t *testing.T, endpoint imapTestEndpoint) []string {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	t.Setenv("PMAIL_SMTP_PASSWORD", "synthetic-only")
	root := t.TempDir()
	cfg := config.Default()
	cfg.Timeout = "2s"
	cfg.Bridge.Host = "127.0.0.1"
	cfg.Bridge.Username = "synthetic@example.invalid"
	cfg.Bridge.TLSCertFile = filepath.Join(root, "trusted-fixture.pem")
	configureIMAPTestEndpoint(t, &cfg, endpoint)
	p := filepath.Join(root, "config.toml")
	if err := config.Save(p, cfg); err != nil {
		t.Fatal(err)
	}
	return []string{"--json", "--config", p, "--state", filepath.Join(root, "state.json")}
}

func configureIMAPTestEndpoint(t *testing.T, cfg *config.Config, endpoint imapTestEndpoint) {
	t.Helper()
	cfg.Bridge.IMAPPort = endpoint.port
	if err := os.WriteFile(cfg.Bridge.TLSCertFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: endpoint.certificate}), 0600); err != nil {
		t.Fatal(err)
	}
}
