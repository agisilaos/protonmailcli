package app

import (
	"os"
	"strings"
	"time"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func (a App) cmdDoctor(cfg config.Config, st *model.State) (any, bool, error) {
	timeout := 3 * time.Second
	certFile := config.Expand(cfg.Bridge.TLSCertFile)
	checks, handshakes, certErr := bridge.CheckTransports(cfg.Bridge.Host, cfg.Bridge.SMTPPort, cfg.Bridge.IMAPPort, timeout, certFile, cfg.Bridge.SMTPImplicitTLS)
	bridgeOK := handshakes[0].OK && handshakes[1].OK
	authDetails, authOK := a.doctorAuthPrereqs(cfg, st)
	configDetails, configOK := doctorConfigPrereqs(cfg)
	if certErr != nil {
		configOK = false
		configDetails["ok"] = false
		configDetails["tlsCertFileError"] = certErr.Error()
	}
	ok := bridgeOK && authOK && configOK
	data := map[string]any{
		"ok":     ok,
		"checks": checks, // backwards-compatible top-level key
		"summary": map[string]any{
			"bridge":      bridgeOK,
			"authPrereqs": authOK,
			"config":      configOK,
		},
		"doctor": map[string]any{
			"bridge": map[string]any{"ok": bridgeOK, "checks": checks, "tls": handshakes},
			"auth":   authDetails,
			"config": configDetails,
		},
	}
	if !configOK || !authOK {
		var hint string
		switch {
		case certErr != nil:
			hint = "Check bridge.tls_cert_file and retry doctor"
		case !configOK:
			hint = "Check bridge.host, bridge.imap_port and bridge.smtp_port in the configuration file."
		case cfg.Bridge.CredentialStore == "keychain":
			hint = "Check auth status and use auth login for the selected Bridge account."
		case authDetails["usernameConfigured"] == false:
			hint = "Set the Bridge username. Run protonmailcli auth login --help for options."
		case authDetails["passwordFileConfigured"] == true:
			hint = "Check that the Bridge password file is readable, nonempty and no larger than 64 KiB."
		default:
			hint = "Provide a Bridge password file with auth login --password-file or set PMAIL_SMTP_PASSWORD."
		}
		return data, false, cliError{
			exit: 3,
			code: "doctor_prereq_failed",
			msg:  "one or more doctor prerequisites are not satisfied",
			hint: hint,
		}
	}
	if !bridgeOK && checks[0].OK && checks[1].OK {
		return data, false, cliError{exit: 4, code: "bridge_unreachable", msg: "Bridge TLS negotiation failed", hint: "Inspect doctor.bridge.tls for certificate and transport settings"}
	}
	if !bridgeOK {
		return data, false, cliError{exit: 4, code: "bridge_unreachable", msg: "one or more bridge endpoints are unreachable", hint: "Check Proton Mail Bridge is running and ports match setup"}
	}
	return data, false, nil
}

func doctorConfigPrereqs(cfg config.Config) (map[string]any, bool) {
	missing := []string{}
	if strings.TrimSpace(cfg.Bridge.Host) == "" {
		missing = append(missing, "bridge.host")
	}
	if cfg.Bridge.IMAPPort <= 0 {
		missing = append(missing, "bridge.imap_port")
	}
	if cfg.Bridge.SMTPPort <= 0 {
		missing = append(missing, "bridge.smtp_port")
	}
	return map[string]any{
		"ok":      len(missing) == 0,
		"missing": missing,
	}, len(missing) == 0
}

func (a App) doctorAuthPrereqs(cfg config.Config, st *model.State) (map[string]any, bool) {
	username := effectiveBridgeUsername(cfg, st)
	if cfg.Bridge.CredentialStore == "keychain" {
		status := a.keychainStatus(cfg, username)
		ok := status.Status == "available"
		return map[string]any{"ok": ok, "usernameConfigured": username != "", "credentialStore": "keychain", "status": status.Status}, ok
	}
	passwordFromEnv := strings.TrimSpace(os.Getenv("PMAIL_SMTP_PASSWORD")) != ""
	passwordFile := firstNonEmpty(st.Auth.PasswordFile, cfg.Bridge.PasswordFile)
	passwordFileReadable := false
	if strings.TrimSpace(passwordFile) != "" {
		_, err := readPasswordFile(passwordFile)
		passwordFileReadable = err == nil
	}
	ok := strings.TrimSpace(username) != "" && (passwordFromEnv || passwordFileReadable)
	return map[string]any{
		"ok":                     ok,
		"usernameConfigured":     strings.TrimSpace(username) != "",
		"passwordFromEnv":        passwordFromEnv,
		"passwordFileConfigured": strings.TrimSpace(passwordFile) != "",
		"passwordFileReadable":   passwordFileReadable,
	}, ok
}
