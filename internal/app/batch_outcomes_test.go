package app

import (
	"encoding/json"
	"testing"
)

func TestBatchValidationOutcomesWithoutCredentials(t *testing.T) {
	for _, tc := range []struct {
		source, resource, action string
		failureExit              int
	}{
		{"imap", "draft", "create-many", 4},
		{"imap", "message", "send-many", 1},
		{"local", "draft", "create-many", 1},
		{"local", "message", "send-many", 1},
	} {
		t.Run(tc.source+"/"+tc.action, func(t *testing.T) {
			c := newRegressionCLI(t)
			if tc.source == "imap" {
				t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
			}
			for _, input := range []struct {
				manifest    string
				count, exit int
			}{
				{"[]", 0, 0}, {"[{},{}]", 2, tc.failureExit},
			} {
				code, out := c.run(input.manifest, "--dry-run", tc.resource, tc.action, "--stdin")
				var envelope struct{ Data batchResultResponse }
				if err := json.Unmarshal([]byte(out), &envelope); err != nil {
					t.Fatal(err)
				}
				data := envelope.Data
				if code != input.exit || data.Source != tc.source || data.Count != input.count || data.Success != 0 || data.Failed != input.count || data.Results == nil || len(data.Results) != input.count {
					t.Fatalf("input=%s exit=%d output=%s", input.manifest, code, out)
				}
				for i, row := range data.Results {
					if row.Index != i || row.OK || row.ErrorCode != "validation_error" {
						t.Fatalf("row %d: %+v", i, row)
					}
				}
			}
		})
	}
}
