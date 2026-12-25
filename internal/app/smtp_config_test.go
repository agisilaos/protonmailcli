package app

import (
	"encoding/json"
	"io"
	"net"
	"os"
	"strings"
	"testing"

	"protonmailcli/internal/config"
)

func TestBridgeSMTPModeFromConfig(t *testing.T) {
	for _, tc := range []struct {
		toml          string
		implicit, bad bool
	}{
		{"", false, false},
		{"tls = true", false, false},
		{"tls = false", false, false},
		{"smtp_implicit_tls = false", false, false},
		{"smtp_implicit_tls = true", true, false},
		{"smtp_implicit_tls = \"true\"", false, true},
	} {
		path := t.TempDir() + "/config.toml"
		if err := os.WriteFile(path, []byte("[bridge]\nsmtp_port = 1025\n"+tc.toml+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := config.Load(path)
		if (err != nil) != tc.bad {
			t.Fatalf("%v %v", tc, err)
		}
		if tc.bad {
			continue
		}
		smtp := bridgeSMTPConfig(cfg, "fake", "fake", nil)
		if smtp.ImplicitTLS != tc.implicit || smtp.Port != 1025 {
			t.Fatal(tc)
		}
	}
}

func enableImplicitSMTP(t *testing.T, args []string) {
	t.Helper()
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	cfg.Bridge.SMTPImplicitTLS = true
	if err := config.Save(args[2], cfg); err != nil {
		t.Fatal(err)
	}
}

func TestImplicitSMTPPendingRecovery(t *testing.T) {
	for _, mode := range []string{"single", "batch", "item", "follow-up"} {
		t.Run(mode, func(t *testing.T) {
			args, input, _ := sendRecoveryArgs(t, mode)
			enableImplicitSMTP(t, args)
			sent := captureWorkflowSMTPWithCompletion(t, args, false)
			for attempt := 1; attempt <= 2; attempt++ {
				code, out := runWorkflow(t, args, input)
				if code != 4 || len(sent()) != 1 || !strings.Contains(out, "uncertain") || !strings.Contains(out, `"retryable":false`) {
					t.Fatalf("attempt %d, exit %d, deliveries %d: %s", attempt, code, len(sent()), out)
				}
			}
		})
	}
}

func TestDoctorVerifiedTransports(t *testing.T) {
	for _, mode := range []string{"implicit", "starttls"} {
		t.Run(mode, func(t *testing.T) {
			server := &workflowServer{}
			args := imapCommandArgs(t, newWorkflowServer(t, server))
			if mode == "implicit" {
				enableImplicitSMTP(t, args)
			}
			sent := captureWorkflowSMTP(t, args)
			code, out := runWorkflow(t, append(args, "doctor"), "")
			commands, _ := server.snapshot()
			if code != 0 || !strings.Contains(out, `"mode":"`+mode+`"`) || strings.Count(out, `"version":"TLS`) != 2 || len(commands) != 1 || !strings.HasSuffix(commands[0], " STARTTLS") || len(sent()) != 0 {
				t.Fatalf("exit %d, commands %v, deliveries %d: %s", code, commands, len(sent()), out)
			}
		})
	}
}

func TestDoctorTLSFailureWithReachablePorts(t *testing.T) {
	args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{}))
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	cfg.Bridge.SMTPPort = listener.Addr().(*net.TCPAddr).Port
	cfg.Bridge.SMTPImplicitTLS = true
	if err := config.Save(args[2], cfg); err != nil {
		t.Fatal(err)
	}
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		// A greeting-first peer cannot complete implicit TLS.
		_, _ = io.WriteString(conn, "220 untrusted-banner.example.invalid\r\n")
	}()
	code, out := runWorkflow(t, append(args, "doctor"), "")
	if code != 4 || !strings.Contains(out, "bridge_unreachable") || !strings.Contains(out, "smtp_implicit_tls") || strings.Contains(out, "untrusted-banner") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestDoctorLocalTrustFailurePrecedesConnectivity(t *testing.T) {
	for _, tc := range []struct {
		name      string
		reachable bool
	}{{"missing", false}, {"malformed", true}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PMAIL_SMTP_PASSWORD", "fixture")
			dir := t.TempDir()
			cfg := config.Default()
			cfg.Bridge.Username = "fixture@example.invalid"
			cfg.Bridge.TLSCertFile = dir + "/trust.pem"
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			port := listener.Addr().(*net.TCPAddr).Port
			cfg.Bridge.SMTPPort = port
			cfg.Bridge.IMAPPort = port
			if tc.reachable {
				if err := os.WriteFile(cfg.Bridge.TLSCertFile, []byte("malformed"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				listener.Close()
			}
			path := dir + "/config.toml"
			if err := config.Save(path, cfg); err != nil {
				t.Fatal(err)
			}
			code, out := runWorkflow(t, []string{"--json", "--config", path, "--state", dir + "/state.json", "doctor"}, "")
			var result struct {
				Data struct {
					Summary struct{ Config bool }
					Doctor  struct {
						Config struct {
							OK               bool
							TLSCertFileError string
						}
					}
					Checks []struct{ OK bool }
				}
			}
			if err := json.Unmarshal([]byte(out), &result); err != nil {
				t.Fatal(err)
			}
			d := result.Data
			if code != 3 || !strings.Contains(out, "doctor_prereq_failed") || !strings.Contains(out, `"retryable":false`) || d.Summary.Config || d.Doctor.Config.OK || d.Doctor.Config.TLSCertFileError == "" || len(d.Checks) != 2 || d.Checks[0].OK != tc.reachable || d.Checks[1].OK != tc.reachable {
				t.Fatalf("exit %d: %s", code, out)
			}
		})
	}
}
