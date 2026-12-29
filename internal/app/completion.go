package app

import (
	"fmt"
	"io"
	"strings"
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

const resources = "setup doctor completion bridge auth draft message search mailbox tag filter eml"
const globalFlags = "--json --plain --no-input --dry-run -n --profile --config --state --expect-account -h --help --version"

// The generated scripts use only static vocabulary, never configuration or mail.
func completionCases() string {
	var b strings.Builder
	fmt.Fprintf(&b, "    \"\" ) candidates=%q ;;\n", resources)
	for _, group := range commandGroups {
		fmt.Fprintf(&b, "    %q) candidates=%q ;;\n", group.path, group.actions)
	}
	return b.String()
}

func bashCompletion() string {
	return `#!/usr/bin/env bash
_protonmailcli_completions() {
  local cur word i candidates route="" match
  local remaining="${COMP_LINE-}" prefix="" last=0
  local -a words=()
  COMPREPLY=()
  # Readline can split a single argument around ':' or '='. Join only
  # adjacent pieces on the actual command line, without evaluating it.
  for ((i=0; i<=COMP_CWORD; i++)); do
    word="${COMP_WORDS[i]}"
    if ((i > 0)) && [[ -n "$word" && "$remaining" == "$word"* ]]; then
      if ((i == COMP_CWORD)); then prefix="${words[last]}"; fi
      words[last]+="$word"
    else
      if ((i > 0)); then last=$((last+1)); fi
      words[last]="$word"
    fi
    remaining="${remaining#*"$word"}"
  done
  cur="${words[last]}"
  for ((i=1; i<last; i++)); do
    word="${words[i]}"
    if [[ -n "$route" && "$word" == -* ]]; then return 0; fi
    case "$word" in
      --profile|--config|--state|--expect-account)
        i=$((i+1))
        if ((i == last)); then
          if [[ -n "$cur" && ( "$word" == --config || "$word" == --state ) ]]; then
            # Readline keeps backslash escapes from the previous completion.
            # Plain read removes them without executing shell expressions.
            local raw="$cur"
            IFS= read cur <<< "$cur" || return 0
            IFS= read prefix <<< "$prefix" || return 0
            if [[ "$raw" == '~/'* && -n "${HOME-}" ]]; then
              cur="$HOME/${cur:2}"
              if [[ -n "$prefix" ]]; then prefix="$HOME/${prefix:2}"; fi
            fi
            # A newline is legal in a path. Keep each match intact through quoting.
            while IFS= read -r -d '' match; do
              local slash=""
              if [[ -d "$match" ]]; then slash="/"; fi
              printf -v match '%q' "${match#"$prefix"}"
              COMPREPLY+=("$match$slash")
            done < <(
              set +f
              shopt -u failglob
              shopt -s nullglob
              for match in "$cur"*; do printf '%s\0' "$match"; done
            )
            if [[ ${#COMPREPLY[@]} == 1 && ${COMPREPLY[0]} != */ ]]; then
              COMPREPLY[0]+=" "
            fi
          fi
          return 0
        fi ;;
      --json|--plain|--no-input|--dry-run|-n) ;;
      -*|"") return 0 ;;
      *) route="${route:+$route }$word" ;;
    esac
  done
  case "$route" in
` + completionCases() + `    "completion") candidates="bash zsh fish" ;;
    *) return 0 ;;
  esac
  if [[ -z "$route" && "$cur" == -* ]]; then candidates="` + globalFlags + `"; fi
  while IFS= read -r match; do COMPREPLY+=("$match"); done < <(compgen -W "$candidates" -- "$cur")
  if [[ ${#COMPREPLY[@]} == 1 ]]; then COMPREPLY[0]+=" "; fi
}
# Bash 3 lacks compopt. Add spaces ourselves only after complete words.
complete -o nospace -F _protonmailcli_completions protonmailcli
`
}

func zshCompletion() string {
	return `#compdef protonmailcli
local word i candidates route=""
for ((i=2; i<CURRENT; i++)); do
  word="$words[i]"
  if [[ -n "$route" && "$word" == -* ]]; then return 0; fi
  case "$word" in
    --profile|--config|--state|--expect-account)
      ((++i))
      if ((i == CURRENT)); then
        if [[ -n "$PREFIX" && ( "$word" == --config || "$word" == --state ) ]]; then _files; fi
        return 0
      fi ;;
    --json|--plain|--no-input|--dry-run|-n) ;;
    -*|"") return 0 ;;
    *) route="${route:+$route }$word" ;;
  esac
done
case "$route" in
` + completionCases() + `    "completion") candidates="bash zsh fish" ;;
    *) return 0 ;;
esac
if [[ -z "$route" && "$PREFIX" == -* ]]; then candidates="` + globalFlags + `"; fi
compadd -- ${=candidates}`
}

func fishCompletion() string {
	return `complete -c protonmailcli -f -a "` + resources + `"`
}
