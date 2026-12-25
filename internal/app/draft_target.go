package app

import (
	"flag"
	"io"
)

type draftTarget struct {
	id, uid string
	flags   *flag.FlagSet
	update  *imapDraftUpdateFlags
}

func parseDraftTarget(action string, args []string) (draftTarget, error) {
	var fs *flag.FlagSet
	var id *string
	var update *imapDraftUpdateFlags
	switch action {
	case "get":
		flags, opts := newIMAPDraftGetFlags()
		fs, id = flags, &opts.id
	case "update":
		fs, update = newIMAPDraftUpdateFlags()
		id = &update.id
	case "delete":
		flags, opts := newIMAPDraftDeleteFlags()
		fs, id = flags, &opts.id
	default:
		return draftTarget{}, cliError{exit: 2, code: "usage_error", msg: "unknown draft action: " + action}
	}
	if err := fs.Parse(args); err != nil {
		return draftTarget{}, cliError{exit: 2, code: "usage_error", msg: err.Error()}
	}
	uid, err := parseRequiredUID(*id, "--draft-id")
	if err != nil {
		return draftTarget{}, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	return draftTarget{id: *id, uid: uid, flags: fs, update: update}, nil
}

// Read body sources only after the selected draft has been found.
func (target draftTarget) applyUpdate(stdin io.Reader, subject, body *string) error {
	fs, opts := target.flags, target.update
	if flagWasSet(fs, "subject") {
		*subject = opts.subject
	}
	if flagWasSet(fs, "body") || opts.bodyFile != "" || opts.stdinBody {
		nextBody, err := loadDraftUpdateBody(stdin, fs, opts)
		if err != nil {
			return cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		*body = nextBody
	}
	return nil
}
