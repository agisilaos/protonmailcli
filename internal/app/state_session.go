package app

import (
	"errors"
	"path/filepath"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

// A command keeps the same state address even when a receipt handler
// defers loading until it knows the operation and keys.
type stateSession struct {
	store              *store.Store
	writer             *store.Writer
	state              model.State
	options            globalOptions
	config             config.Config
	writeErr           error
	checkpointOverride func(model.State) error
}

func (g globalOptions) stateOverlapsConfig() bool {
	resolved, err := filepath.EvalSymlinks(config.Expand(g.config))
	return setupPathsOverlap(g.config, g.statePath) || (err == nil && setupPathsOverlap(resolved, g.statePath))
}

func (a App) dispatchWithState(route commandRoute, g globalOptions, cfg config.Config) (any, error) {
	access := route.stateAccess()
	if (route.resource == "auth" || access != readState && !g.dryRun) && g.stateOverlapsConfig() {
		return nil, authUsage("use separate paths for configuration, state and their locks")
	}
	s := stateSession{
		store:              store.New(g.statePath),
		options:            g,
		config:             cfg,
		checkpointOverride: a.checkpoint,
	}
	defer s.close()
	a.loadState = s.load
	a.stateWriteError = func() error { return s.writeErr }
	a.checkpoint = s.checkpoint

	if access != handlerLoadsState {
		if err := s.load(access == writeState, ""); err != nil {
			return nil, err
		}
	}
	if route.resource == "auth" {
		return a.dispatchAuth(route, &s)
	}
	data, changed, err := a.dispatch(route, g, cfg, &s.state)
	if err != nil || !changed || g.dryRun {
		return data, err
	}
	if err := s.save(); err != nil {
		return nil, err
	}
	return data, nil
}

func (s *stateSession) close() {
	if s.writer != nil {
		s.writer.Close()
	}
}

func (s *stateSession) load(write bool, operation string, keys ...string) error {
	if write && !s.options.dryRun {
		if err := s.acquireWriter(); err != nil {
			return err
		}
	}
	saved, err := s.store.Load()
	if err != nil {
		if s.writeErr != nil {
			return s.writeErr
		}
		return cliError{exit: 1, code: "state_error", msg: err.Error()}
	}
	s.state = saved
	if err := s.options.checkExpectedAccount(s.config, &s.state); err != nil {
		return err
	}
	if s.writeErr != nil {
		for _, key := range keys {
			if err := pendingIdempotencyError(&s.state, key, operation); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *stateSession) acquireWriter() error {
	writer, err := s.store.LockWriter()
	if errors.Is(err, store.ErrBusy) {
		return cliError{exit: 6, code: "state_busy", msg: err.Error(), hint: "Retry when the other command finishes"}
	}
	if err != nil {
		s.writeErr = cliError{exit: 1, code: "state_error", msg: err.Error()}
		// A readable snapshot can still validate input or recover receipts.
		// Keep the original write error for fresh operations and checkpoints.
		if store.IsWritePermissionError(err) {
			return nil
		}
		return s.writeErr
	}
	s.writer = writer
	if s.options.stateOverlapsConfig() {
		return configurationChanged()
	}
	s.store = writer.Store
	return nil
}

func (s *stateSession) checkpoint(saved model.State) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	if s.checkpointOverride != nil {
		return s.checkpointOverride(saved)
	}
	return s.store.Save(saved)
}

func (s *stateSession) save() error {
	if s.writeErr != nil {
		return s.writeErr
	}
	return stateSaveError(s.store.Save(s.state))
}

func stateSaveError(err error) error {
	if err == nil {
		return nil
	}
	failure := cliError{exit: 1, code: "state_save_failed", msg: err.Error()}
	if errors.Is(err, store.ErrCheckpointUncertain) {
		failure.hint = "Local session state was published but durability is uncertain. Inspect the current state and auth status before retrying."
	}
	return failure
}
