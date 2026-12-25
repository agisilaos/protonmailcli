package app

import (
	"bytes"
	"io"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
)

func TestConcurrentRunHelp(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, args := range [][]string{{"draft", "create", "--help"}, {"message", "send", "--help"}, {"tag", "create", "--help"}} {
		wg.Go(func() {
			var out, stderr bytes.Buffer
			<-start
			code := Run(args, strings.NewReader(""), &out, &stderr)
			if code != 0 || !strings.Contains(out.String(), "Usage of "+strings.Join(args[:2], " ")+":") || stderr.Len() != 0 {
				t.Errorf("%v: exit=%d stdout=%q stderr=%q", args, code, out.String(), stderr.String())
			}
		})
	}
	close(start)
	wg.Wait()
}

func TestOverlappingRunsKeepBatchInputPrivate(t *testing.T) {
	c := newRegressionCLI(t)
	args := []string{"--json", "--config", c.config, "--state", c.state, "--dry-run", "draft", "create-many", "--stdin"}
	synctest.Test(t, func(t *testing.T) {
		manifest, feed := io.Pipe()
		var out, stderr bytes.Buffer
		batchDone := make(chan int, 1)
		go func() { batchDone <- Run(args, manifest, &out, &stderr) }()
		synctest.Wait()

		// Hold a second invocation open while the batch switches from reading
		// its manifest to reading the row's body from the same exhausted stream.
		version, writer := io.Pipe()
		private := bytes.NewBufferString("unrelated input")
		versionDone := make(chan int, 1)
		go func() {
			defer writer.Close()
			versionDone <- Run([]string{"--version"}, private, writer, io.Discard)
		}()
		synctest.Wait()

		_, err := io.WriteString(feed, `[{"to":["a@example.invalid"],"body_file":"-"}]`)
		feed.Close()
		code := <-batchDone
		text, readErr := io.ReadAll(version)
		if exit := <-versionDone; exit != 0 || readErr != nil || !bytes.HasPrefix(text, []byte("protonmailcli ")) {
			t.Fatalf("version exit=%d output=%q err=%v", exit, text, readErr)
		}
		if err != nil || code != 0 || !strings.Contains(out.String(), `"success":1`) || stderr.String() != "dry-run: no changes applied\n" {
			t.Fatalf("batch exit=%d stdout=%s stderr=%s err=%v", code, &out, &stderr, err)
		}
		if private.String() != "unrelated input" {
			t.Fatal("batch consumed another invocation's stdin")
		}
	})
}

func TestConcurrentRunSendPolicy(t *testing.T) {
	c := newRegressionCLI(t)
	if code, out := c.run("", "draft", "create", "--to", "friend@example.invalid", "--body", "preview"); code != 0 {
		t.Fatal(out)
	}
	id := latestDraftID(t, c.state)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, force := range []bool{false, true} {
		wg.Go(func() {
			args := []string{"--json", "--dry-run", "--config", c.config, "--state", c.state, "message", "send", "--draft-id", id}
			if force {
				args = append(args, "--force")
			}
			var out, stderr bytes.Buffer
			<-start
			code := Run(args, strings.NewReader(""), &out, &stderr)
			if force {
				if code != 0 || stderr.String() != "warning: forcing send by policy override\ndry-run: no changes applied\n" {
					t.Errorf("forced preview exit=%d stdout=%s stderr=%s", code, &out, &stderr)
				}
			} else if code != 7 || !strings.Contains(out.String(), `"code":"confirmation_required"`) || stderr.String() != "Pass --confirm-send <draft-id> or --force\n" {
				t.Errorf("unconfirmed preview exit=%d stdout=%s stderr=%s", code, &out, &stderr)
			}
		})
	}
	close(start)
	wg.Wait()
}
