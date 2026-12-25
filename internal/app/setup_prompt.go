package app

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"protonmailcli/internal/config"
)

// bufio.Reader can return a whole line before reporting an error from the same read.
type setupInputReader struct {
	reader  io.Reader
	failure error
}

func (r *setupInputReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		r.failure = err
	}
	return n, err
}

type setupPrompts struct {
	input  *setupInputReader
	lines  *bufio.Reader
	output *commandOutput
}

func (a App) promptSetup(cfg *config.Config) error {
	input := &setupInputReader{reader: a.Stdin}
	p := setupPrompts{input: input, lines: bufio.NewReader(input), output: &commandOutput{writer: a.Stderr}}
	if err := p.text(fmt.Sprintf("Open Proton Mail Bridge and find your account’s mailbox details.\nPress Enter to accept a default in brackets.\nProfile [%s]: ", cfg.Profile), &cfg.Profile, false); err != nil {
		return err
	}
	b := &cfg.Bridge
	if err := p.text(fmt.Sprintf("Bridge host [%s]: ", b.Host), &b.Host, false); err != nil {
		return err
	}
	if err := p.ports(b); err != nil {
		return err
	}
	userPrompt := "Bridge username/email: "
	if b.Username != "" {
		userPrompt = fmt.Sprintf("Bridge username/email [%s]: ", b.Username)
	}
	username, err := p.readAnswer(userPrompt, false)
	if err != nil {
		return err
	}
	if username != "" {
		b.Username = username
	}
	if b.CredentialStore == "keychain" {
		return nil
	}
	filePrompt := "Bridge password file path (optional, never type the password here): "
	if b.PasswordFile != "" {
		filePrompt = "Bridge password file path (Enter keeps --smtp-password-file): "
	}
	return p.text(filePrompt, &b.PasswordFile, true)
}

func (p *setupPrompts) text(prompt string, value *string, final bool) error {
	answer, err := p.ask(prompt, final)
	if err != nil {
		return err
	}
	if answer != "" {
		*value = answer
	}
	return nil
}

func (p *setupPrompts) ask(prompt string, final bool) (string, error) {
	answer, err := p.readAnswer(prompt, final)
	return strings.TrimSpace(answer), err
}

func (p *setupPrompts) readAnswer(prompt string, final bool) (string, error) {
	if _, err := fmt.Fprint(p.output, prompt); err != nil {
		return "", fmt.Errorf("write setup prompt: %w", err)
	}
	answer, err := p.lines.ReadString('\n')
	if p.input.failure != nil {
		err = p.input.failure
	}
	answer = strings.TrimSuffix(strings.TrimSuffix(answer, "\n"), "\r")
	if err != nil && !(final && errors.Is(err, io.EOF) && strings.TrimSpace(answer) != "") {
		return "", fmt.Errorf("read setup input: %w", err)
	}
	return answer, nil
}

func (p *setupPrompts) ports(b *config.Bridge) error {
	mode := "starttls"
	if b.SMTPImplicitTLS {
		mode = "implicit"
	}
	prompt := fmt.Sprintf("Bridge SMTP port [%d] (optional mode after port: starttls or implicit, default %s): ", b.SMTPPort, mode)
	answer, err := p.ask(prompt, false)
	if err != nil {
		return err
	}
	if answer != "" {
		port, implicit, err := parseSetupSMTPPort(answer, b.SMTPImplicitTLS)
		if err != nil {
			return err
		}
		b.SMTPPort, b.SMTPImplicitTLS = port, implicit
	}
	answer, err = p.ask(fmt.Sprintf("Bridge IMAP port [%d]: ", b.IMAPPort), false)
	if err != nil {
		return err
	}
	if answer != "" {
		port, err := parseSetupPort("IMAP", answer)
		if err != nil {
			return err
		}
		b.IMAPPort = port
	}
	return nil
}
