package app

import (
	"flag"
	"io"
	"strings"
)

func newLeafFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

type bodyFlags struct {
	body      string
	bodyFile  string
	stdinBody bool
}

func (opts *bodyFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&opts.body, "body", "", "body")
	fs.StringVar(&opts.bodyFile, "body-file", "", "body from file or -")
	fs.BoolVar(&opts.stdinBody, "stdin", false, "read body from stdin")
}

type manifestFlags struct {
	file      string
	fromStdin bool
}

func (opts *manifestFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&opts.file, "file", "", "manifest json path or -")
	fs.BoolVar(&opts.fromStdin, "stdin", false, "read manifest json from stdin")
}

func registerIdempotencyKey(fs *flag.FlagSet, key *string) {
	usage := "reuse this key for the same operation and inputs"
	if fs.Name() == "message send-many" || fs.Name() == "draft create-many" {
		usage = "replay the whole batch including failures (use row idempotency_key alone for individual retries)"
	}
	fs.StringVar(key, "idempotency-key", "", usage)
}

func registerRecipients(fs *flag.FlagSet, recipients *sliceFlag) {
	fs.Var(recipients, "to", "recipient (repeat)")
}

type sliceFlag []string

func (s *sliceFlag) String() string { return strings.Join(*s, ",") }
func (s *sliceFlag) Set(v string) error {
	*s = append(*s, v)
	return nil
}
