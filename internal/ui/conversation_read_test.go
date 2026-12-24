package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/gateway"
	"github.com/lalabase/lalabase-cli/internal/transport"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
)

// N3: the read mark. A conversation with the focus, whose newest post stands in
// the pane, is marked as read up to it, once; everything else marks nothing.

const lastOfOffer = "00000000-0000-4000-8000-000000000134"

// Enter on a conversation with two unread messages marks it once, after both
// reads. The row, the counts and the inbox follow; what was new stays marked in
// the pane until the conversation is read again.
func TestOpeningAConversationMarksItAsRead(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.openMessages("")
	if all, org := messageCountShown(h.m, ""), messageCountShown(h.m, orgA); all != "4" || org != "3" {
		t.Fatalf("%q of all, %q of the organisation", all, org)
	}
	h.m.app.messages.selected = talkOffer
	lists, inboxes := len(h.f.conversationReads()), len(h.f.inboxCalls())
	open := h.press("enter")
	parts, _ := open().(tea.BatchMsg)
	h.drive(parts[0])
	if got := h.f.readMarks(); len(got) != 0 {
		t.Fatalf("marked after one read of two: %v", got)
	}
	h.drive(parts[1])
	got := h.f.readMarks()
	if len(got) != 1 || got[0].id != talkOffer || got[0].upTo != lastOfOffer || !strings.HasPrefix(got[0].key, "lalabase-read-") {
		t.Fatalf("marks %v", got)
	}
	v := h.m.app.messages
	if row := v.rows[v.index(talkOffer)]; row.Unread != 0 {
		t.Errorf("the row still has %d unread", row.Unread)
	}
	if all, org := messageCountShown(h.m, ""), messageCountShown(h.m, orgA); all != "3" || org != "2" {
		t.Errorf("%q of all, %q of the organisation", all, org)
	}
	if n := len(h.f.conversationReads()) - lists; n != 1 {
		t.Errorf("%d reads of the lists after the mark", n)
	}
	if n := len(h.f.inboxCalls()) - inboxes; n != 1 || countShown(h.m, orgA) != "30" {
		t.Errorf("%d reads of the inbox after the mark, count %q", n, countShown(h.m, orgA))
	}
	if !strings.Contains(h.talkText(), "2 new") || h.paneNotice() != "" {
		t.Errorf("notice %q\n%s", h.paneNotice(), h.talkText())
	}
	h.drive(h.press("esc"))
	h.drive(h.press("enter"))
	h.drive(h.refresh())
	if strings.Contains(h.talkText(), "new") {
		t.Errorf("after R:\n%s", h.talkText())
	}
	if n := len(h.f.readMarks()); n != 1 {
		t.Errorf("%d marks", n)
	}
	// Another row and back: the memory kept no older state of it.
	h.drive(h.press("esc"))
	h.drive(h.press("down"))
	h.drive(h.press("up"))
	h.press("enter")
	if strings.Contains(h.talkText(), "2 new") {
		t.Errorf("from the memory:\n%s", h.talkText())
	}
}

// What marks nothing: no focus, no permission, nothing newer than the read
// position, a part that did not land, a page from the memory.
func TestWhatMarksNothing(t *testing.T) {
	t.Parallel()

	yes, no := true, false
	refuse := func(string) transport.Answer {
		return transport.Answer{Class: transport.Temporary, Message: "no", Status: 503, Sent: true}
	}
	for name, c := range map[string]struct {
		before func(h *harness)
		act    func(h *harness)
	}{
		"the cursor on a row": {nil, func(h *harness) {
			h.openMessages(orgA)
			h.drive(h.press("down"))
			h.drive(h.press("up"))
		}},
		"a read-only token":       {func(h *harness) { h.setToken(&yes) }, nil},
		"a token that says no":    {func(h *harness) { h.setToken(nil) }, nil},
		"a server without a mark": {func(h *harness) { h.setToken(&no, "conversations.read") }, nil},
		"no head":                 {func(h *harness) { h.f.setTalk(refuse, nil) }, nil},
		"no posts":                {func(h *harness) { h.f.setTalk(nil, refuse) }, nil},
		"an empty conversation": {func(h *harness) {
			h.f.setTalk(nil, func(string) transport.Answer { return objectAnswer(postsOf()) })
		}, nil},
		"read to the end": {func(h *harness) {
			head := recordedTalk(t).head("ok")
			head.ReadPosition, head.Unread = 4, 0
			h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, nil)
		}, nil},
	} {
		h := newReadingHarness(t)
		if c.before != nil {
			c.before(h)
		}
		if c.act != nil {
			c.act(h)
		} else {
			h.openTalk(orgA, talkOffer)
		}
		if got := h.f.readMarks(); len(got) != 0 {
			t.Errorf("%s: %v", name, got)
		}
		if n := h.paneNotice(); strings.Contains(n, "arked") {
			t.Errorf("%s: notice %q", name, n)
		}
	}
}

// Nothing is marked that the person cannot see: under a dialog, on a terminal
// too small, below what is in sight. It is marked when it comes into sight.
func TestAMarkWaitsUntilTheNewestPostIsInSight(t *testing.T) {
	t.Parallel()

	size := func(height int) tea.WindowSizeMsg { return tea.WindowSizeMsg{Width: 120, Height: height} }
	for name, c := range map[string]struct{ hide, show func(h *harness) }{
		"a dialog":       {func(h *harness) { h.m.mode = Dialog }, func(h *harness) { h.m.mode = Navigate; h.drive(h.press("up")) }},
		"small terminal": {func(h *harness) { h.feed(size(4)) }, func(h *harness) { h.drive(h.feed(size(24))...) }},
	} {
		h := newReadingHarness(t)
		h.openMessages(orgA)
		h.m.app.messages.selected = talkOffer
		read := h.press("enter")
		c.hide(h)
		h.drive(read)
		if got := h.f.readMarks(); len(got) != 0 {
			t.Fatalf("%s: marked unseen: %v", name, got)
		}
		c.show(h)
		if got := h.f.readMarks(); len(got) != 1 {
			t.Errorf("%s: %v", name, got)
		}
	}

	h := newReadingHarness(t)
	h.f.answerReads(func() transport.Answer { return transport.Answer{Class: transport.Refused, Status: 422, Sent: true} }, false)
	h.f.setTalk(nil, longTalk(40))
	h.openTalk(orgA, talkOffer)
	h.drive(h.press("up"))
	h.f.setTalk(nil, longTalk(43))
	h.drive(h.refresh())
	// The way to the messages goes before what became of the last mark.
	if got := h.f.readMarks(); len(got) != 1 || h.paneNotice() != "New messages below." {
		t.Fatalf("%v, notice %q", got, h.paneNotice())
	}
	for range 3 {
		h.drive(h.press("pgdown"))
	}
	got := h.f.readMarks()
	if len(got) != 2 || got[1].upTo != idOf(990000+42) || got[1].key == got[0].key {
		t.Fatalf("%v", got)
	}
}

// How a mark ends that did not go through. Nothing is sent again by itself; the
// person's next R or Enter sends the same post with the same key, unless the
// head says it was read after all.
func TestAMarkThatDidNotGoThrough(t *testing.T) {
	t.Parallel()

	hostile := `{"error":"invalid_post","code":"refused","reason":"invalid_post","errors":["No \u001b[31mred\u202e"]}`
	for name, c := range map[string]struct {
		answer  transport.Answer
		carried bool
		notice  string
		// attempts are those of the first mark (the queue tries once more when
		// the server cannot have acted), again those after the person asked.
		attempts, again int
	}{
		"not sent":              {transport.Answer{Class: transport.Temporary, Message: "refused"}, false, "Not marked as read; the server was not reached. Refresh tries again.", 2, 1},
		"rate limited":          {transport.Answer{Class: transport.Temporary, Status: 429, Sent: true}, false, "Not marked as read; rate limited. Refresh tries again.", 2, 1},
		"refused":               {transport.Answer{Class: transport.Refused, Status: 422, Message: hostile, Sent: true}, false, "Not marked as read: No  [31mred", 1, 1},
		"no access":             {transport.Answer{Class: transport.NoAccess, Status: 403, Sent: true}, false, "Not marked as read: You may not mark this conversation", 1, 1},
		"read-only":             {transport.Answer{Class: transport.ReadOnly, Status: 403, Sent: true}, false, "Not marked as read: Read-only token", 1, 1},
		"not found":             {transport.Answer{Class: transport.NotFound, Status: 404, Sent: true}, false, "Not marked as read: Not found or no longer accessible.", 1, 1},
		"lost, not carried out": {transport.Answer{Class: transport.Temporary, Message: "EOF", Sent: true}, false, "Result of marking as read unknown. Refresh reads again.", 1, 1},
		"lost, carried out":     {transport.Answer{Class: transport.Temporary, Message: "EOF", Sent: true}, true, "", 1, 0},
		"not to be placed":      {transport.Answer{Class: transport.Protocol, Status: 200, Sent: true}, true, "", 1, 0},
	} {
		for _, again := range []string{"R", "enter", "right"} {
			h := newReadingHarness(t)
			h.withoutWaiting()
			h.f.answerReads(func() transport.Answer { return c.answer }, c.carried)
			h.openTalk(orgA, talkOffer)
			first := h.f.readMarks()
			if h.paneNotice() != c.notice || len(first) != c.attempts {
				t.Errorf("%s: notice %q, marks %v", name, h.paneNotice(), first)
			}
			// Nothing is sent by itself, whatever else happens.
			h.drive(h.press("up"))
			h.drive(h.press("down"))
			if n := len(h.f.readMarks()); n != c.attempts {
				t.Errorf("%s: sent again by itself, %d marks", name, n)
			}
			h.f.answerReads(nil, false)
			if again == "R" {
				h.drive(h.refresh())
			} else {
				h.drive(h.press("esc"))
				h.drive(h.press(again))
			}
			got := h.f.readMarks()
			if len(got) != c.attempts+c.again || got[len(got)-1] != first[0] || h.paneNotice() != "" || h.f.readTo(talkOffer) != 4 {
				t.Errorf("%s, %s: notice %q, marks %v", name, again, h.paneNotice(), got)
			}
		}
	}
}

// A mark whose end nobody knows: the head, the list, the counts and the inbox
// say what became of it, each read once.
func TestAnUnknownMarkIsReadAgain(t *testing.T) {
	t.Parallel()

	for _, carried := range []bool{true, false} {
		h := newReadingHarness(t)
		h.f.answerReads(func() transport.Answer {
			return transport.Answer{Class: transport.Temporary, Message: "EOF", Sent: true}
		}, carried)
		h.openMessages(orgA)
		h.m.app.messages.selected = talkOffer
		lists, inboxes := len(h.f.conversationReads()), len(h.f.inboxCalls())
		h.drive(h.press("enter"))
		if got := h.f.talkReads(); strings.Join(got, "|") != strings.Join([]string{"head " + talkOffer, "head " + talkOffer, "posts " + talkOffer + " 30"}, "|") {
			t.Errorf("carried %v: reads %q", carried, got)
		}
		var orgs []string
		for _, q := range h.f.conversationReads()[lists:] {
			orgs = append(orgs, fmt.Sprintf("%q/%d", q.OrganisationID, q.Page))
		}
		if len(orgs) != 2 || orgs[0] == orgs[1] || len(h.f.inboxCalls())-inboxes != 1 {
			t.Errorf("carried %v: lists %v, %d of the inbox", carried, orgs, len(h.f.inboxCalls())-inboxes)
		}
		unread, count := 2, "3"
		if carried {
			unread, count = 0, "2"
		}
		v := h.m.app.messages
		if row := v.rows[v.index(talkOffer)]; row.Unread != unread || messageCountShown(h.m, orgA) != count {
			t.Errorf("carried %v: %d unread, count %q", carried, row.Unread, messageCountShown(h.m, orgA))
		}
		// The person did not ask for that read: what was new to them stays
		// marked until they do.
		if !strings.Contains(h.talkText(), "2 new") {
			t.Errorf("carried %v: the line went\n%s", carried, h.talkText())
		}
		h.drive(h.refresh())
		if strings.Contains(h.talkText(), "2 new") == carried {
			t.Errorf("carried %v: after R\n%s", carried, h.talkText())
		}
	}
}

// One mark of a conversation is out at a time: a post that comes meanwhile is
// marked after the first mark ended, with a key of its own.
func TestOneMarkOfAConversationAtATime(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.f.setTalk(nil, longTalk(4))
	landed, open := h.openWithMarkHeld(talkOffer)
	h.f.setTalk(nil, longTalk(6))
	h.drive(h.refresh())
	if got := h.f.readMarks(); len(got) != 1 {
		t.Fatalf("%v", got)
	}
	open()
	h.drive(h.feed(h.receive(landed))...)
	got := h.f.readMarks()
	if len(got) != 2 || got[0].upTo != idOf(990003) || got[1].upTo != idOf(990005) || got[0].key == got[1].key {
		t.Fatalf("%v", got)
	}
}

// The end of a mark whose conversation was left is filed under it: its row and
// the counts follow, the conversation in the pane by then keeps its own.
func TestTheEndOfAMarkFindsItsConversation(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	landed, open := h.openWithMarkHeld(talkOffer)
	h.drive(h.press("esc"))
	h.drive(h.press("down"))
	h.setToken(h.d.me.Token.ReadOnly)
	h.press("enter")
	before := h.m.app.conversation.head.record
	open()
	h.drive(h.feed(h.receive(landed))...)
	v := h.m.app.messages
	if v.rows[v.index(talkOffer)].Unread != 0 || h.m.app.conversation.id != talkAlone || messageCountShown(h.m, orgA) != "2" {
		t.Fatalf("row %+v, pane %s, count %q", v.rows[v.index(talkOffer)], h.m.app.conversation.id, messageCountShown(h.m, orgA))
	}
	if after := h.m.app.conversation.head.record; after.Unread != before.Unread || after.ReadPosition != before.ReadPosition {
		t.Fatalf("the other conversation: %+v, was %+v", after, before)
	}
}

// A read on its way when the mark is confirmed may be older than it: its answer
// is not taken, and it starts over.
func TestAReadOutDuringAMarkStartsOver(t *testing.T) {
	t.Parallel()

	for name, leave := range map[string]bool{"the conversation": false, "the list": true} {
		h := newReadingHarness(t)
		landed, open := h.openWithMarkHeld(talkOffer)
		if leave {
			h.drive(h.press("esc"))
		}
		lists, heads := len(h.f.conversationReads()), len(h.f.talkReads())
		old := messages(t, h.refresh())
		open()
		after := h.feed(h.receive(landed))
		h.drive(h.feed(old...)...)
		a := h.m.app
		if n := a.messages.rows[a.messages.index(talkOffer)].Unread; n != 0 || a.conversation.head.record.Unread != 0 {
			t.Errorf("%s: the row has %d unread, the pane %d", name, n, a.conversation.head.record.Unread)
		}
		h.drive(after...)
		lists, heads = len(h.f.conversationReads())-lists, len(h.f.talkReads())-heads
		// The counts are read with every mark of an unread conversation; the
		// list or the head once for R and once more after it.
		if want := map[bool][2]int{false: {1, 3}, true: {3, 0}}[leave]; [2]int{lists, heads} != want {
			t.Errorf("%s: %d reads of the lists, %d of the conversation, want %v", name, lists, heads, want)
		}
		if a.messages.loading || a.conversation.head.loading || a.messages.err.String() != "" {
			t.Errorf("%s: still loading", name)
		}
		// The read started over is still the person's R: what was new goes.
		if !leave && strings.Contains(h.talkText(), "new") {
			t.Errorf("%s: the line outlived R\n%s", name, h.talkText())
		}
	}
}

// R while the head an unknown end asked for is out makes that read the
// person's: the line "n new" goes when it lands.
func TestRDuringTheReadOfAnUnknownMark(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.f.answerReads(func() transport.Answer {
		return transport.Answer{Class: transport.Temporary, Message: "EOF", Sent: true}
	}, true)
	landed, open := h.openWithMarkHeld(talkOffer)
	open()
	after := h.feed(h.receive(landed))
	if !h.m.app.pending(h.m.app.conversation.head.key) {
		t.Fatal("the unknown end read no head")
	}
	h.drive(h.refresh())
	h.drive(after...)
	if strings.Contains(h.talkText(), "new") || len(h.f.readMarks()) != 1 {
		t.Fatalf("marks %v\n%s", h.f.readMarks(), h.talkText())
	}
}

// R while a mark is out asks for the reads, not for that mark once more: when
// it ends without success nothing is sent until the person asks after the end.
func TestRDuringAMarkDoesNotSendItAgain(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.f.answerReads(func() transport.Answer {
		return transport.Answer{Class: transport.NoAccess, Status: 403, Sent: true}
	}, false)
	landed, open := h.openWithMarkHeld(talkOffer)
	old := messages(t, h.refresh())
	open()
	h.drive(h.feed(h.receive(landed))...)
	h.drive(h.feed(old...)...)
	if n := len(h.f.readMarks()); n != 1 || h.paneNotice() == "" {
		t.Fatalf("%d marks, notice %q", n, h.paneNotice())
	}
	h.f.answerReads(nil, false)
	h.drive(h.refresh())
	if got := h.f.readMarks(); len(got) != 2 || got[0].key != got[1].key || h.paneNotice() != "" {
		t.Fatalf("marks %v, notice %q", got, h.paneNotice())
	}
}

// R brings a message the list does not name yet. The list read again after the
// mark names it: that is no news to the pane, which reads nothing and keeps the
// line above the message.
func TestTheListAfterAMarkIsNoNewsToThePane(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.openTalk("", talkOffer)
	rows, head, posts := conversationRows(t, orgA), recordedTalk(t).head("ok"), recordedTalk(t).posts("ok").Data
	last := posts[3]
	last.ID, last.Position, last.Text, last.CreatedAt = idOf(999), 5, strPtr("One more."), "2026-01-02T09:30:00Z"
	head.LastPostAt, head.LastPostPosition, head.ReadPosition, head.Unread = last.CreatedAt, 5, 4, 1
	rows[0].LastPostAt, rows[0].Unread = last.CreatedAt, 1
	page := recordedTalk(t).posts("ok")
	page.Data = append(posts, last)
	h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
	h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, func(string) transport.Answer { return objectAnswer(page) })
	h.f.keepMarks()
	before := len(h.f.talkReads())
	h.drive(h.refresh())
	if row := h.m.app.messages.rows[0]; row.LastPostAt != last.CreatedAt || row.Unread != 0 || len(h.f.readMarks()) != 2 {
		t.Fatalf("the row %+v, marks %v", row, h.f.readMarks())
	}
	if n := len(h.f.talkReads()) - before; n != 2 || !strings.Contains(h.talkText(), "1 new") {
		t.Fatalf("%d reads for R\n%s", n, h.talkText())
	}
}

// Between the end of a mark and the reads after it nothing old is shown: the
// answer's count of all, "?" for what the answer does not say, and the pane says
// that it reads.
func TestTheCountsBetweenAMarkAndItsReads(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		answer      func() transport.Answer
		all, notice string
	}{
		"confirmed": {nil, "3", ""},
		"unknown": {func() transport.Answer {
			return transport.Answer{Class: transport.Temporary, Message: "EOF", Sent: true}
		}, "?", "Refreshing…"},
	} {
		h := newReadingHarness(t)
		h.start()
		h.drive(h.m.app.issueMessageCounts())
		h.f.answerReads(c.answer, true)
		landed, open := h.openWithMarkHeld(talkOffer)
		open()
		h.feed(h.receive(landed))
		if all, org := messageCountShown(h.m, ""), messageCountShown(h.m, orgA); all != c.all || org != "?" || h.paneNotice() != c.notice {
			t.Errorf("%s: %q of all, %q of the organisation, notice %q", name, all, org, h.paneNotice())
		}
	}
}

// A 401 on the mark ends the session.
func TestAMarkRefusedAsUnauthenticatedEndsTheSession(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.f.answerReads(func() transport.Answer {
		return transport.Answer{Class: transport.Unauthenticated, Status: 401, Sent: true}
	}, false)
	h.openTalk(orgA, talkOffer)
	if !h.m.app.expired || h.m.app.conversation != nil || len(h.m.app.conversationMarks) != 0 {
		t.Fatalf("expired %v, pane %v", h.m.app.expired, h.m.app.conversation)
	}
}

// A conversation that counted nothing unread is marked too: its last entry may
// be a system entry, and the server may hold a notification of
// it. No count of conversations changed, so none is read again, unless a read
// of them was out, or nobody knows the end.
func TestAMarkOfAConversationWithoutUnreadMessages(t *testing.T) {
	t.Parallel()

	lost := func() transport.Answer {
		return transport.Answer{Class: transport.Temporary, Message: "EOF", Sent: true}
	}
	for name, c := range map[string]struct {
		answer  func() transport.Answer
		counted bool // the counts were being read when the mark landed
		unread  int  // somebody wrote between the head and the mark
		lists   int
	}{
		"confirmed":               {nil, false, 0, 0},
		"confirmed, counts out":   {nil, true, 0, 2},
		"confirmed, unread again": {nil, false, 1, 1},
		"nobody knows, all lists": {lost, false, 0, 2},
	} {
		h := newReadingHarness(t)
		h.f.answerReads(c.answer, true)
		h.f.editMark(func(m api.ConversationMark) api.ConversationMark { m.Unread = c.unread; return m })
		landed, open := h.openWithMarkHeld(talkUntitled)
		lists, inboxes := len(h.f.conversationReads()), len(h.f.inboxCalls())
		var older tea.Msg
		if c.counted {
			older = h.receive(h.spawn(h.m.app.issueMessageCounts())[0])
		}
		open()
		after := h.feed(h.receive(landed))
		h.feed(older)
		h.drive(after...)
		if n := len(h.f.conversationReads()) - lists; n != c.lists {
			t.Errorf("%s: %d reads of the lists, want %d", name, n, c.lists)
		}
		if n := len(h.f.inboxCalls()) - inboxes; n != 1 {
			t.Errorf("%s: %d reads of the inbox", name, n)
		}
		if counts := h.m.app.messageCounts; !counts[""].known || c.lists > 0 && !counts[orgA].known {
			t.Errorf("%s: counts %+v", name, counts)
		}
	}
}

// A mark of a conversation the person no longer reads takes nothing away; the
// read of it does, as any other.
func TestAMarkOfAConversationThatIsGone(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.f.answerReads(func() transport.Answer {
		h.f.setTalk(func(string) transport.Answer { return restNotFound() }, nil)
		return transport.Answer{Class: transport.NotFound, Status: 404, Sent: true}
	}, false)
	h.openTalk(orgA, talkOffer)
	if h.paneNotice() != "Not found or no longer accessible." || h.m.shownConversation() != nil || h.m.app.messages.index(talkOffer) < 0 {
		t.Fatalf("notice %q\n%s", h.paneNotice(), h.talkText())
	}
}

// The list of another organisation has nothing of the mark: it is not read
// again. A list the memory keeps would say the old number: it is not shown.
func TestAMarkTouchesTheListsOfItsOrganisationAlone(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.f.answerReads(func() transport.Answer {
		return transport.Answer{Class: transport.Temporary, Message: "EOF", Sent: true}
	}, true)
	landed, open := h.openWithMarkHeld(talkOffer)
	h.drive(h.chooseMessages(orgB))
	lists := len(h.f.conversationReads())
	open()
	h.drive(h.feed(h.receive(landed))...)
	if got := h.f.conversationReads()[lists:]; len(got) != 1 || got[0].OrganisationID != "" {
		t.Fatalf("%+v", got)
	}

	h = newReadingHarness(t)
	h.openMessages("")
	h.drive(h.chooseMessages(orgA))
	h.m.app.messages.selected = talkOffer
	h.f.afterMark(func() {
		h.f.setConversations(func(api.ConversationQuery) transport.Answer {
			return transport.Answer{Class: transport.Temporary, Status: 503, Sent: true}
		})
	})
	h.drive(h.press("enter"))
	h.drive(h.chooseMessages(orgB))
	for _, org := range []string{orgA, ""} {
		h.drive(h.chooseMessages(org))
		if v := h.m.app.messages; len(v.rows) != 0 {
			t.Errorf("list of %q from the memory: %+v", org, v.rows[0])
		}
	}
}

// A mark whose end nobody knows reads its own conversation again, not the one
// the person has gone on to.
func TestAnUnknownMarkReadsNoOtherConversation(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.f.answerReads(func() transport.Answer {
		return transport.Answer{Class: transport.Temporary, Message: "EOF", Sent: true}
	}, true)
	landed, open := h.openWithMarkHeld(talkOffer)
	open()
	lost := h.receive(landed)
	h.f.answerReads(nil, false)
	h.drive(h.press("esc"))
	h.drive(h.press("down"))
	h.drive(h.press("enter"))
	reads := len(h.f.talkReads())
	if d := h.m.shownConversation(); d == nil || d.id == talkOffer {
		t.Fatal("still the first conversation")
	}
	h.drive(h.feed(lost)...)
	if got := h.f.talkReads()[reads:]; len(got) != 0 {
		t.Errorf("reads %q", got)
	}
}

// A result is filed under the mark that is out, in this session alone; a 401
// ends the session whatever else saw it.
func TestAResultOfNoMarkThatIsOut(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	_, open := h.openWithMarkHeld(talkOffer)
	defer open()
	a := h.m.app
	c := a.conversationMarks[talkOffer]
	good := gateway.WriteResult{
		WriteTicket: gateway.WriteTicket{Session: a.session, Op: c.id, Kind: gateway.MarkConversation, Conversation: talkOffer},
		Mark:        api.ConversationMark{ID: talkOffer, ReadPosition: 4},
		Answer:      transport.Answer{Class: transport.Object, Status: 200, Sent: true},
	}
	for name, change := range map[string]func(r *gateway.WriteResult){
		"another session":      func(r *gateway.WriteResult) { r.Session++ },
		"another mark":         func(r *gateway.WriteResult) { r.Op++ },
		"another conversation": func(r *gateway.WriteResult) { r.Conversation = talkAlone },
	} {
		r := good
		change(&r)
		if cmds := h.feed(r); len(cmds) != 0 || !c.running || a.conversation.head.record.Unread != 2 {
			t.Errorf("%s: %d commands, running %v, %d unread", name, len(cmds), c.running, a.conversation.head.record.Unread)
		}
	}
	h.feed(good)
	if c.running || a.conversation.head.record.Unread != 0 || a.conversation.head.record.ReadPosition != 4 {
		t.Fatalf("running %v, %+v", c.running, a.conversation.head.record)
	}
	if cmds := h.feed(good); len(cmds) != 0 {
		t.Errorf("a second result: %d commands", len(cmds))
	}
	refused := good
	refused.Answer = transport.Answer{Class: transport.Unauthenticated, Status: 401, Sent: true}
	h.feed(refused)
	if !h.m.app.expired {
		t.Error("the session goes on after a 401")
	}
}

// Asked again, a mark waits for both parts of the conversation, as the first
// one did: neither a read on its way nor one that failed says where it stands.
func TestAMarkAskedForAgainWaitsForBothParts(t *testing.T) {
	t.Parallel()

	refused := func() transport.Answer {
		return transport.Answer{Class: transport.Refused, Status: 422, Sent: true}
	}
	down := func(string) transport.Answer {
		return transport.Answer{Class: transport.Temporary, Status: 503, Sent: true}
	}
	start := func() *harness {
		h := newReadingHarness(t)
		h.f.answerReads(refused, false)
		h.openTalk(orgA, talkOffer)
		h.f.answerReads(nil, false)
		if n := len(h.f.readMarks()); n != 1 {
			t.Fatalf("%d marks", n)
		}
		return h
	}
	for _, first := range []int{0, 1} {
		h := start()
		parts, _ := h.refresh()().(tea.BatchMsg)
		h.drive(parts[first])
		if n := len(h.f.readMarks()); n != 1 {
			t.Errorf("marked after part %d alone", first)
		}
		h.drive(parts[1-first])
		if n := len(h.f.readMarks()); n != 2 {
			t.Errorf("%d marks after both parts", n)
		}
	}
	for name, fail := range map[string][2]func(string) transport.Answer{"the head": {down, nil}, "the posts": {nil, down}} {
		h := start()
		h.f.setTalk(fail[0], fail[1])
		h.drive(h.refresh())
		if n := len(h.f.readMarks()); n != 1 {
			t.Errorf("marked while %s failed", name)
		}
		// Another row and back: what the memory has of it is not the newest.
		h = start()
		h.drive(h.press("esc"))
		h.drive(h.press("down"))
		h.drive(h.press("up"))
		h.f.setTalk(fail[0], fail[1])
		h.drive(h.press("enter"))
		if n := len(h.f.readMarks()); n != 1 {
			t.Errorf("marked from the memory while %s failed", name)
		}
	}
}

// Somebody writes while the list has the focus: the pane may follow, and the
// message waits for the person to come back.
func TestAMessageBesideTheListIsNotMarked(t *testing.T) {
	t.Parallel()

	for _, focus := range []view.Pane{view.List, view.Agents, view.Navigation} {
		h := newReadingHarness(t)
		h.openTalk(orgA, talkOffer)
		h.m.focus = focus
		h.f.setTalk(nil, longTalk(6))
		reads := len(h.f.talkReads())
		h.drive(h.m.app.refreshConversation())
		if len(h.f.talkReads()) == reads || h.m.shownConversation() == nil {
			t.Fatalf("pane %d: the conversation did not follow", focus)
		}
		if n := len(h.f.readMarks()); n != 1 {
			t.Fatalf("pane %d: %d marks", focus, n)
		}
		h.m.focus = view.Object
		h.drive(h.press("up"))
		if n := len(h.f.readMarks()); n != 2 {
			t.Errorf("pane %d: %d marks after the focus came back", focus, n)
		}
	}
}

// Somebody writes while the conversation has the focus: the list tells of it,
// the pane reads it, and it is marked without another key.
func TestAMessageThatComesInSightIsMarked(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	rows, head, page := conversationRows(t, orgA), recordedTalk(t).head("ok"), recordedTalk(t).posts("ok")
	more := page
	more.Data = append(slices.Clone(page.Data), api.ConversationPost{ID: idOf(999), Position: 5, Kind: api.PostMessage, Text: strPtr("One more."), CreatedAt: "2026-01-02T09:30:00Z", Files: []api.Attachment{}})
	written := false
	h.openMessages("")
	h.m.app.messages.selected = talkOffer
	read := h.press("enter")
	h.f.afterMark(func() {
		if written {
			return
		}
		written = true
		head.LastPostAt, head.LastPostPosition, rows[0].LastPostAt = "2026-01-02T09:30:00Z", 5, "2026-01-02T09:30:00Z"
		h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
		h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, func(string) transport.Answer { return objectAnswer(more) })
		h.f.keepMarks()
	})
	h.drive(read)
	if got := h.f.readMarks(); len(got) != 2 || got[1].upTo != idOf(999) || got[1].key == got[0].key {
		t.Fatalf("%v\n%s", got, h.talkText())
	}
	if v := h.m.app.messages; v.rows[0].Unread != 0 || !strings.Contains(h.talkText(), "1 new") {
		t.Errorf("%d unread\n%s", v.rows[0].Unread, h.talkText())
	}
}

// Asked for once more while its mark is still out, a conversation is not marked
// again when that one ends without success: the key came before the end.
func TestAKeyDuringAMarkAsksForNoOther(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]transport.Answer{
		"lost":    {Class: transport.Temporary, Message: "EOF", Sent: true},
		"refused": {Class: transport.Refused, Status: 422, Sent: true},
	} {
		for _, keys := range [][]string{{"R"}, {"esc", "enter"}, {"left", "right"}} {
			h := newReadingHarness(t)
			h.f.answerReads(func() transport.Answer { return answer }, false)
			landed, open := h.openWithMarkHeld(talkOffer)
			for _, k := range keys {
				h.drive(h.press(k))
			}
			open()
			h.drive(h.feed(h.receive(landed))...)
			if n := len(h.f.readMarks()); n != 1 || !strings.Contains(h.paneNotice(), "ark") {
				t.Errorf("%s, %v: %d marks, notice %q", name, keys, n, h.paneNotice())
			}
			h.drive(h.refresh())
			if n := len(h.f.readMarks()); n != 2 {
				t.Errorf("%s, %v: %d marks after a key", name, keys, n)
			}
		}
	}
}

// The person's own read of the head that a mark's end starts over stays the
// person's: "n new" follows it.
func TestARefreshDuringAMarkIsThePersons(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	landed, open := h.openWithMarkHeld(talkOffer)
	refresh := h.refresh()
	open()
	after := h.feed(h.receive(landed))
	h.drive(refresh)
	h.drive(after...)
	if strings.Contains(h.talkText(), "new") {
		t.Errorf("after R:\n%s", h.talkText())
	}
	// Without a success there is one read of the head, the person's.
	h = newReadingHarness(t)
	h.f.answerReads(func() transport.Answer {
		return transport.Answer{Class: transport.NotFound, Status: 404, Sent: true}
	}, false)
	landed, open = h.openWithMarkHeld(talkOffer)
	refresh = h.refresh()
	reads := len(h.f.talkReads())
	open()
	if after := h.feed(h.receive(landed)); len(after) != 0 {
		t.Errorf("%d reads beside the person's", len(after))
	}
	h.drive(refresh)
	if n := len(h.f.talkReads()) - reads; n != 2 {
		t.Errorf("%d reads", n)
	}
}

// The answer to a mark may be older than what was read while it was out, and
// the answer to a repeated key is the first one's (the server keeps it). The
// numbers of neither are taken: the server is asked once more.
func TestTheNumbersOfAnOlderAnswerAreNotTaken(t *testing.T) {
	t.Parallel()

	wrong := func(c api.ConversationMark) api.ConversationMark {
		c.Unread, c.UnreadConversations = 7, 70
		return c
	}
	check := func(name string, h *harness) {
		t.Helper()
		v, d := h.m.app.messages, h.m.shownConversation()
		row, all := v.rows[v.index(talkOffer)].Unread, messageCountShown(h.m, "")
		if row != 0 || d.head.record.Unread != 0 || d.head.record.ReadPosition != 4 || all != "3" || messageCountShown(h.m, orgA) != "2" {
			t.Errorf("%s: row %d, head %d up to %d, %q of all", name, row, d.head.record.Unread, d.head.record.ReadPosition, all)
		}
	}
	for name, read := range map[string]func(h *harness) tea.Cmd{
		"the head":        func(h *harness) tea.Cmd { return h.refresh() },
		"the list":        func(h *harness) tea.Cmd { return h.m.app.refreshMessages() },
		"the list of all": func(h *harness) tea.Cmd { return h.m.app.issueMessageCounts() },
	} {
		h := newReadingHarness(t)
		h.f.editMark(wrong)
		landed, open := h.openWithMarkHeld(talkOffer)
		h.drive(read(h))
		open()
		h.drive(h.feed(h.receive(landed))...)
		check(name, h)
	}

	h := newReadingHarness(t)
	h.f.answerReads(func() transport.Answer { return transport.Answer{Class: transport.Refused, Status: 422, Sent: true} }, false)
	h.openTalk(orgA, talkOffer)
	h.f.answerReads(nil, false)
	h.f.editMark(wrong)
	h.drive(h.refresh())
	check("a repeated key", h)
}

// Numbers of others that were read while a mark was out say nothing about it:
// its answer is taken at once.
func TestReadsOfOthersDoNotOvertakeAMark(t *testing.T) {
	t.Parallel()

	for name, read := range map[string]func(h *harness){
		"another conversation": func(h *harness) {
			h.drive(h.press("esc"))
			h.drive(h.press("down"))
			h.drive(h.press("enter"))
		},
		"another organisation's list": func(h *harness) { h.drive(h.chooseMessages(orgB)) },
	} {
		h := newReadingHarness(t)
		h.start()
		landed, open := h.openWithMarkHeld(talkOffer)
		reads := len(h.f.conversationReads()) + len(h.f.talkReads())
		open()
		confirmed := h.receive(landed)
		h.f.answerReads(func() transport.Answer { return transport.Answer{Class: transport.Refused, Status: 422, Sent: true} }, false)
		read(h)
		if len(h.f.conversationReads())+len(h.f.talkReads()) == reads {
			t.Fatalf("%s: nothing was read", name)
		}
		h.feed(confirmed)
		if all := messageCountShown(h.m, ""); all != "3" {
			t.Errorf("%s: %q of all", name, all)
		}
	}
}

// Read elsewhere since the list was: the conversation says so, its row and the
// counts follow, and nothing is marked.
func TestTheRowFollowsTheConversation(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.openMessages(orgA)
	h.m.app.messages.selected = talkOffer
	head := recordedTalk(t).head("ok")
	head.ReadPosition, head.Unread = 4, 0
	h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, nil)
	h.f.reading.positions[talkOffer] = 4
	lists := len(h.f.conversationReads())
	h.drive(h.press("enter"))
	v := h.m.app.messages
	if row := v.rows[v.index(talkOffer)].Unread; row != 0 || messageCountShown(h.m, orgA) != "2" || messageCountShown(h.m, "") != "3" {
		t.Errorf("row %d, %q of the organisation, %q of all", row, messageCountShown(h.m, orgA), messageCountShown(h.m, ""))
	}
	if n := len(h.f.conversationReads()) - lists; n != 1 || len(h.f.readMarks()) != 0 {
		t.Errorf("%d reads of the lists, %d marks", n, len(h.f.readMarks()))
	}
	h.drive(h.refresh())
	if n := len(h.f.conversationReads()) - lists; n != 1 {
		t.Errorf("%d reads of the lists after R", n)
	}

	// Written to since the list was, under a token that marks nothing: the row
	// and the counts follow all the same.
	h = newReadingHarness(t)
	yes := true
	h.setToken(&yes)
	h.openMessages(orgA)
	h.m.app.messages.selected = talkUntitled
	head.ID, head.Unread = talkUntitled, 1
	h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, nil)
	lists = len(h.f.conversationReads())
	h.drive(h.press("enter"))
	if v := h.m.app.messages; v.rows[v.index(talkUntitled)].Unread != 1 || len(h.f.conversationReads())-lists != 1 {
		t.Errorf("read-only: row %+v, %d reads of the lists", v.rows[v.index(talkUntitled)], len(h.f.conversationReads())-lists)
	}
}

// A session that ends takes its marks with it: one on its way is canceled.
func TestTheEndOfTheSessionCancelsAMark(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	landed, open := h.openWithMarkHeld(talkOffer)
	defer open()
	h.m.expire()
	if r, _ := h.receive(landed).(gateway.WriteResult); r.Answer.Class != transport.Canceled {
		t.Fatalf("%+v", r)
	}
}
