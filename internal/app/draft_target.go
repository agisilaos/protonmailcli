package app

import (
	"flag"
	"io"
)

type draftTarget struct {
	id, uid string
	flags   *flag.FlagSet
	update  *draftUpdateFlags
}

func (r commandRoute) draftTarget() (draftTarget, error) {
	switch r.action {
	case "get", "delete", "update":
	default:
		return draftTarget{}, cliError{exit: 2, code: "usage_error", msg: "unknown draft action: " + r.action}
	}
	id := r.stringFlag("draft-id")
	uid, err := parseRequiredUID(id, "--draft-id")
	if err != nil {
		return draftTarget{}, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	return draftTarget{id: id, uid: uid, flags: r.flags, update: r.draftUpdate}, nil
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
