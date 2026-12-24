package app

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Decode the entire manifest before dispatch. Row validation and body reads
// depend on receipt state and stay with the command that processes each row.
func loadBatchManifest[T draftCreateItem | sendManyItem](file string, fromStdin bool) ([]T, error) {
	data, err := readManifest(file, fromStdin)
	if err != nil {
		return nil, err
	}
	var items []T
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func readManifest(file string, fromStdin bool) ([]byte, error) {
	path, err := resolveManifestInput(file, fromStdin)
	if err != nil {
		return nil, err
	}
	if path == "-" {
		return readAllStdinFn()
	}
	return os.ReadFile(path)
}

func resolveManifestInput(file string, fromStdin bool) (string, error) {
	trimmed := strings.TrimSpace(file)
	if trimmed == "" && !fromStdin {
		return "", fmt.Errorf("one of --file or --stdin is required")
	}
	if trimmed != "" && fromStdin {
		return "", fmt.Errorf("provide only one of --file or --stdin")
	}
	if fromStdin {
		return "-", nil
	}
	return trimmed, nil
}

type draftCreateItem struct {
	To             []string `json:"to"`
	Subject        string   `json:"subject"`
	Body           string   `json:"body,omitempty"`
	BodyFile       string   `json:"body_file,omitempty"`
	IdempotencyKey string   `json:"idempotency_key,omitempty"`
	bodyProvided   bool
	fileProvided   bool
}

func (it *draftCreateItem) UnmarshalJSON(data []byte) error {
	type plainItem draftCreateItem
	var decoded plainItem
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var fields struct {
		Body     json.RawMessage `json:"body"`
		BodyFile json.RawMessage `json:"body_file"`
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*it = draftCreateItem(decoded)
	it.bodyProvided = fields.Body != nil
	it.fileProvided = fields.BodyFile != nil
	return nil
}

func (it draftCreateItem) bodySourceError() error {
	if (it.bodyProvided || it.Body != "") && (it.fileProvided || it.BodyFile != "") {
		return fmt.Errorf("provide only one of body or body_file")
	}
	return nil
}

func loadDraftItemBody(it draftCreateItem) (string, error) {
	if err := it.bodySourceError(); err != nil {
		return "", err
	}
	return loadBody(it.Body, it.BodyFile, false)
}

type sendManyItem struct {
	DraftID        string `json:"draft_id"`
	ConfirmSend    string `json:"confirm_send"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}
