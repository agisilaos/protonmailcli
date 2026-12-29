package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBashCompletionDepth(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "completion.bash")
	if err := os.WriteFile(file, []byte(bashCompletion()), 0600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"message", ""}, "send send-many get follow-up"},
		{[]string{"message", "send", ""}, ""},
		{[]string{"--json", "message", ""}, "send send-many get follow-up"},
		{[]string{"--config", "message", "draft", ""}, "create create-many update get list delete"},
		{[]string{"--config", ""}, ""},
		{[]string{"message", "--", ""}, ""},
		{[]string{"bridge", "account", ""}, "list use"},
		{[]string{"message", "se"}, "send send-many"},
		{[]string{"--bogus", ""}, ""},
		{[]string{"message", "--json", ""}, ""},
	}
	for _, tc := range cases {
		script := `source "$1"; shift; COMP_WORDS=("$@"); COMP_CWORD=$((${#COMP_WORDS[@]}-1)); _protonmailcli_completions; printf '%s\n' "${COMPREPLY[@]}"`
		args := append([]string{"--noprofile", "--norc", "-c", script, "test", file, "protonmailcli"}, tc.args...)
		out, err := exec.Command(bash, args...).CombinedOutput()
		if err != nil || strings.Join(strings.Fields(string(out)), " ") != tc.want {
			t.Fatalf("%v: %v %q want %q", tc.args, err, out, tc.want)
		}
	}
}

func TestGeneratedCompletion(t *testing.T) {
	for _, shell := range []string{"bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			bin, err := exec.LookPath(shell)
			if err != nil {
				t.Skipf("%s unavailable", shell)
			}
			dir := t.TempDir()
			file := filepath.Join(dir, "script")
			contents := bashCompletion()
			script := `set -e; source "$1"; shift; COMP_WORDS=("$@"); COMP_CWORD=$(($#-1)); _protonmailcli_completions; printf '%s\n' "${COMPREPLY[@]}"`
			options := []string{"--noprofile", "--norc"}
			if shell == "zsh" {
				contents = zshCompletion()
				options = []string{"-f"}
				script = `compadd(){ shift; local c; for c in "$@"; do if [[ "$c" == "$PREFIX"* ]]; then print -r -- "$c"; fi; done; }; _files(){ print 'my file'; }; file=$1; shift; words=("$@"); CURRENT=$#; PREFIX=$words[CURRENT]; source "$file"`
			}
			if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "my file"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct{ input, want string }{
				{"bridge account ", "list\nuse"},
				{"--config draft --profile message --state tag --expect-account search --json draft ", "create\ncreate-many\nupdate\nget\nlist\ndelete"},
				{"completion ", "bash\nzsh\nfish"},
				{"tag add ", ""}, {"-- ", ""}, {"--bad ", ""}, {"--profile ", ""}, {"-n --dry-run --no-input --plain auth ", "login\nstatus\nlogout\nmigrate"}, {"auth -- ", ""},
				{"--config ", ""}, {"--dr", "--dry-run"}, {"--zzz", ""}, {"--config my", "my file"}, {"--state my", "my file"},
			} {
				args := append(options, "-c", script, "test", file, "protonmailcli")
				cmd := exec.Command(bin, append(args, strings.Split(tc.input, " ")...)...)
				cmd.Dir = dir
				if shell == "bash" && tc.want == "my file" {
					tc.want = `my\ file `
				}
				if shell == "bash" && tc.want == "--dry-run" {
					tc.want += " "
				}
				out, err := cmd.CombinedOutput()
				if err != nil || strings.TrimSuffix(string(out), "\n") != tc.want {
					t.Errorf("%q: %v %q want %q", tc.input, err, out, tc.want)
				}
			}
		})
	}
}

func TestBashCommandsAreNotFilenames(t *testing.T) {
	// On macOS Bash 3, a directory named draft must not turn a command into draft/.
	script := bashCompletion() + "\ncomplete -p protonmailcli"
	out, err := exec.Command("bash", "--noprofile", "--norc", "-c", script).CombinedOutput()
	if err != nil || strings.Contains(string(out), "filenames") {
		t.Fatalf("global filename handling: %v %s", err, out)
	}
}

func TestBashDirectoryCompletion(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "folder"), 0700); err != nil {
		t.Fatal(err)
	}
	script := bashCompletion() + `
complete -p protonmailcli
COMP_WORDS=(protonmailcli --state fol)
COMP_CWORD=2
_protonmailcli_completions
printf '<%s>\n' "${COMPREPLY[@]}"
COMP_WORDS=(protonmailcli dra)
COMP_CWORD=1
_protonmailcli_completions
printf '<%s>\n' "${COMPREPLY[@]}"`
	cmd := exec.Command("bash", "--noprofile", "--norc", "-c", script)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "nospace") || !strings.HasSuffix(string(out), "<folder/>\n<draft >\n") {
		t.Fatalf("incorrect spacing: %v %q", err, out)
	}
}

func TestBashSplitGlobalValues(t *testing.T) {
	// Readline can split unquoted values at COMP_WORDBREAKS characters.
	script := bashCompletion() + `
COMP_LINE=$1
shift
COMP_WORDS=(protonmailcli "$@" draft cr)
COMP_CWORD=$((${#COMP_WORDS[@]}-1))
_protonmailcli_completions
printf '%s\n' "${COMPREPLY[@]}"`
	for _, tc := range []struct {
		line  string
		words []string
	}{
		{"--state work=mail.json", []string{"--state", "work", "=", "mail.json"}},
		{"--config volume:config", []string{"--config", "volume", ":", "config"}},
		{"--profile work=", []string{"--profile", "work", "="}},
		{"--expect-account a:b=c", []string{"--expect-account", "a", ":", "b", "=", "c"}},
	} {
		args := append([]string{"--noprofile", "--norc", "-c", script, "test", "protonmailcli " + tc.line + " draft cr"}, tc.words...)
		out, err := exec.Command("bash", args...).CombinedOutput()
		if err != nil || string(out) != "create\ncreate-many\n" {
			t.Errorf("%s: %v %q", tc.line, err, out)
		}
	}
}

func TestBashCompletionKeepsFilenameBoundaries(t *testing.T) {
	dir := t.TempDir()
	name := "two\nlines"
	if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
		t.Fatal(err)
	}
	script := bashCompletion() + `
set -e
shopt -s failglob
for flag in --config --state; do
    COMP_WORDS=(protonmailcli "$flag" tw)
    COMP_CWORD=2
    _protonmailcli_completions
    printf -v expected '%q ' "$1"
    [[ ${#COMPREPLY[@]} == 1 && ${COMPREPLY[0]} == "$expected" ]] || { declare -p COMPREPLY; exit 1; }
    COMP_WORDS[2]=no-such-file
    _protonmailcli_completions
    [[ ${#COMPREPLY[@]} == 0 ]]
done`
	cmd := exec.Command("bash", "--noprofile", "--norc", "-c", script, "test", name)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %q", err, out)
	}
}

func TestBashCompletesInsideEscapedDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "My Mail"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "My Mail", "my config"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	script := bashCompletion() + `
set -e
HOME=$PWD
COMP_WORDS=(protonmailcli --config My)
COMP_CWORD=2
_protonmailcli_completions
printf '<%s>\n' "${COMPREPLY[@]}"
COMP_WORDS[2]="${COMPREPLY[0]}"
_protonmailcli_completions
printf '<%s>\n' "${COMPREPLY[@]}"
COMP_WORDS=(protonmailcli --state '~/My\ Mail/my')
_protonmailcli_completions
printf '<%s>\n' "${COMPREPLY[@]}"
printf -v expected '%q ' "$HOME/My Mail/my config"
[[ ${COMPREPLY[0]} == "$expected" ]]`
	cmd := exec.Command("bash", "--noprofile", "--norc", "-c", script)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), "<My\\ Mail/>\n<My\\ Mail/my\\ config >\n") {
		t.Fatalf("nested path completion: %v %q", err, out)
	}
}
