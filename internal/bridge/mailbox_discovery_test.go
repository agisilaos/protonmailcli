package bridge

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestDiscoveryCountsEveryPossibleLegacyDraftMailbox(t *testing.T) {
	for _, tc := range []struct {
		name       string
		rows       []string
		selected   string
		candidates []string
	}{
		{"literal selected role", []string{`* LIST (\Drafts) "/" Drafts`, `* LIST (\Drafts) "/" Brouillons`}, "Drafts", []string{"Brouillons", "Drafts"}},
		{"two roles", []string{`* LIST (\Drafts) "/" Entwuerfe`, `* LIST (\Drafts) "/" "Brouillons"`}, "Entwuerfe", []string{"Brouillons", "Entwuerfe"}},
		{"case variant", []string{`* LIST (\Drafts) "/" Entwuerfe`, `* LIST () "/" DRAFTS`}, "Entwuerfe", []string{"DRAFTS", "Entwuerfe"}},
		{"exact fallback spelling", []string{`* LIST () "/" DRAFTS`}, "DRAFTS", []string{"DRAFTS"}},
		{"same role repeated", []string{`* LIST (\Drafts) "/" Entwuerfe`, `* LIST (\Drafts) "/" "Entwuerfe"`}, "Entwuerfe", []string{"Entwuerfe"}},
		{"selectable advertised role", []string{`* LIST (\Drafts \Noselect) NIL Brouillons`, `* LIST () NIL Drafts`, `* LIST (\Drafts) NIL Entwuerfe`}, "Entwuerfe", []string{"Brouillons", "Drafts", "Entwuerfe"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got DraftMailbox
			err, _ := runIMAPExchange(t, func(c *IMAPClient) (err error) {
				got, err = c.ResolveDraftMailbox()
				return err
			}, func(tag, _ string) string {
				return strings.Join(tc.rows, "\r\n") + "\r\n" + tag + " OK listed\r\n"
			})
			if err != nil || got.Name != tc.selected || got.AmbiguousLegacyID != (len(tc.candidates) > 1) || !slices.Equal(got.LegacyCandidates, tc.candidates) {
				t.Fatalf("got %+v err=%v, want %q candidates=%v", got, err, tc.selected, tc.candidates)
			}
		})
	}
}

func TestDiscoveryRejectsUnavailableRoleInsteadOfOrdinaryDrafts(t *testing.T) {
	for _, rows := range []string{
		"* LIST (\\Drafts \\Noselect) NIL Brouillons\r\n* LIST () NIL Drafts\r\n",
		"* LIST (\\Drafts) NIL Brouillons\r\n* LIST (\\Noselect) NIL Brouillons\r\n* LIST () NIL Drafts\r\n",
		"* LIST (\\Drafts \\Noselect) NIL Brouillons\r\n* LIST (\\drafts \\noselect) NIL Entwuerfe\r\n* LIST () NIL DRAFTS\r\n",
	} {
		for _, method := range []string{"append", "preview"} {
			t.Run(method+"/"+rows, func(t *testing.T) {
				err, commands := runIMAPExchange(t, func(c *IMAPClient) error {
					if method == "preview" {
						return c.ExamineDraftDestination()
					}
					_, err := c.AppendDraft("Subject: fixture\r\n\r\nfixture")
					return err
				}, func(tag, command string) string {
					if command == `LIST "" "*"` {
						return rows + tag + " OK listed\r\n"
					}
					return ""
				})
				if err == nil || !strings.Contains(err.Error(), "no selectable") || len(commands) != 1 {
					t.Fatalf("unavailable role fell back to an ordinary folder: err=%v commands=%v", err, commands)
				}
			})
		}
	}
}

func TestDraftDiscoveryRejectsAmbiguousImplicitDestination(t *testing.T) {
	for _, rows := range []string{
		"* LIST () NIL DRAFTS\r\n* LIST () NIL drafts\r\n",
	} {
		err, commands := runIMAPExchange(t, func(c *IMAPClient) error {
			_, err := c.AppendDraft("Subject: fixture\r\n\r\nfixture")
			return err
		}, func(tag, _ string) string {
			return rows + tag + " OK listed\r\n"
		})
		if err == nil || !strings.Contains(err.Error(), "ambiguous") || len(commands) != 1 {
			t.Fatalf("err=%v commands=%v", err, commands)
		}
	}
}

func TestDiscoveryIncludesLiteralMailboxNames(t *testing.T) {
	row := "* LIST (\\Drafts) \"/\" Entwuerfe\r\n* LIST () \"/\" {6}\r\nDrafts\r\n"
	var boxes []Mailbox
	var got DraftMailbox
	err, _ := runIMAPExchange(t, func(c *IMAPClient) (err error) {
		boxes, err = c.ListMailboxes()
		if err != nil {
			return err
		}
		got, err = c.ResolveDraftMailbox()
		return err
	}, func(tag, _ string) string { return row + tag + " OK listed\r\n" })
	if err != nil || len(boxes) != 2 || boxes[0].Name != "Drafts" || !got.AmbiguousLegacyID || !slices.Equal(got.LegacyCandidates, []string{"Drafts", "Entwuerfe"}) {
		t.Fatalf("literal mailbox lost: boxes=%+v draft=%+v err=%v", boxes, got, err)
	}
}

func TestDiscoveryPreservesLiteralRoleName(t *testing.T) {
	name := `Dossiers: "Projet" ` // The trailing space is part of the server name.
	var got string
	err, _ := runIMAPExchange(t, func(c *IMAPClient) (err error) {
		got, err = c.DraftMailboxName()
		return err
	}, func(tag, _ string) string {
		return fmt.Sprintf("* LIST (\\Drafts) NIL {%d}\r\n%s\r\n%s OK listed\r\n", len(name), name, tag)
	})
	if err != nil || got != name {
		t.Fatalf("literal role name=%q err=%v", got, err)
	}
}

func TestDiscoveryFailsOnUnreadableListRow(t *testing.T) {
	for _, method := range []string{"list", "resolve"} {
		err, _ := runIMAPExchange(t, func(c *IMAPClient) error {
			if method == "list" {
				_, err := c.ListMailboxes()
				return err
			}
			_, err := c.ResolveDraftMailbox()
			return err
		}, func(tag, _ string) string {
			return "* LIST (\\Drafts) NIL Entwuerfe\r\n* LIST () NIL {invalid}\r\n" + tag + " OK listed\r\n"
		})
		if err == nil {
			t.Errorf("%s accepted a partial listing", method)
		}
	}
}

func TestListMailboxesMergesFlagsForExactNames(t *testing.T) {
	var boxes []Mailbox
	err, _ := runIMAPExchange(t, func(c *IMAPClient) (err error) {
		boxes, err = c.ListMailboxes()
		return err
	}, func(tag, _ string) string {
		return "* LIST (\\HasNoChildren) NIL Entwuerfe\r\n" +
			"* LIST (\\Drafts \\hasnochildren) NIL \"Entwuerfe\"\r\n" +
			"* LIST () NIL entwuerfe\r\n" + tag + " OK listed\r\n"
	})
	if err != nil || len(boxes) != 2 || boxes[0].Name != "Entwuerfe" || boxes[1].Name != "entwuerfe" ||
		!slices.Equal(boxes[0].Flags, []string{`\HasNoChildren`, `\Drafts`}) {
		t.Fatalf("listed mailboxes=%+v err=%v", boxes, err)
	}
}

func TestDraftDiscoveryPinsOnlySuccessfulResolution(t *testing.T) {
	listings := 0
	err, commands := runIMAPExchange(t, func(c *IMAPClient) error {
		if _, err := c.ResolveDraftMailbox(); err == nil {
			return fmt.Errorf("accepted unavailable Drafts mailbox")
		}
		if err := c.ExamineDraftDestination(); err != nil {
			return err
		}
		return c.ExamineDraftDestination()
	}, func(tag, cmd string) string {
		if cmd != `LIST "" "*"` {
			return ""
		}
		listings++
		if listings == 1 {
			return "* LIST (\\Drafts \\Noselect) NIL Drafts\r\n" + tag + " OK listed\r\n"
		}
		return "* LIST (\\Drafts) NIL Brouillons\r\n" + tag + " OK listed\r\n"
	})
	want := []string{`A0001 LIST "" "*"`, `A0002 LIST "" "*"`, `A0003 EXAMINE "Brouillons"`, `A0004 EXAMINE "Brouillons"`}
	if err != nil || !slices.Equal(commands, want) {
		t.Fatalf("commands=%q err=%v, want %q", commands, err, want)
	}
}

func BenchmarkDraftMailboxResolution(b *testing.B) {
	const role = "* LIST (\\Drafts) NIL Brouillons\r\n"
	const fallback = "* LIST () NIL Drafts\r\n"
	const unavailable = "* LIST (\\Noselect) NIL Brouillons\r\n"
	for _, tc := range []struct {
		name, rows, selected string
		candidates           []string
	}{
		{"role", role, "Brouillons", []string{"Brouillons"}},
		{"fallback", fallback, "Drafts", []string{"Drafts"}},
		{"legacy", role + fallback + role, "Brouillons", []string{"Brouillons", "Drafts"}},
		{"unavailable", role + unavailable + fallback, "", []string{"Brouillons", "Drafts"}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			wire := tc.rows + "A0000 OK listed\r\n"
			var reader strings.Reader
			c := IMAPClient{r: bufio.NewReader(&reader), w: bufio.NewWriter(io.Discard)}
			b.ReportAllocs()
			for b.Loop() {
				reader.Reset(wire)
				c.r.Reset(&reader)
				c.tag = 0
				c.draftMailbox = nil
				got, err := c.ResolveDraftMailbox()
				if (err != nil) != (tc.selected == "") || got.Name != tc.selected || got.AmbiguousLegacyID != (len(tc.candidates) > 1) || !slices.Equal(got.LegacyCandidates, tc.candidates) {
					b.Fatalf("got %+v err=%v", got, err)
				}
			}
		})
	}
	b.Run("pinned", func(b *testing.B) {
		c := IMAPClient{r: bufio.NewReader(strings.NewReader(role + "A0000 OK listed\r\n")), w: bufio.NewWriter(io.Discard)}
		if _, err := c.ResolveDraftMailbox(); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		for b.Loop() {
			name, err := c.DraftMailboxName()
			if err != nil || name != "Brouillons" {
				b.Fatal(name, err)
			}
		}
	})
}
