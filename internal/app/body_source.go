package app

import (
	"fmt"
	"io"
	"os"
	"strings"
)

type bodyFile interface {
	io.ReadCloser
	Stat() (os.FileInfo, error)
}

var openBodyFileFn = func(path string) (bodyFile, error) {
	return os.Open(path)
}

func readOpenedBodyFile(path string) (string, bool, error) {
	source, err := openBodyFileFn(path)
	if err != nil {
		return "", false, err
	}
	defer source.Close()
	info, statErr := source.Stat()
	regular := statErr == nil && info.Mode().IsRegular()
	data, err := io.ReadAll(source)
	return string(data), regular, err
}

func loadBody(stdin io.Reader, body, bodyFile string, stdinBody bool) (string, error) {
	if stdinBody {
		if strings.TrimSpace(body) != "" || strings.TrimSpace(bodyFile) != "" {
			return "", fmt.Errorf("provide only one of --body, --body-file, or --stdin")
		}
		b, err := io.ReadAll(stdin)
		return string(b), err
	}
	if body != "" && bodyFile != "" {
		return "", fmt.Errorf("provide only one of --body, --body-file, or --stdin")
	}
	if body != "" {
		return body, nil
	}
	if bodyFile == "" {
		return "", fmt.Errorf("one of --body, --body-file, or --stdin is required")
	}
	if bodyFile == "-" {
		b, err := io.ReadAll(stdin)
		return string(b), err
	}
	body, _, err := readOpenedBodyFile(bodyFile)
	return body, err
}
