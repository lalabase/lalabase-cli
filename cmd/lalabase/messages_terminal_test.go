//go:build linux || darwin

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lalabase/lalabase-cli/internal/inboxfixture"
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
			toAllMessages(t, c, width)
			c.act(t, keyEnter, width, "> Angebot Relaunch", "All organisations › Messages · page 1 of 2",
				"Hier ist es.", "Passt dir Donnerstag für die Durchsicht?", "2 new")
			// Without a title the names stand in, the person's own aside.
			c.act(t, keyDown+keyDown, width, "> Ben Berger", "Anna Albers (you)", "Wann passt dir der Termin?")
			c.act(t, keyDown+keyDown, width, "Mallory", "voice.pdf", "1 new")
			c.act(t, "]", width, "> Conversation 26", "All organisations › Messages · page 2 of 2")
			c.act(t, "R", width, "> Conversation 26")
			c.act(t, keyEsc, width, unreadCount(width, 4), "enter open messages")
			c.moveTo(t, keyDown, width, "Nordlicht GmbH", "Messages", 3)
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
			// The first is the start's, for the counts (N9).
			if want := []string{"<nil> 1", "<nil> 1", "<nil> 2", "<nil> 2", orgA + " 1", inboxfixture.OrgB + " 1"}; !slices.Equal(pages, want) {
				t.Fatalf("the conversations were read as %q, want %q", pages, want)
			}
			noConversationOnDisk(t, home)
		})
	}
}

// Reading a conversation (N2a) through a real terminal, at 80 and 120
// columns: the pane shows the one the cursor rests on (N8), from its end, and
// marks nothing; Enter goes into it. With a
// file, a system entry, a name and a file name that try to reach the
// terminal, and a conversation longer than its newest page, whose older posts
// page up brings (N2b). Ctrl-R reads what is new, Esc goes back to the list. Each is
// marked as read once its newest message was in sight (N3). No word of a message
// is on the disk.
func TestPTYConversationFlow(t *testing.T) {
	t.Parallel()

	for _, width := range []uint16{80, 120} {
		t.Run(fmt.Sprintf("%d", width), func(t *testing.T) {
			f, url := fixtureServer(t, inboxfixture.Normal)
			home := t.TempDir()
			c := startDisk(t, inboxfixture.Normal, width, url, home)
			toAllMessages(t, c, width)
			c.act(t, keyEnter, width, "> Angebot Relaunch", "2 new", "Hier ist es.", "test_document.pdf", "Passt dir Donnerstag für die Durchsicht?", "enter open")
			if reads := conversationReads(f); reads["conversations.show"] != 1 || reads["conversations.posts"] != 1 || reads["conversations.read"] != 0 {
				t.Fatalf("the preview read %v", reads)
			}
			c.act(t, keyEnter, width, "Hier ist es.", "test_document.pdf", "Anna Albers (you)", "Passt dir Donnerstag für die Durchsicht?", "esc list")
			// It was read (N3): the count goes, what was new stays marked until
			// Ctrl-R reads the conversation again.
			c.expect(t, "the line of what is new", width, "2 new")
			if err := c.until("the read mark and the counts after it", readyLimit, func() bool {
				reads := conversationReads(f)
				return reads["conversations.read"] == 1 && reads["conversations.list"] == 3
			}); err != nil {
				t.Fatal(err)
			}
			from := c.screen(24, int(width))
			if err := c.send(keyCtrlR); err != nil {
				t.Fatal(err)
			}
			if err := c.until("the line gone", readyLimit, func() bool {
				return !slices.Equal(c.screen(24, int(width)), from) && !c.screenShows(width, "2 new")
			}); err != nil {
				t.Fatalf("%v\n%s", err, strings.Join(c.screen(24, int(width)), "\n"))
			}
			// Its two reads reach the server before Down drops the conversation
			// and cancels what of them is still queued.
			if err := c.until("the reads of ctrl+r", readyLimit, func() bool {
				reads := conversationReads(f)
				return reads["conversations.show"] == 2 && reads["conversations.posts"] == 2
			}); err != nil {
				t.Fatal(err)
			}
			c.act(t, keyEsc, width, "> Angebot Relaunch", "enter open")
			c.act(t, keyEsc, width, "Messages", "enter open messages")
			c.expect(t, "the counts after the mark", width, unreadCount(width, 3))
			c.act(t, keyEsc, width, "> Angebot Relaunch", "esc organisations")
			c.act(t, keyDown, width, "> Übergabe", "1 new", "Anna Albers removed somebody.")
			c.act(t, keyEnter, width, "Ich übernehme ab Montag.", "Anna Albers removed somebody.", "esc list")
			c.act(t, keyEsc, width, "> Übergabe", "enter open")
			c.act(t, keyDown+keyDown+keyDown, width, "1 new", "Mallory", "voice.pdf", "enter open")
			c.act(t, keyEnter, width, "voice.pdf", "added", "esc list")
			c.act(t, keyEsc, width, "Mallory", "enter open")
			c.act(t, keyDown+keyDown, width, "> Conversation 7", "The last word of conversation 7.", "enter open")
			// The newest page opens at its end: the last word is in sight, the
			// first of the page is not.
			c.act(t, keyEnter, width, "The last word of conversation 7.", "Message 69 of a long", "esc list")
			if c.screenShows(width, "Message 41 of a long") {
				t.Fatal("the long conversation opened at the start of its page")
			}
			// Page up to its top, and once more reads the page before (N2b).
			for !c.screenShows(width, "Older messages: ctrl+u at the top.") {
				from := c.screen(24, int(width))
				if err := c.send(keyCtrlU); err != nil {
					t.Fatal(err)
				}
				if err := c.until("the page above", readyLimit, func() bool { return !slices.Equal(c.screen(24, int(width)), from) }); err != nil {
					t.Fatalf("%v\n%s", err, strings.Join(from, "\n"))
				}
			}
			c.expect(t, "the top of the page", width, "Older messages: ctrl+u at the top.", "Message 41 of a long")
			c.act(t, keyCtrlU, width, "Message 40 of a long", "Message 41 of a long")
			// Somebody writes: Ctrl-R says that it is below, Enter goes there.
			f.Say(inboxfixture.LongConversation, "Written just now.")
			c.act(t, keyCtrlR, width, "New messages below.", "Message 41 of a long")
			c.act(t, keyEsc, width, "> Conversation 7", "enter open")
			c.act(t, keyEnter, width, "1 new", "Written just now.")
			if err := c.until("the mark of the new message", readyLimit, func() bool { return conversationReads(f)["conversations.read"] == 4 }); err != nil {
				t.Fatal(err)
			}
			// The mark takes the inbox out of the memory and reads its counts
			// again; until they land they are "?". q before that would leave
			// no inbox on the disk.
			if err := c.until("the inbox read after the mark", readyLimit, func() bool { return inboxReadAfterMarks(f, 4) }); err != nil {
				t.Fatal(err)
			}
			c.act(t, keyEsc, width, "> Conversation 7", "enter open")
			c.act(t, keyEsc, width, "enter open messages", "32", "29")
			if err := c.send("q"); err != nil {
				t.Fatal(err)
			}
			c.finish(t, 0)
			out := c.bytes()
			if err := terminalOutputError(out); err != nil {
				t.Fatalf("%v\n%q", err, out)
			}
			for _, bad := range []string{"\x1b[31mred", "\x1b]52", "\x1b]0;owned", "\x1b[2Jthis", "\x1b[2Jvoice", "\u202e"} {
				if strings.Contains(out, bad) {
					t.Fatalf("%q from a conversation reached the terminal", bad)
				}
			}
			// One mark for each newest post seen with something in it to read:
			// #1, #2, #5, and the message that came to #7.
			var marks []string
			for _, r := range f.Requests() {
				if r.Route == "conversations.read" {
					marks = append(marks, fmt.Sprintf("%v %d", r.Args["id"], r.Status))
				}
			}
			var want []string
			for _, n := range []int{1, 2, 5, inboxfixture.LongConversation} {
				want = append(want, inboxfixture.ConversationID(n)+" 200")
			}
			if !slices.Equal(marks, want) {
				t.Fatalf("marked %q, want %q", marks, want)
			}
			// Two reads for each conversation and for each refresh, one for the
			// older page: going in reads again nothing its preview read. The
			// rows passed are left out: on a slow machine the cursor rests on
			// one for the pause that brings its preview. That a row passed is
			// not read is pinned with the test's own clock in internal/ui.
			passed := []string{inboxfixture.ConversationID(3), inboxfixture.ConversationID(4), inboxfixture.ConversationID(6)}
			reads := map[string]int{}
			for _, r := range f.Requests() {
				if !slices.Contains(passed, fmt.Sprint(r.Args["id"])) {
					reads[r.Route]++
				}
			}
			if reads["conversations.show"] != 6 || reads["conversations.posts"] != 7 {
				t.Fatalf("the looks at the conversations read %v", reads)
			}
			var beside []string
			for _, r := range f.Requests() {
				if r.Args["before"] != nil || r.Args["after"] != nil {
					beside = append(beside, fmt.Sprintf("before %v after %v", r.Args["before"], r.Args["after"]))
				}
			}
			if want := []string{"before <nil> after 4", "before 41 after <nil>", "before <nil> after 70"}; !slices.Equal(beside, want) {
				t.Fatalf("the pages beside: %q, want %q", beside, want)
			}
			noConversationOnDisk(t, home, "Hier ist es", "test_document", "Montag", "long conversation", "voice", "just now")
		})
	}
}

// A reply (N4) through a real terminal, at 80 and 120 columns: the field has the
// keys as soon as the conversation has the focus (N10), by Enter and by the
// arrow; a text left with esc is still there, a new line and a paste send
// nothing, Enter does, and the message stands at the end of the pane. One
// message, as written, with the newest one seen; neither it nor what is left in
// the field is on the disk.
func TestPTYReply(t *testing.T) {
	t.Parallel()

	for _, width := range []uint16{80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			f, url := fixtureServer(t, inboxfixture.Normal)
			home := t.TempDir()
			c := startDisk(t, inboxfixture.Normal, width, url, home)
			openOffer(t, c, width)
			c.act(t, "q: Ja, das", width, "q: Ja, das"+boxCaret)
			c.act(t, keyEsc, width, "> Angebot Relaunch", "enter open")
			c.act(t, keyRight, width, "q: Ja, das"+boxCaret, offerReply)
			c.act(t, keyCtrlJ+pasteStart+"passt\rgut."+pasteEnd, width, "passt", "gut."+boxCaret)
			if err := c.send(keyEnter); err != nil {
				t.Fatal(err)
			}
			c.expect(t, "the message in the pane", width, "Reply sent in Angebot Relaunch", "q: Ja, das", "gut.", emptyField)
			c.act(t, "UNSENT", width, "UNSENT"+boxCaret)
			c.act(t, keyEsc, width, "> Angebot Relaunch", "You: q: Ja,", "enter open")
			// The mark and the reply take the inbox out of the memory; q before
			// it is read again would leave none on the disk.
			if err := c.until("the inbox read after the reply", readyLimit, func() bool { return inboxReadAfterMarks(f, 1) }); err != nil {
				t.Fatal(err)
			}
			c.act(t, keyEsc, width, "enter open messages", "32", "29")
			c.quit(t)
			sent := repliesOf(f)
			if len(sent) != 1 || sent[0].Status != 201 || sent[0].Args["body"] != "q: Ja, das\npasst\ngut." || sent[0].Args["seen_up_to"] != lastOfRecorded {
				t.Fatalf("sent %+v", sent)
			}
			if err := terminalOutputError(c.bytes()); err != nil {
				t.Fatal(err)
			}
			noConversationOnDisk(t, home, "Ja, das", "passt", "UNSENT")
		})
	}
}

// The answer to a reply is lost: the text is back in the field, the conversation
// is read and shows the message, and nothing sends it a second time.
func TestPTYReplyWithoutAnAnswer(t *testing.T) {
	t.Parallel()

	f, url := fixtureServer(t, inboxfixture.Lost)
	c := startDisk(t, inboxfixture.Lost, 120, url, t.TempDir())
	openOffer(t, c, 120)
	c.act(t, "Nur einmal.", 120, "Nur einmal."+boxCaret)
	c.act(t, keyEnter, 120, "Not clear whether it was sent; check the conversation above", "Nur einmal."+boxCaret)
	c.act(t, keyEsc, 120, "> Angebot Relaunch", "Nur einmal.", "enter open")
	c.act(t, keyRight, 120, "Nur einmal."+boxCaret, offerReply)
	c.act(t, keyEsc, 120, "enter open")
	c.quit(t)
	if sent := repliesOf(f); len(sent) != 1 || sent[0].Status != 0 {
		t.Fatalf("sent %+v", sent)
	}
	written := 0
	for _, m := range f.Mutations() {
		if m.Kind == inboxfixture.MutationReply {
			written++
		}
	}
	if written != 1 {
		t.Fatalf("%d messages written", written)
	}
}

const (
	// offerReply and emptyField are the field of a conversation with the keys.
	offerReply, emptyField = "enter send", boxCaret + "Write a message…"
	// lastOfRecorded is the newest message of the first conversation.
	lastOfRecorded = "00000000-0000-4000-8000-000000000134"
)

// An inbox row about a conversation (N5) through a real terminal, at 80 and 120
// columns: Enter opens the conversation, Esc goes back to the inbox, which has
// one row less, since what was read there is read here too.
func TestPTYTheInboxRowOfAConversation(t *testing.T) {
	t.Parallel()

	const row = "> 2 neue Nachrichten"
	for _, width := range []uint16{80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			f, url := fixtureServer(t, inboxfixture.Normal)
			home := t.TempDir()
			c := startDisk(t, inboxfixture.Normal, width, url, home)
			openInboxA(t, c, width)
			c.act(t, strings.Repeat(keyDown, inboxfixture.RowConversation-1), width, row, "enter open")
			c.act(t, keyEnter, width, "Hier ist es.", "Passt dir Donnerstag für die Durchsicht?", offerReply, "esc notifications")
			if err := c.until("the inbox read after the mark", readyLimit, func() bool { return inboxReadAfterMarks(f, 1) }); err != nil {
				t.Fatal(err)
			}
			c.act(t, keyEsc, width, "Nordlicht GmbH › Notifications · page 1 of 2", "enter details")
			c.rowGone(t, width, "2 neue Nachrichten")
			c.act(t, keyEsc, width, "enter open notifications", "32", "29", unreadCount(width, 3))
			c.quit(t)
			if err := terminalOutputError(c.bytes()); err != nil {
				t.Fatal(err)
			}
			// The list may land while the mark is out; then what the conversation
			// is gets read once more.
			if reads := conversationReads(f); reads["conversations.show"] > 2 || reads["conversations.posts"] != 1 || reads["conversations.read"] != 1 {
				t.Errorf("one look read %v", reads)
			}
			noConversationOnDisk(t, home, "Hier ist es", "test_document")
		})
	}
}

// openOffer goes into the first conversation.
func openOffer(t *testing.T, c *terminalProcess, width uint16) {
	t.Helper()
	toAllMessages(t, c, width)
	c.act(t, keyEnter, width, "> Angebot Relaunch", "enter open")
	c.act(t, keyEnter, width, "Hier ist es.", offerReply, emptyField)
}

// toAllMessages moves the cursor to the messages of all organisations once
// the start's list of them answered (N9): opened while that read is out, the
// list shares its request, and the requests the tests count are one fewer.
func toAllMessages(t *testing.T, c *terminalProcess, width uint16) {
	t.Helper()
	c.expect(t, "the counts of messages", width, unreadCount(width, 4))
	c.moveTo(t, keyDown, width, "All organisations", "Messages", 1)
}

// repliesOf are the replies the fixture was asked to write.
func repliesOf(f *inboxfixture.Fixture) []inboxfixture.Request {
	var out []inboxfixture.Request
	for _, r := range f.Requests() {
		if r.Route == "conversations.post" {
			out = append(out, r)
		}
	}
	return out
}

// unreadCount is the chooser's entry of the messages with n unread
// conversations.
func unreadCount(width uint16, n int) string {
	if width == 120 {
		return fmt.Sprintf("Messages         %d", n)
	}
	return fmt.Sprintf("Messages               %d", n)
}

// inboxReadAfterMarks: the fixture was asked for the inbox after the n-th read
// mark.
func inboxReadAfterMarks(f *inboxfixture.Fixture, n int) bool {
	marks := 0
	for _, r := range f.Requests() {
		if r.Route == "conversations.read" {
			marks++
		}
		if marks == n && r.Tool == "list_notifications" {
			return true
		}
	}
	return false
}

// conversationReads counts the fixture's reads of conversations by route.
func conversationReads(f *inboxfixture.Fixture) map[string]int {
	reads := map[string]int{}
	for _, r := range f.Requests() {
		if strings.HasPrefix(r.Route, "conversations.") {
			reads[r.Route]++
		}
	}
	return reads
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
