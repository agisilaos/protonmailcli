//go:build !unix

package store

import (
	"io"
	"path/filepath"
)

func prepareStatePath(path string) (string, error) {
	// Preserve the platform's existing path and Windows handle/alias rules.
	if err := makeStateDirectory(filepath.Dir(path)); err != nil {
		return "", err
	}
	return path, nil
}

func lockConfiguration(path string) (io.Closer, error) {
	return lockWriter(path + ".credentials")
}

func (l *ConfigurationLock) PublishPrivate(publish func() error) error { return publish() }
