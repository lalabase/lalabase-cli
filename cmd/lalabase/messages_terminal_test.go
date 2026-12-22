//go:build linux || darwin

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gboyke/lalabase-cli/internal/inboxfixture"
)

// The messages section (N1) through a real terminal, against the loopback
// fixture: the conversations of all organisations and of one, a page
// change, a title and a name that try to reach the terminal, an
// organisation without a conversation, the refresh, the way back, at 80
// and 120 columns. The disk cache of the run holds the inbox and no word of
// a conversation.
func TestPTYMessagesFlow(t *testing.T) {
	t.Parallel()

	for _, width := range []uint16{80, 120} {
		t.Run(fmt.Sprintf("%d", width), func(t *testing.T) {
			f, url := fixtureServer(t, inboxfixture.Normal)
			home := t.TempDir()
			c := startDisk(t, inboxfixture.Normal, width, url, home)
			c.expect(t, "the directory and the counters", width, "All organisations", "Nordlicht GmbH", "Südwind AG", "33", "30")
			c.moveTo(t, keyDown, width, "All organisations", "Messages", 1)
			c.act(t, keyEnter, width, "> Angebot Relaunch", "All organisations › Messages · page 1 of 2",
				"Title: Angebot Relaunch", "People: Ben Berger, Anna Albers (you)", "Unread messages: 2", "Ben Berger: Passt dir Donnerstag")
			// Without a title the names stand in, the person's own aside.
			c.act(t, keyDown+keyDown, width, "> Ben Berger", "You: Wann passt dir der Termin?")
			c.act(t, keyDown+keyDown, width, "Mallory", "Unread messages: 1")
			c.act(t, "]", width, "> Conversation 26", "All organisations › Messages · page 2 of 2")
			c.act(t, "R", width, "> Conversation 26")
			// The list told every organisation's count.
			count := "Messages               4"
			if width == 120 {
				count = "Messages         4"
			}
			c.act(t, keyEsc, width, count, "enter open messages")
			c.moveTo(t, keyDown, width, "Nordlicht GmbH", "Messages", 2)
			c.act(t, keyEnter, width, "> Angebot Relaunch", "Nordlicht GmbH › Messages · page 1 of 2")
			c.act(t, keyEsc, width, "enter open messages")
			c.moveTo(t, keyDown, width, "Südwind AG", "Messages", 4)
			c.act(t, keyEnter, width, "No conversations.", "Südwind AG › Messages")
			if err := c.send("q"); err != nil {
				t.Fatal(err)
			}
			c.finish(t, 0)
			out := c.bytes()
			if err := terminalOutputError(out); err != nil {
				t.Fatalf("%v\n%q", err, out)
			}
			for _, bad := range []string{"\x1b[31mred", "\x1b]52", "\x1b]0;owned", "\x1b[2Jthis", "\u202e"} {
				if strings.Contains(out, bad) {
					t.Fatalf("%q from a conversation reached the terminal", bad)
				}
			}
			var pages []string
			for _, r := range f.Requests() {
				if r.Route == "conversations.list" {
					pages = append(pages, fmt.Sprintf("%v %v", r.Args["organisation_ids[]"], r.Args["page"]))
				}
			}
			if want := []string{"<nil> 1", "<nil> 2", "<nil> 2", orgA + " 1", inboxfixture.OrgB + " 1"}; !slices.Equal(pages, want) {
				t.Fatalf("the conversations were read as %q, want %q", pages, want)
			}
			noConversationOnDisk(t, home)
		})
	}
}

// noConversationOnDisk fails when a file under the run's home holds a word
// of a conversation; the inbox beside them must be there, so the run did
// write.
func noConversationOnDisk(t *testing.T, home string, words ...string) {
	t.Helper()
	words = append(words, "Angebot Relaunch", "Donnerstag", "Wann passt", "Mallory", "Conversation 26", "last word", "conversations")
	inbox := false
	if err := filepath.WalkDir(home, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path) //nolint:gosec // the test's own directory
		if err != nil {
			return err
		}
		inbox = inbox || strings.Contains(string(raw), "Benachrichtigung")
		for _, word := range words {
			if strings.Contains(string(raw), word) {
				t.Errorf("%s holds %q", filepath.Base(path), word)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !inbox {
		t.Error("the run wrote no inbox to the disk: nothing is proven")
	}
}
