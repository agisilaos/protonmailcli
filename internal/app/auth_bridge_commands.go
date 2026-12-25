package app

import (
	"bufio"
	"fmt"
	"strings"
	"time"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func (a App) cmdAuth(action string, args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	if action == "migrate" {
		return migrateCredentials(args, g, cfg, st)
	}
	if cfg.Bridge.CredentialStore == "keychain" {
		return keychainAuth(action, args, g, cfg, st)
	}
	switch action {
	case "status":
		return authStatusResponse{
			LoggedIn:     st.Auth.LoggedIn,
			Username:     coalesce(st.Auth.Username, cfg.Bridge.Username),
			PasswordFile: coalesce(st.Auth.PasswordFile, cfg.Bridge.PasswordFile),
		}, false, nil
	case "login":
		fs, opts := newAuthLoginFlags()
		if err := fs.Parse(args); err != nil {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
		}
		user := opts.username
		passFile := opts.passwordFile
		if user == "" {
			user = cfg.Bridge.Username
		}
		if passFile == "" {
			passFile = cfg.Bridge.PasswordFile
		}
		if user == "" || passFile == "" {
			if g.noInput || !a.stdinIsTTY() {
				return nil, false, cliError{exit: 2, code: "validation_error", msg: "--username and --password-file are required in non-interactive mode"}
			}
			r := bufio.NewReader(a.Stdin)
			prompts := &commandOutput{writer: a.Stderr}
			if user == "" {
				if _, err := fmt.Fprint(prompts, "Bridge username/email: "); err != nil {
					return nil, false, fmt.Errorf("write auth prompt: %w", err)
				}
				v, _ := r.ReadString('\n')
				user = strings.TrimSpace(v)
			}
			if passFile == "" {
				if _, err := fmt.Fprint(prompts, "Bridge password file path: "); err != nil {
					return nil, false, fmt.Errorf("write auth prompt: %w", err)
				}
				v, _ := r.ReadString('\n')
				passFile = strings.TrimSpace(v)
			}
		}
		if user == "" || passFile == "" {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "username and password-file are required"}
		}
		if _, err := readPasswordFile(passFile); err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "invalid password-file: " + err.Error()}
		}
		now := time.Now().UTC()
		st.Auth = model.AuthState{LoggedIn: true, Username: user, PasswordFile: passFile, LastLoginAt: &now}
		return authLoginResponse{LoggedIn: true, Username: user}, true, nil
	case "logout":
		st.Auth.LoggedIn = false
		now := time.Now().UTC()
		st.Auth.LastLogoutAt = &now
		return authLoginResponse{LoggedIn: false}, true, nil
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown auth action: " + action}
	}
}

func cmdBridge(action string, args []string, cfg config.Config, st *model.State) (any, bool, error) {
	if action != "account" {
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "bridge supports account"}
	}
	if len(args) == 0 {
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "bridge account action required (list|use)"}
	}
	switch args[0] {
	case "list":
		active := strings.TrimSpace(st.Bridge.ActiveUsername)
		if cfg.Bridge.CredentialStore == "keychain" {
			active = effectiveBridgeUsername(cfg, st)
		}
		seen := map[string]struct{}{}
		out := []bridgeAccountItem{}
		users := []string{cfg.Bridge.Username, st.Auth.Username, st.Bridge.ActiveUsername}
		if cfg.Bridge.CredentialStore == "keychain" {
			users = append(users, st.Bridge.KeychainUsernames...)
		}
		for _, u := range users {
			if cfg.Bridge.CredentialStore != "keychain" {
				u = strings.TrimSpace(u)
			}
			if strings.TrimSpace(u) == "" {
				continue
			}
			if _, ok := seen[u]; ok {
				continue
			}
			seen[u] = struct{}{}
			out = append(out, bridgeAccountItem{
				Username: u,
				Active:   active == u,
			})
		}
		return bridgeAccountListResponse{
			Accounts: out,
			Count:    len(out),
			Active:   active,
		}, false, nil
	case "use":
		fs, opts := newBridgeAccountUseFlags()
		if err := fs.Parse(args[1:]); err != nil {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
		}
		u := opts.username
		if cfg.Bridge.CredentialStore != "keychain" {
			u = strings.TrimSpace(u)
		}
		if strings.TrimSpace(u) == "" {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "--username is required"}
		}
		st.Bridge.ActiveUsername = u
		resp := bridgeAccountUseResponse{Changed: true}
		resp.Active.Username = u
		return resp, true, nil
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "bridge account supports list|use"}
	}
}
