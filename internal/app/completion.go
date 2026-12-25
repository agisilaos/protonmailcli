package app

import (
	"fmt"
	"io"
)

func cmdCompletion(w io.Writer, args []string) error {
	if len(args) < 1 {
		return cliError{exit: 2, code: "usage_error", msg: "completion shell required (bash|zsh|fish)"}
	}
	shell := args[0]
	switch shell {
	case "bash":
		_, err := fmt.Fprintln(w, bashCompletion())
		return err
	case "zsh":
		_, err := fmt.Fprintln(w, zshCompletion())
		return err
	case "fish":
		_, err := fmt.Fprintln(w, fishCompletion())
		return err
	default:
		return cliError{exit: 2, code: "usage_error", msg: "unsupported shell: " + shell}
	}
}

func bashCompletion() string {
	return `#!/usr/bin/env bash
_protonmailcli_completions() {
  local cur="${COMP_WORDS[COMP_CWORD]}" word i candidates
  local -a path=()
  COMPREPLY=()
  for ((i=1; i<COMP_CWORD; i++)); do
    word="${COMP_WORDS[i]}"
    if [[ ${#path[@]} -gt 0 && "$word" == -* ]]; then return; fi
    case "$word" in
      --profile|--config|--state|--expect-account) ((i++)); [[ $i -lt $COMP_CWORD ]] || return ;;
      --json|--plain|--no-input|--dry-run|-n) ;;
      -*) return ;;
      *) path+=("$word") ;;
    esac
  done
  case "${path[*]}" in
    "") candidates="setup doctor completion bridge auth draft message search mailbox tag filter" ;;
    "bridge") candidates="account" ;;
    "bridge account") candidates="list use" ;;
    "auth") candidates="login status logout migrate" ;;
    "draft") candidates="create create-many update get list delete" ;;
    "message") candidates="send send-many get follow-up" ;;
    "search") candidates="messages drafts" ;;
    "mailbox") candidates="list resolve" ;;
    "tag") candidates="list create add remove" ;;
    "filter") candidates="list create delete test apply" ;;
    "completion") candidates="bash zsh fish" ;;
    *) return ;;
  esac
  COMPREPLY=( $(compgen -W "$candidates" -- "$cur") )
}
complete -F _protonmailcli_completions protonmailcli
`
}

func zshCompletion() string {
	return `#compdef protonmailcli
_arguments "1: :((setup doctor completion bridge auth draft message search mailbox tag filter))"`
}

func fishCompletion() string {
	return `complete -c protonmailcli -f -a "setup doctor completion bridge auth draft message search mailbox tag filter"`
}
