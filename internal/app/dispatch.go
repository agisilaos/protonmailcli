package app

import (
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

// Use the same backend for state access and dispatch.
type commandRoute struct {
	resource, action string
	args             []string
	commandFlags
	local bool
}

func (leaf *leafCommand) route() commandRoute {
	rest := leaf.args
	// These handlers need typed defaults even when there are no flags to parse.
	if len(rest) == 2 && !leaf.parsed {
		switch rest[0] + " " + rest[1] {
		case "draft create", "draft create-many", "message send", "message send-many", "message follow-up":
			leaf.parse()
		case "draft list":
			if !leaf.local {
				leaf.parse()
			}
		}
	}
	route := commandRoute{resource: rest[0], local: leaf.local, commandFlags: leaf.commandFlags}
	if len(rest) > 1 {
		route.action, route.args = rest[1], rest[2:]
	}
	return route
}

// Commands without a flag set use empty string defaults.
func (r commandRoute) stringFlag(name string) string {
	if r.flags != nil {
		if f := r.flags.Lookup(name); f != nil {
			return f.Value.String()
		}
	}
	return ""
}

func (a App) dispatch(route commandRoute, g globalOptions, cfg config.Config, state *model.State) (any, bool, error) {
	resource, action := route.resource, route.action
	if action == "" {
		switch resource {
		case "auth", "bridge", "mailbox", "draft", "message", "search", "tag", "filter":
			return nil, false, cliError{exit: 2, code: "usage_error", msg: resource + " action required"}
		}
	}
	switch resource {
	case "doctor":
		if action != "" {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: "doctor does not take an action"}
		}
		return a.cmdDoctor(cfg, state)
	case "auth":
		return a.cmdAuth(route, g, cfg, state)
	case "bridge":
		return cmdBridge(route, cfg, state)
	case "mailbox":
		return a.mailbox(route, cfg, state)
	case "draft":
		if route.local {
			return a.cmdDraft(route, g, state)
		}
		return a.cmdDraftIMAP(route, g, cfg, state)
	case "message":
		if route.local {
			return a.cmdMessage(route, g, cfg, state)
		}
		return a.cmdMessageIMAP(route, g, cfg, state)
	case "search":
		if route.local {
			if route.plan != nil {
				return route.localView(state), false, nil
			}
			return localSearch(action, route.stringFlag("query"), state)
		}
		return a.cmdSearchIMAP(route, g, cfg, state)
	case "tag":
		if route.local {
			return route.localTag(g, state)
		}
		return a.imapTag(route, g, cfg, state)
	case "filter":
		return route.filter(g, state)
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown resource: " + resource}
	}
}

type stateAccess int

const (
	readState stateAccess = iota
	writeState
	handlerLoadsState
)

func (r commandRoute) stateAccess() stateAccess {
	// Bridge message handlers validate an ID or parse receipt keys before loading.
	if !r.local && r.resource == "message" {
		return handlerLoadsState
	}
	switch r.resource + " " + r.action {
	case "auth login", "auth logout", "auth migrate", "filter create", "filter delete", "filter apply":
		return writeState
	case "draft create", "draft create-many":
		if !r.local {
			return handlerLoadsState
		}
		return writeState
	case "message send", "message send-many", "message follow-up",
		"draft update", "draft delete", "tag create", "tag add", "tag remove":
		if r.local {
			return writeState
		}
	case "bridge account":
		if len(r.args) > 0 && r.args[0] == "use" {
			return writeState
		}
	}
	return readState
}
