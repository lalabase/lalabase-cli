//go:build linux || darwin

package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/lalabase/lalabase-cli/internal/inboxfixture"
)

// The people of all organisations (P1) and the card of one (P2) through a real
// terminal, at 80 and 120 columns: the list, a search, the card the pane shows
// and the one Enter goes into, one that tries to reach the terminal, the way
// back. No word of a person is on the disk.
func TestPTYPeopleFlow(t *testing.T) {
	t.Parallel()

	for _, width := range []uint16{80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			f, url := fixtureServer(t, inboxfixture.Normal)
			home := t.TempDir()
			c := startDisk(t, inboxfixture.Normal, width, url, home)
			c.expect(t, "the directory and the counters", width, "All organisations", "Nordlicht GmbH", "33", "30")
			c.moveTo(t, keyDown, width, "All organisations", "People", 2)
			// The card of the first row comes after the pause, without a key.
			c.act(t, keyEnter, width, "> Anna Albers", "All organisations › People · page 1 of 2", "Phone: +49 30 5550100", "enter open")
			c.act(t, keyEnter, width, "Email: anna@suedwind.example", "Lager: Kiefernweg 3", "Notes from Nordlicht GmbH", "Speaks French.", "esc list")
			c.act(t, keyEsc, width, "> Anna Albers", "enter open")
			c.act(t, keyDown+keyDown, width, "Mallory", "Room 3", "second line")
			c.act(t, "]", width, "> Person 26", "page 2 of 2")
			c.act(t, "/", width, "Search: ")
			c.act(t, "bert"+keyEnter, width, "> Bert", "enter open")
			c.act(t, keyEnter, width, "Contact · Nordlicht GmbH", "esc list")
			c.act(t, keyEsc, width, "> Bert", "enter open")
			c.act(t, keyEsc, width, "enter open people")
			c.quit(t)
			out := c.bytes()
			if err := terminalOutputError(out); err != nil {
				t.Fatalf("%v\n%q", err, out)
			}
			for _, bad := range []string{"\x1b[2JSales", "Desk\x1b[31m", "First line\x1b", "\u202e"} {
				if strings.Contains(out, bad) {
					t.Fatalf("%q of a person reached the terminal", bad)
				}
			}
			var cards []string
			for _, r := range f.Requests() {
				if r.Route == "all_people.show" {
					cards = append(cards, fmt.Sprintf("%v %d", r.Args["id"], r.Status))
				}
			}
			var want []string
			for _, n := range []int{1, 3} {
				want = append(want, inboxfixture.PersonID(n)+" 200")
			}
			// Going into a card its preview read reads nothing again; the preview
			// of a row left at once may or may not have gone out.
			if n := len(cards); n < 3 || !slices.Equal(cards[:2], want) || cards[n-1] != inboxfixture.PersonID(2)+" 200" {
				t.Fatalf("the cards read: %q", cards)
			}
			noConversationOnDisk(t, home, "5550100", "Kiefernweg", "French", "all_people")
		})
	}
}
