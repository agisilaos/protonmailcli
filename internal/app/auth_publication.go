package app

import (
	"errors"
	"io"
	"path/filepath"
	"reflect"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

// Authentication holds credential and configuration locks through the final
// checks and save. The state writer outlives both, including on failure.
type authPublication struct {
	writer   *store.Writer
	selected model.State
	locks    []io.Closer
	outcome  string
	check    func() error
}

func (p *authPublication) releaseAfterSave(lock io.Closer) {
	if p == nil {
		lock.Close()
		return
	}
	p.locks = append(p.locks, lock)
}

func (p *authPublication) record(outcome string, check func() error) {
	if p != nil {
		p.outcome, p.check = outcome, check
	}
}

func (p *authPublication) close() {
	for _, lock := range p.locks {
		lock.Close()
	}
}

func (a App) dispatchAuth(route commandRoute, s *stateSession) (any, error) {
	g, cfg := s.options, s.config
	keychain := cfg.Bridge.CredentialStore == "keychain" || route.action == "migrate"
	if keychain && s.writeErr != nil {
		return nil, s.writeErr
	}
	p := &authPublication{writer: s.writer, selected: s.state}
	defer p.close()
	g.publication = p

	fileAuth := !keychain && !g.dryRun && (route.action == "login" || route.action == "logout")
	var path string
	var snapshot configurationSnapshot
	if fileAuth {
		var err error
		path, err = filepath.EvalSymlinks(config.Expand(g.config))
		if err != nil {
			return nil, configurationChanged()
		}
		snapshot, err = readConfigurationSnapshot(path)
		if err != nil {
			return nil, configurationChanged()
		}
	}

	data, changed, err := a.dispatch(route, g, cfg, &s.state)
	if err != nil || !changed || g.dryRun {
		return data, err
	}
	if fileAuth {
		if err := p.checkFileAuth(s, path, snapshot); err != nil {
			return nil, err
		}
	}
	if err := p.save(s); err != nil {
		return nil, authStateFailure(err, p.outcome)
	}
	return data, nil
}

func (p *authPublication) checkFileAuth(s *stateSession, path string, snapshot configurationSnapshot) error {
	lock, err := configurationWriter(path, true)
	if err != nil {
		return err
	}
	if lock != nil {
		p.releaseAfterSave(lock)
	}
	if setupPathsOverlap(path, s.options.statePath) {
		return configurationChanged()
	}
	if err := checkBridgeConfig(path, s.config.Bridge); err != nil {
		return err
	}
	return snapshot.checkFileAuth(s.options.config, path, lock)
}

func (p *authPublication) save(s *stateSession) error {
	if err := p.checkSelection(); err != nil {
		return err
	}
	if p.check != nil {
		if err := p.check(); err != nil {
			return err
		}
	}
	return s.save()
}

func authStateChanged() error {
	return cliError{exit: 6, code: "state_changed", msg: "account state changed during authentication", hint: "Check the selected account and retry."}
}

func (p *authPublication) checkSelection() error {
	if p == nil || p.writer == nil {
		return nil
	}
	if !p.writer.Valid() {
		return authStateChanged()
	}
	current, err := p.writer.Load()
	if err != nil || !reflect.DeepEqual(current, p.selected) {
		return authStateChanged()
	}
	return nil
}

func authStateFailure(err error, outcome string) error {
	var failure cliError
	if outcome == "" || !errors.As(err, &failure) {
		return err
	}
	failure.msg = outcome + ". " + failure.msg
	if failure.code != "state_save_failed" || failure.hint == "" {
		failure.hint = "Local session state was not saved. Check the selected account and auth status before retrying."
	}
	return failure
}
