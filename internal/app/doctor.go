package app

import (
	"os"
	"strings"
	"time"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func cmdDoctor(cfg config.Config, st *model.State) (any, bool, error) {
	timeout := 3 * time.Second
	certFile := config.Expand(cfg.Bridge.TLSCertFile)
	checks, handshakes, certErr := bridge.CheckTransports(cfg.Bridge.Host, cfg.Bridge.SMTPPort, cfg.Bridge.IMAPPort, timeout, certFile, cfg.Bridge.SMTPImplicitTLS)
	bridgeOK := handshakes[0].OK && handshakes[1].OK
	authDetails, authOK := doctorAuthPrereqs(cfg, st)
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
		hint := "Run setup and auth login, then retry doctor"
		if certErr != nil {
			hint = "Check bridge.tls_cert_file and retry doctor"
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

func doctorAuthPrereqs(cfg config.Config, st *model.State) (map[string]any, bool) {
	username := effectiveBridgeUsername(cfg, st)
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
