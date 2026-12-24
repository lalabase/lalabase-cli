package ui

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/present"
	"github.com/lalabase/lalabase-cli/internal/transport"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
	"github.com/lalabase/lalabase-cli/internal/uitext"
)

// N10: the field of the next message at the foot of a conversation. What
// becomes of a text sent has conversation_reply_test.go; these pin the field,
// its keys and its place.

// newField is a conversation of n messages with the focus in it.
func newField(t *testing.T, n int) *harness {
	t.Helper()
	h := newReadingHarness(t)
	h.f.setTalk(nil, longTalk(n))
	h.openTalk(orgA, talkOffer)
	return h
}

// caret is the character the field draws its caret as.
func caret() string { return uitext.Inline(uitext.DialogCaret).String() }

// The field has the keys as soon as the pane has the focus, by Enter and by the
// arrow, before the conversation is read: q is the first letter of a message
// then. Nothing goes out before the read.
func TestTheFieldHasTheKeysAtOnce(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"enter", "right"} {
		h := newReadingHarness(t)
		h.openMessages(orgA)
		h.m.app.messages.selected = talkOffer
		reads := h.press(key)
		if h.m.focus != view.Object || !h.m.composing() {
			t.Fatalf("%s: focus %d, %s", key, h.m.focus, h.helpText())
		}
		h.typeText("quick")
		if h.written() != "quick" || !slices.Contains(h.foot(), "quick"+caret()) {
			t.Fatalf("%s: the field %q, drawn %q", key, h.written(), h.foot())
		}
		if h.press("enter") != nil || h.fieldLine() != "Not sent; the conversation is not read yet" || h.written() != "quick" {
			t.Fatalf("%s: before the read: line %q, the field %q", key, h.fieldLine(), h.written())
		}
		h.drive(reads)
		h.drive(h.press("enter"))
		if calls := h.f.replies(); len(calls) != 1 || calls[0].body != "quick" || h.fieldLine() != "" {
			t.Errorf("%s: calls %+v, line %q", key, calls, h.fieldLine())
		}
	}
}

// Beside the list the field stands there with what is in it, without a caret,
// and the list has its keys.
func TestTheFieldBesideTheList(t *testing.T) {
	t.Parallel()

	h := newField(t, 3)
	if got := h.foot(); !slices.Equal(got, []string{caret() + "Write a message…"}) {
		t.Fatalf("empty, with the keys: %q", got)
	}
	h.typeText("Hello")
	h.drive(h.press("esc"))
	h.feed(tea.PasteMsg{Content: "pasted"})
	h.press("x")
	if got := h.foot(); h.m.focus != view.List || !slices.Equal(got, []string{"Hello "}) || h.written() != "Hello" || !h.offers(Quit) {
		t.Fatalf("focus %d, %q: %s", h.m.focus, got, h.helpText())
	}
	h.drive(h.press("right"))
	h.typeText("!")
	if h.written() != "Hello!" {
		t.Errorf("back in it: %q", h.written())
	}
}

// Every letter is text, whatever it does elsewhere, and the keys of a dialog's
// field move and delete in it.
func TestTheKeysOfTheField(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		keys []string
		want string
	}{
		"letters that act elsewhere": {strings.Split("qkRwuxbrAnN/[]?", ""), "qkRwuxbrAnN/[]?"},
		"a space":                    {[]string{"a", " ", "b"}, "a b"},
		"new lines":                  {[]string{"a", "shift+enter", "b", "alt+enter", "c", "ctrl+j", "d"}, "a\nb\nc\nd"},
		"deleting":                   {[]string{"a", "b", "backspace"}, "a"},
		"the caret":                  {[]string{"b", "left", "a", "right", "c", "home", "x", "end", "y"}, "xabcy"},
		"between the lines":          {[]string{"a", "ctrl+j", "b", "up", "x", "down", "y"}, "ax\nby"},
	} {
		h := newField(t, 40)
		top, _ := h.paneTop()
		for _, k := range c.keys {
			if cmd := h.press(k); cmd != nil {
				t.Errorf("%s: %q made a command", name, k)
			}
		}
		now, _ := h.paneTop()
		if h.written() != c.want || h.m.focus != view.Object || now < top || len(h.f.replies()) != 0 {
			t.Errorf("%s: %q, focus %d, top %d, was %d", name, h.written(), h.m.focus, now, top)
		}
	}
}

// Enter and Ctrl-S send. A new line is Shift-Enter where the terminal tells the
// two apart, and the help names the key that does it.
func TestTheKeysThatSendAndBreakTheLine(t *testing.T) {
	t.Parallel()

	h := newField(t, 3)
	for i, k := range []string{"enter", "ctrl+s"} {
		h.typeText("Yes.")
		h.drive(h.press(k))
		if n := len(h.f.replies()); n != i+1 || h.written() != "" {
			t.Errorf("%s: sent %d times, the field %q", k, n, h.written())
		}
	}
	if h.press("enter") != nil || h.fieldLine() != "" {
		t.Errorf("an empty field: line %q", h.fieldLine())
	}
	h.typeText("  ")
	if h.press("enter") != nil || len(h.f.replies()) != 2 {
		t.Error("blanks were sent")
	}
	if help := h.helpText(); !strings.Contains(help, "ctrl+j new line") || !strings.Contains(help, "enter send") {
		t.Errorf("help %q", help)
	}
	h.feed(tea.KeyboardEnhancementsMsg{Flags: 1})
	if help := h.helpText(); !strings.Contains(help, "shift+enter new line") || strings.Contains(help, "ctrl+j") {
		t.Errorf("help of a terminal that tells them apart: %q", help)
	}
}

// A paste is text with its lines, and sends nothing.
func TestAPasteIntoTheField(t *testing.T) {
	t.Parallel()

	h := newField(t, 3)
	if cmds := h.feed(tea.PasteMsg{Content: "one\r\ntwo\n\x1b[31mred\n"}); len(cmds) != 0 || !strings.HasPrefix(h.written(), "one\ntwo\n") || !strings.HasSuffix(h.written(), "red\n") {
		t.Fatalf("%d commands, the field %q", len(cmds), h.written())
	}
	assertViewSafe(t, h.m.View().Content)
}

// A message takes 1000 characters, typed or pasted, and goes out whole. What
// comes back from one that was not sent is never cut, however much was written
// since: the field holds both, takes nothing more, and sends once it is short
// enough again.
func TestAMessageTakesAThousandCharacters(t *testing.T) {
	t.Parallel()

	h := newField(t, 3)
	h.feed(tea.PasteMsg{Content: strings.Repeat("\u00e4", 999)})
	h.typeText("b")
	if utf8.RuneCountInString(h.written()) != 1000 || h.fieldLine() != "" {
		t.Fatalf("%d characters, line %q", utf8.RuneCountInString(h.written()), h.fieldLine())
	}
	for name, more := range map[string]func(){"typed": func() { h.typeText("c") }, "pasted": func() { h.feed(tea.PasteMsg{Content: "cc"}) }} {
		if more(); utf8.RuneCountInString(h.written()) != 1000 || h.fieldLine() != "Text cut at 1000 characters" {
			t.Fatalf("%s: %d characters, line %q", name, utf8.RuneCountInString(h.written()), h.fieldLine())
		}
		if h.press("left"); h.fieldLine() != "" {
			t.Fatalf("%s: after a key: line %q", name, h.fieldLine())
		}
		h.press("end")
	}
	h.f.answerReplies(func() transport.Answer { return transport.Answer{Class: transport.NoAccess, Status: 403, Sent: true} }, false)
	first := h.written()
	out := h.press("enter")
	h.typeText("since")
	h.press("left")
	h.drive(out)
	if h.written() != first+"\nsince" || !strings.Contains(strings.Join(h.foot(), "\n"), "sinc"+caret()+"e") {
		t.Fatalf("%d characters came back: %q", utf8.RuneCountInString(h.written()), h.foot())
	}
	h.typeText("x")
	if h.written() != first+"\nsince" {
		t.Fatal("it took more")
	}
	h.f.answerReplies(nil, false)
	if h.again() != nil || h.fieldLine() != "Not sent; 1006 characters, at most 1000" || h.written() != first+"\nsince" {
		t.Fatalf("too long: line %q", h.fieldLine())
	}
	h.press("end")
	for range 6 {
		h.press("backspace")
	}
	h.drive(h.press("enter"))
	if calls := h.f.replies(); len(calls) != 2 || calls[0].body != first || calls[1].body != first || h.written() != "" {
		t.Errorf("sent %d times, the field has %d characters", len(calls), utf8.RuneCountInString(h.written()))
	}
}

// Each conversation has its own text, which stays while the person is
// elsewhere.
func TestEachConversationKeepsItsText(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	h.typeText("for the offer")
	h.drive(h.press("esc"))
	h.m.app.messages.selected = talkRound
	h.drive(h.press("enter"))
	if h.written() != "" {
		t.Fatalf("another one has %q", h.written())
	}
	h.typeText("for the round")
	h.drive(h.choose(orgA))
	h.openTalk(orgA, talkOffer)
	if h.written() != "for the offer" {
		t.Errorf("back in the first: %q", h.written())
	}
	h.openTalk(orgA, talkRound)
	if h.written() != "for the round" {
		t.Errorf("back in the second: %q", h.written())
	}
}

// The Enter that opens a conversation may be held or bounce: a text left in the
// field does not go out with it.
func TestTheEnterThatOpensSendsNothing(t *testing.T) {
	t.Parallel()

	again := func(t *testing.T) *harness {
		h := newField(t, 3)
		h.typeText("Left here.")
		h.drive(h.press("esc"))
		h.drive(h.press("enter"))
		return h
	}
	h := again(t)
	for range 20 {
		h.now = h.now.Add(samePress / 2)
		h.drive(h.press("enter"))
	}
	if n := len(h.f.replies()); n != 0 || h.written() != "Left here." {
		t.Fatalf("a held key sent %d times, the field %q", n, h.written())
	}
	h.now = h.now.Add(samePress)
	h.drive(h.press("enter"))
	if n := len(h.f.replies()); n != 1 {
		t.Errorf("a press of its own sent %d times", n)
	}
	for name, before := range map[string]func(h *harness){
		"a key":       func(h *harness) { h.press("end") },
		"a character": func(h *harness) { h.typeText("!") },
		"a paste":     func(h *harness) { h.feed(tea.PasteMsg{Content: "!"}) },
	} {
		h := again(t)
		before(h)
		h.drive(h.press("enter"))
		if n := len(h.f.replies()); n != 1 {
			t.Errorf("after %s: sent %d times", name, n)
		}
	}
}

// A text that comes back, or may be sent again since the conversation was read,
// does not go out with the Enter of somebody who waited for it to go.
func TestATextThatComesBackWaitsForAnEnterOfItsOwn(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]transport.Answer{
		"refused": {Class: transport.NoAccess, Status: 403, Sent: true},
		"unclear": replyLost,
	} {
		h := newField(t, 3)
		h.f.answerReplies(func() transport.Answer { return answer }, false)
		h.drive(h.reply("Once."))
		for range 5 {
			h.now = h.now.Add(samePress / 2)
			h.drive(h.press("enter"))
		}
		if n := len(h.f.replies()); n != 1 || h.written() != "Once." {
			t.Errorf("%s: a held key sent %d times, the field %q", name, n, h.written())
		}
		h.drive(h.again())
		if n := len(h.f.replies()); n != 2 {
			t.Errorf("%s: an Enter of its own: sent %d times", name, n)
		}
		// A read of the conversation later on is no such moment.
		h.drive(h.refresh())
		h.drive(h.press("enter"))
		if n := len(h.f.replies()); n != 3 {
			t.Errorf("%s: after a refresh: sent %d times", name, n)
		}
	}
}

// The read that says whether a message arrived may take its time: an Enter that
// meets its end sends nothing either.
func TestAnEnterThatMeetsTheReadBackSendsNothing(t *testing.T) {
	t.Parallel()

	h := newField(t, 3)
	h.f.answerReplies(func() transport.Answer { return replyLost }, false)
	after := h.feed(messages(t, h.reply("Once."))...)
	h.press("end")
	h.now = h.now.Add(2 * samePress)
	// While it is read, Enter sends nothing, and the field goes on saying so.
	if h.press("enter") != nil || h.fieldLine() != "Not clear whether it was sent; reading the conversation…" {
		t.Fatalf("an Enter while it is read: line %q", h.fieldLine())
	}
	h.drive(after...)
	h.drive(h.press("enter"))
	if n := len(h.f.replies()); n != 1 || h.written() != "Once." {
		t.Fatalf("sent %d times, the field %q", n, h.written())
	}
	h.drive(h.again())
	if n := len(h.f.replies()); n != 2 {
		t.Errorf("an Enter of its own: sent %d times", n)
	}
}

// What the field says of a text goes with the text.
func TestAnEmptiedFieldSaysNothing(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]transport.Answer{
		"refused": {Class: transport.NoAccess, Status: 403, Sent: true},
		"unclear": replyLost,
	} {
		h := newField(t, 3)
		h.f.answerReplies(func() transport.Answer { return answer }, false)
		h.drive(h.reply("No"))
		h.press("backspace")
		if h.fieldLine() == "" {
			t.Fatalf("%s: nothing said of %q", name, h.written())
		}
		h.press("backspace")
		if h.fieldLine() != "" || !slices.Equal(h.foot(), []string{caret() + "Write a message…"}) {
			t.Errorf("%s: the field %q", name, h.foot())
		}
		h.typeText("x")
		if name == "refused" && h.fieldLine() != "" {
			t.Errorf("%s: said of another text: %q", name, h.fieldLine())
		}
	}
}

// Tab goes from the field to the files and back. While one is marked Enter opens
// it and the field has no caret; who writes on is in the field again.
func TestTabGoesBetweenTheFieldAndTheFiles(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	f := h.withLauncher()
	h.openTalk(orgA, talkOffer)
	h.typeText("Yes.")
	if got := h.tabTo(); got != "test_document.pdf" || !h.entersFile() || strings.Contains(strings.Join(h.foot(), ""), caret()) {
		t.Fatalf("marked %q, the field %q: %s", got, h.foot(), h.helpText())
	}
	h.drive(h.press("enter"))
	if len(f.opened()) != 1 || len(h.f.replies()) != 0 {
		t.Fatalf("%d files opened, %d messages sent", len(f.opened()), len(h.f.replies()))
	}
	if got := h.tabTo(); got != "" || h.entersFile() || !slices.Contains(h.foot(), "Yes."+caret()) {
		t.Fatalf("back in the field: marked %q, %q", got, h.foot())
	}
	h.tabTo()
	h.typeText("!")
	if name, _ := h.marked(); name != "" || h.written() != "Yes.!" {
		t.Fatalf("writing on: marked %q, the field %q", name, h.written())
	}
	h.drive(h.press("enter"))
	if len(f.opened()) != 1 || len(h.f.replies()) != 1 {
		t.Errorf("%d files opened, %d messages sent", len(f.opened()), len(h.f.replies()))
	}
}

// While the marked file is on its way to the browser Enter is still about the
// file: it neither opens a second one nor sends the text in its place.
func TestAnEnterOnAFileOnItsWaySendsNothing(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	f := h.withLauncher()
	h.openTalk(orgA, talkOffer)
	h.typeText("Yes.")
	if got := h.tabTo(); got != "test_document.pdf" {
		t.Fatalf("marked %q", got)
	}
	opening := h.press("enter")
	h.now = h.now.Add(2 * samePress)
	h.drive(h.press("enter"))
	if len(h.f.replies()) != 0 || len(f.opened()) != 1 || h.written() != "Yes." || strings.Contains(strings.Join(h.foot(), ""), caret()) {
		t.Fatalf("%d messages sent, %d files opened, the field %q", len(h.f.replies()), len(f.opened()), h.foot())
	}
	h.drive(opening)
	h.drive(h.press("enter"))
	if len(h.f.replies()) != 0 || len(f.opened()) != 2 {
		t.Errorf("once it is open: %d messages sent, %d files opened", len(h.f.replies()), len(f.opened()))
	}
}

// The keys of the field stay where the field goes while the pane has the focus:
// in a conversation that turns out to take no message, and in one whose last
// letter was deleted there. A letter typed on does nothing; q does not quit.
func TestTheKeysStayWhereTheFieldGoes(t *testing.T) {
	t.Parallel()

	alone := func(h *harness) {
		head := recordedTalk(t).head("ok")
		head.State, head.ReadPosition = "alone", 4
		h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, nil)
	}
	quiet := func(name string, h *harness) {
		t.Helper()
		if len(h.foot()) != 0 || !h.m.composing() || h.offers(Quit) || h.offers(InsertText) || h.offers(Submit) || !strings.Contains(h.helpText(), "ctrl+r") {
			t.Fatalf("%s: the field %q: %s", name, h.foot(), h.helpText())
		}
		for _, k := range []string{"q", "k", "enter"} {
			if cmd := h.press(k); cmd != nil {
				t.Errorf("%s: %q made a command", name, k)
			}
		}
		h.feed(tea.PasteMsg{Content: "x"})
		if h.written() != "" || len(h.foot()) != 0 || len(h.f.replies()) != 0 || h.paneNotice() != "No reply possible; nobody else is here." {
			t.Errorf("%s: the field %q, notice %q", name, h.written(), h.paneNotice())
		}
	}

	h := newReadingHarness(t)
	alone(h)
	h.openMessages(orgA)
	h.m.app.messages.selected = talkOffer
	reads := h.press("enter")
	if !h.m.composing() || len(h.foot()) == 0 {
		t.Fatalf("before the read: the field %q", h.foot())
	}
	h.drive(reads)
	quiet("read after the open", h)

	h = newField(t, 3)
	h.typeText("Hi")
	alone(h)
	h.drive(h.refresh())
	if h.written() != "Hi" || len(h.foot()) == 0 {
		t.Fatalf("a text left: the field %q", h.foot())
	}
	h.press("backspace")
	h.press("backspace")
	quiet("the last letter deleted", h)
}

// aloneHead makes the conversation's head say that nobody else is in it.
func aloneHead(t *testing.T, h *harness) {
	t.Helper()
	head := recordedTalk(t).head("ok")
	head.State, head.ReadPosition, head.Unread = "alone", 70, 0
	h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, nil)
}

// A text on its way keeps its field, also where the conversation turns out to
// take no message meanwhile: the field says that it is being sent.
func TestATextOnItsWayKeepsItsField(t *testing.T) {
	t.Parallel()

	h := newField(t, 3)
	out := h.reply("Thursday.")
	aloneHead(t, h)
	h.drive(h.refresh())
	if got := h.foot(); len(got) != 2 || got[0] != "Sending…" {
		t.Fatalf("the field went while its text was on its way: %q", got)
	}
	h.drive(out)
	if len(h.f.replies()) != 1 {
		t.Errorf("sent %d times", len(h.f.replies()))
	}
}

// After an unclear reply was read back an Enter sends again; where that is
// refused, the field says why, not that the last one is unclear.
func TestARefusalAfterTheReadBackSaysWhy(t *testing.T) {
	t.Parallel()

	h := newField(t, 3)
	h.f.answerReplies(func() transport.Answer { return replyLost }, false)
	h.drive(h.reply("Once."))
	if h.written() != "Once." || h.fieldLine() != "Not clear whether it was sent; check the conversation above" {
		t.Fatalf("read back: the field %q, line %q", h.written(), h.fieldLine())
	}
	aloneHead(t, h)
	h.drive(h.refresh())
	if h.again() != nil || h.fieldLine() != "No reply possible; nobody else is here." || len(h.f.replies()) != 1 {
		t.Errorf("refused after the read back: line %q, sent %d times", h.fieldLine(), len(h.f.replies()))
	}
}

// Where no field stands, Tab goes round the files alone; there is no field to
// stop at between the last and the first.
func TestTabWithoutAFieldGoesRoundTheFiles(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.withLauncher()
	aloneHead(t, h)
	h.openTalk(orgA, talkOffer)
	first := h.tabTo()
	if first == "" || len(h.foot()) != 0 {
		t.Fatalf("marked %q, the field %q", first, h.foot())
	}
	for range 10 {
		got := h.tabTo()
		if got == "" {
			t.Fatal("Tab stopped at a field that is not there")
		}
		if got == first {
			return
		}
	}
	t.Fatal("Tab never came round")
}

// Where the keys are the field's the line of the older messages names their key
// there, also where no field stands.
func TestTheOlderMessagesNameTheKeyOfTheField(t *testing.T) {
	t.Parallel()

	for name, alone := range map[string]bool{"a field": false, "no field": true} {
		h := newReadingHarness(t)
		head := recordedTalk(t).head("ok")
		head.ReadPosition, head.Unread = 70, 0
		if alone {
			head.State = "alone"
		}
		h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, longTalk(70))
		h.openTalk(orgA, talkOffer)
		if !h.m.composing() || !slices.Contains(h.m.objectColumn().Wrapped, "Older messages: ctrl+u at the top.") {
			t.Errorf("%s: %q", name, h.m.objectColumn().Wrapped[:4])
		}
	}
}

// The arrows move in the text; where the caret cannot go they are the pane's:
// up and down scroll it, left in an empty field goes to the list.
func TestTheArrowsOfTheField(t *testing.T) {
	t.Parallel()

	h := newField(t, 40)
	h.typeText("ab")
	h.press("ctrl+j")
	h.typeText("cd")
	top, _ := h.paneTop()
	h.press("up")
	if now, _ := h.paneTop(); now != top || !slices.Contains(h.foot(), "ab"+caret()) {
		t.Fatalf("up in the text: the pane at %d, was %d, the field %q", now, top, h.foot())
	}
	h.press("up")
	if now, _ := h.paneTop(); now != top-1 {
		t.Errorf("up above the text: the pane at %d, was %d", now, top)
	}
	h.press("down")
	h.press("down")
	if now, _ := h.paneTop(); now != top {
		t.Errorf("down below the text: the pane at %d, was %d", now, top)
	}
	h.press("ctrl+u")
	if now, _ := h.paneTop(); now >= top-1 || h.written() != "ab\ncd" {
		t.Errorf("ctrl+u: the pane at %d, was %d, the field %q", now, top, h.written())
	}
	h.press("ctrl+d")
	if now, _ := h.paneTop(); now != top {
		t.Errorf("ctrl+d: the pane at %d, was %d", now, top)
	}
	for range 10 {
		h.press("left")
	}
	if h.m.focus != view.Object {
		t.Fatal("left went out of a text")
	}
	h = newField(t, 40)
	if h.drive(h.press("left")); h.m.focus != view.List {
		t.Errorf("left in an empty field: focus %d", h.m.focus)
	}
}

// The field grows with its text up to a part of the terminal, and the newest
// message stays in sight above it.
func TestTheFieldGrowsWithItsText(t *testing.T) {
	t.Parallel()

	// Six lines at most, as the reference says.
	for height, most := range map[int]int{12: 1, 16: 2, 24: 4, 40: 6, 80: 6} {
		h := newField(t, 40)
		h.feed(tea.WindowSizeMsg{Width: 100, Height: height})
		for i := range 9 {
			if want := min(i+1, most); len(h.foot()) != want {
				t.Errorf("height %d: %d lines for %d", height, len(h.foot()), i+1)
			}
			if sight := h.sight(); !strings.Contains(sight[len(sight)-1], "message 40") {
				t.Fatalf("height %d, line %d: the end is %q", height, i+1, sight)
			}
			if drawn := h.rendered(); !strings.Contains(drawn, caret()) || !strings.Contains(drawn, "message 40") {
				t.Fatalf("height %d, line %d:\n%s", height, i+1, drawn)
			}
			h.press("ctrl+j")
		}
	}
}

// A terminal too low for both shows the conversation alone, with the keys it has
// without a field; the text waits.
func TestATerminalTooLowForTheField(t *testing.T) {
	t.Parallel()

	h := newField(t, 40)
	h.typeText("Hello")
	h.feed(tea.WindowSizeMsg{Width: 100, Height: composerFrom - 1})
	if h.m.composing() || len(h.foot()) != 0 || !h.offers(Quit) || !strings.Contains(strings.Join(h.sight(), "\n"), "message 40") {
		t.Fatalf("the field %q: %s", h.foot(), h.helpText())
	}
	h.press("x")
	h.press("enter")
	h.feed(tea.WindowSizeMsg{Width: 100, Height: composerFrom})
	if h.written() != "Hello" || !h.m.composing() || len(h.f.replies()) != 0 {
		t.Errorf("the field %q, sent %d times", h.written(), len(h.f.replies()))
	}
	// Too narrow for anything the way out acts, and nothing is written unseen.
	h.feed(tea.WindowSizeMsg{Width: 20, Height: 24})
	h.typeText("x")
	h.feed(tea.PasteMsg{Content: "x"})
	h.press("enter")
	if h.written() != "Hello" || len(h.f.replies()) != 0 || h.offers(Submit) || !h.offers(Interrupt) || !h.offers(Back) {
		t.Errorf("too narrow: the field %q, sent %d times: %s", h.written(), len(h.f.replies()), h.helpText())
	}
}

// The field never takes the last of the conversation: where its help, at its
// longest, would leave no line of it, no field stands. From 40 columns and 12
// rows on there is always one, below 40 columns from 16 rows.
func TestTheFieldLeavesRoomForTheConversation(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.withLauncher()
	h.aboutTalks(talkOffer)
	h.drive(h.throughTheDoor(orgA, 0))
	h.m.shiftEnter = true
	h.feed(tea.WindowSizeMsg{Width: 40, Height: 14})
	for _, marked := range []bool{false, true} {
		if marked {
			h.press("tab")
		}
		help := h.helpText()
		for _, want := range []string{"shift+enter", "esc notifications", "tab ", "ctrl+u", "ctrl+o", "ctrl+r"} {
			if !strings.Contains(help, want) || h.m.fileMarked() != marked {
				t.Fatalf("not the longest help, %q is missing: %s", want, help)
			}
		}
		for height := 8; height <= 26; height++ {
			for width := 24; width <= 90; width++ {
				h.feed(tea.WindowSizeMsg{Width: width, Height: height})
				if h.m.composing() && h.m.small() {
					t.Errorf("%dx%d, file %v: the field leaves no line of the conversation", width, height, marked)
				}
				// The rule the reference names: 12 rows, 16 below 40 columns.
				if want := height >= 16 || width >= 40 && height >= 12; h.m.composing() != want {
					t.Errorf("%dx%d, file %v: field %v, want %v", width, height, marked, h.m.composing(), want)
				}
			}
		}
		h.feed(tea.WindowSizeMsg{Width: 40, Height: 14})
	}
}

// What the field says stands above the text and wraps in the pane, in the tone
// of what it is.
func TestWhatTheFieldSaysStandsAboveItsText(t *testing.T) {
	t.Parallel()

	h := newField(t, 3)
	h.feed(tea.WindowSizeMsg{Width: 60, Height: 24})
	h.f.answerReplies(func() transport.Answer { return replyLost }, false)
	out := h.reply("Thursday.")
	if got := h.m.objectColumn().Foot; len(got) != 2 || got[0].Text.String() != "Sending…" || got[0].Style != present.NoticeWaiting {
		t.Fatalf("on its way: %q", h.foot())
	}
	h.f.setTalk(func(string) transport.Answer { return failing(transport.Temporary, 503) }, func(string) transport.Answer { return failing(transport.Temporary, 503) })
	h.withoutWaiting()
	h.drive(out)
	foot := h.m.objectColumn().Foot
	if len(foot) != 3 || foot[0].Style != present.NoticeProblem || foot[1].Style != present.NoticeProblem || foot[2].Text.String() != "Thursday."+caret() {
		t.Fatalf("not clear: %q", h.foot())
	}
	if said := foot[0].Text.String() + " " + foot[1].Text.String(); strings.Join(strings.Fields(said), " ") != h.fieldLine() || !strings.HasSuffix(said, "Ctrl+R reads it again.") {
		t.Errorf("wrapped %q", said)
	}
	// Narrow, it takes three lines at most, and the last says there is more.
	h.feed(tea.WindowSizeMsg{Width: 30, Height: 24})
	if got := h.foot(); len(got) != 4 || !strings.HasSuffix(got[2], "…") || got[3] != "Thursday."+caret() {
		t.Errorf("narrow: %q", got)
	}
}

// Where the field is out of sight, in one column beside the list, the status
// line says what became of the text; with it in sight the field alone does.
func TestWhoSaysThatAMessageWasNotSent(t *testing.T) {
	t.Parallel()

	for width, status := range map[int]string{60: "Reply not sent in Angebot Relaunch: You may not write in this conversation", 120: ""} {
		h := newField(t, 3)
		h.feed(tea.WindowSizeMsg{Width: width, Height: 24})
		h.f.answerReplies(func() transport.Answer {
			return transport.Answer{Class: transport.NoAccess, Status: 403, Sent: true}
		}, false)
		out := h.reply("Yes.")
		h.press("esc")
		h.drive(out)
		if h.status() != status {
			t.Errorf("width %d: status %q", width, h.status())
		}
		h.drive(h.press("right"))
		if h.written() != "Yes." || h.fieldLine() != "You may not write in this conversation" {
			t.Errorf("width %d: the field %q, line %q", width, h.written(), h.fieldLine())
		}
	}

	// The field in sight is another conversation's.
	h := newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	h.f.answerReplies(func() transport.Answer { return replyLost }, false)
	out := h.reply("Yes.")
	h.openTalk(orgA, talkRound)
	h.drive(out)
	if want := "Not clear whether it was sent in Angebot Relaunch; check the conversation"; h.status() != want || h.fieldLine() != "" || h.written() != "" {
		t.Errorf("beside another conversation: status %q, its field %q says %q", h.status(), h.written(), h.fieldLine())
	}
}

// A new session starts with empty fields: the texts are the last person's.
func TestTheFieldsEndWithTheSession(t *testing.T) {
	t.Parallel()

	h := newField(t, 3)
	h.typeText("private words")
	h.m.expire()
	if h.m.composing() || len(h.m.app.composers) != 0 || strings.Contains(h.rendered(), "private words") {
		t.Fatalf("fields %v\n%s", h.m.app.composers, h.rendered())
	}
}

// The wheel scrolls the conversation beside its field, and the text stays.
func TestTheWheelBesideTheField(t *testing.T) {
	t.Parallel()

	h := newField(t, 40)
	h.typeText("Hello")
	top, _ := h.paneTop()
	x, y := h.objectCell()
	h.wheel(tea.MouseWheelUp, x, y)
	if now, _ := h.paneTop(); now != top-wheelLines || h.written() != "Hello" {
		t.Errorf("the pane at %d, was %d, the field %q", now, top, h.written())
	}
}
