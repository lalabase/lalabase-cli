package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/cache"
	"github.com/gboyke/lalabase-cli/internal/gateway"
	"github.com/gboyke/lalabase-cli/internal/queue"
	"github.com/gboyke/lalabase-cli/internal/transport"
)

// N4: a reply in a conversation. What it shares with every write through a
// dialog (write.go) has the booking's and the comment's tests; these pin its
// own.

var replyLost = transport.Answer{Class: transport.Temporary, Message: "connection lost", Sent: true}

// k, a text, Ctrl-S: the message goes out once, as written, with the newest
// message seen, and stands at the end of the conversation from the answer
// alone. The list and the counts are read again; nothing else is, and the
// person's own message needs no read mark.
func TestAReplyStandsInItsConversation(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	h.drive(h.press("up"))
	if !strings.Contains(h.helpText(), "k reply") {
		t.Fatalf("no k: %s", h.helpText())
	}
	h.m.app.drafts[talkOffer] = "An old draft. "
	h.writeReply("Thursday\n  <b>at ten</b> & so  \r\n\n")
	if h.m.mode != DialogLines || !strings.Contains(boxed(h.m), "Reply · Angebot Relaunch") {
		t.Fatalf("mode %d:\n%s", h.m.mode, boxed(h.m))
	}
	talks, lists, inboxes := len(h.f.talkReads()), len(h.f.conversationReads()), len(h.f.inboxCalls())
	h.drive(h.press("ctrl+s"))
	calls := h.f.replies()
	if len(calls) != 1 || calls[0] != (replyCall{talkOffer, "An old draft. Thursday\n  <b>at ten</b> & so  ", lastOfOffer, calls[0].key}) || !strings.HasPrefix(calls[0].key, "lalabase-reply-") || !transport.ValidKey(calls[0].key) {
		t.Fatalf("calls %+v", calls)
	}
	if h.m.dialog != nil || len(h.m.app.drafts) != 0 || h.status() != "Reply sent in Angebot Relaunch" {
		t.Fatalf("dialog %v, drafts %q, status %q", h.m.dialog != nil, h.m.app.drafts, h.status())
	}
	if !h.endsWith("Passt dir Donnerstag", "", "Anna Albers (you)  1 Feb", "An old draft. Thursday", "<b>at ten</b> & so") || !h.m.app.conversation.atEnd {
		t.Errorf("the pane:\n%s", h.talkText())
	}
	// The list of the organisation, and that of all for the counts.
	if a, b, c := len(h.f.talkReads())-talks, len(h.f.conversationReads())-lists, len(h.f.inboxCalls())-inboxes; a != 0 || b != 2 || c != 0 {
		t.Errorf("%d reads of the conversation, %d of the lists, %d of the inbox", a, b, c)
	}
	v := h.m.app.messages
	if row := v.rows[v.index(talkOffer)]; row.LastMessage == nil || !row.LastMessage.Own || row.Unread != 0 {
		t.Errorf("the row %+v", row)
	}
	if n := len(h.f.readMarks()); n != 1 {
		t.Errorf("%d marks", n)
	}
	// The next one names the message before it.
	h.drive(h.reply("And one more."))
	if calls := h.f.replies(); len(calls) != 2 || calls[1].seen == lastOfOffer || calls[1].seen == "" || calls[1].key == calls[0].key {
		t.Errorf("calls %+v", calls)
	}
}

// Where k does nothing, and what stands in its place: a sentence where the
// conversation takes no message, for a person who could write one elsewhere.
func TestWhereNoReplyIsOffered(t *testing.T) {
	t.Parallel()

	yes, no := true, false
	state := func(state string) func(h *harness) {
		return func(h *harness) {
			head := recordedTalk(t).head("ok")
			head.State, head.ReadPosition = state, 4
			h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, nil)
		}
	}
	alone := "No reply possible; nobody else is here."
	for name, c := range map[string]struct {
		before func(h *harness)
		id     string
		notice string
	}{
		"alone":                   {nil, talkAlone, alone},
		"a state of a newer core": {state("archived\x1b[2J"), talkOffer, "No reply possible in this conversation."},
		"alone, not marked either": {func(h *harness) {
			h.f.answerReads(func() transport.Answer {
				return transport.Answer{Class: transport.NoAccess, Status: 403, Sent: true}
			}, false)
		}, talkAlone, "Not marked as read: You may not mark this conversation"},
		"alone, a read-only token": {func(h *harness) { h.setToken(&yes) }, talkAlone, ""},
		"a read-only token":        {func(h *harness) { h.setToken(&yes) }, talkOffer, ""},
		"a server without replies": {func(h *harness) { h.setToken(&no, "conversations.post") }, talkOffer, ""},
		"no head": {func(h *harness) {
			h.f.setTalk(func(string) transport.Answer {
				return transport.Answer{Class: transport.Temporary, Status: 503, Sent: true}
			}, nil)
		}, talkOffer, "*"},
	} {
		h := newReadingHarness(t)
		if c.before != nil {
			c.before(h)
		}
		h.openTalk(orgA, c.id)
		if h.press("k"); h.offers(AddComment) || strings.Contains(h.helpText(), "k ") || h.m.dialog != nil {
			t.Errorf("%s: k acts: %s", name, h.helpText())
		}
		if c.notice != "*" && h.paneNotice() != c.notice {
			t.Errorf("%s: notice %q", name, h.paneNotice())
		}
	}
	h := newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	h.drive(h.press("esc"))
	if h.press("k"); h.offers(AddComment) || h.m.dialog != nil {
		t.Errorf("k from the list: %s", h.helpText())
	}
}

// A reply names the newest message the person has seen: none that came below
// what was in sight, none where the last read failed, and not one that came
// behind the open box.
func TestAReplyNamesWhatWasSeen(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		before func(h *harness)
		seen   string
	}{
		"the end": {nil, idOf(990039)},
		"scrolled up from it": {func(h *harness) {
			h.drive(h.press("up"))
		}, idOf(990039)},
		"new ones below": {func(h *harness) {
			h.drive(h.press("up"))
			h.f.say(talkOffer, "Below.")
			h.drive(h.press("R"))
		}, ""},
		"a read that failed": {func(h *harness) {
			h.f.setTalk(nil, func(string) transport.Answer {
				return transport.Answer{Class: transport.Temporary, Status: 503, Sent: true}
			})
			h.drive(h.press("R"))
			h.f.setTalk(nil, longTalk(40))
		}, ""},
	} {
		h := newReadingHarness(t)
		h.f.setTalk(nil, longTalk(40))
		h.openTalk(orgA, talkOffer)
		if c.before != nil {
			c.before(h)
		}
		h.drive(h.reply("Yes."))
		if calls := h.f.replies(); len(calls) != 1 || calls[0].seen != c.seen {
			t.Errorf("%s: %+v", name, calls)
		}
	}

	h := newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	h.writeReply("Yes.")
	came := h.f.say(talkOffer, "Behind the box.")
	h.drive(h.m.app.refreshConversation())
	if !strings.Contains(h.talkText(), "Behind the box.") || len(h.f.readMarks()) != 1 {
		t.Fatalf("%d marks\n%s", len(h.f.readMarks()), h.talkText())
	}
	h.drive(h.press("ctrl+s"))
	if calls := h.f.replies(); len(calls) != 1 || calls[0].seen != lastOfOffer {
		t.Fatalf("%+v", calls)
	}
	// Once the box is gone it is in sight, and marked.
	if got := h.f.readMarks(); len(got) != 2 || h.f.readTo(talkOffer) <= came.Position-1 {
		t.Errorf("marks %v, read to %d", got, h.f.readTo(talkOffer))
	}
}

// Somebody wrote in between: what the pane does not hold is read, and nothing
// stands twice or in the wrong order. How much of it is unread is the head's to
// say, read again before the mark of it goes out. Who was not at the end stays
// there.
func TestAReplyBehindMessagesThePaneLacks(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	// The list, whose news the pane follows, cannot be read.
	h.f.beforeReply(func() {
		h.f.say(talkOffer, "Meanwhile.")
		h.f.setConversations(func(api.ConversationQuery) transport.Answer {
			return transport.Answer{Class: transport.Temporary, Status: 503, Sent: true}
		})
	})
	heads := func(h *harness) int { return strings.Count(strings.Join(h.f.talkReads(), "\n"), "head "+talkOffer) }
	reads, before := len(h.f.talkReads()), heads(h)
	h.drive(h.reply("Yes."))
	if !h.endsWith("Ben Berger", "Meanwhile.", "", "Anna Albers (you)", "Yes.") || strings.Count(h.talkText(), "Yes.") != 1 || !strings.Contains(h.talkText(), "2 new") {
		t.Errorf("the pane:\n%s", h.talkText())
	}
	if got := h.f.talkReads()[reads:]; h.f.readTo(talkOffer) != 6 || !slices.Contains(h.f.talkReads(), "posts "+talkOffer+" 100 after 4") || heads(h) != before+1 {
		t.Errorf("read to %d, reads %q", h.f.readTo(talkOffer), got)
	}

	// The head is read for the reply when the mark of the open lands, and once
	// more for it: still not the person's, so what was new stays marked.
	h = newReadingHarness(t)
	landed, open := h.openWithMarkHeld(talkOffer)
	h.f.beforeReply(func() { h.f.say(talkOffer, "Meanwhile.") })
	after := h.feed(messages(t, h.reply("Yes."))...)
	open()
	h.drive(append(after, h.feed(h.receive(landed))...)...)
	if !strings.Contains(h.talkText(), "2 new") || h.f.readTo(talkOffer) != 6 {
		t.Errorf("read to %d\n%s", h.f.readTo(talkOffer), h.talkText())
	}

	// The pane has what came behind the box, the head does not: the reply
	// follows the last message held, and the head is read again all the same.
	// The mark waits for it, so it goes out counting the conversation as
	// unread, and the counts it changed are asked again.
	h = newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	h.writeReply("Yes.")
	came := h.f.say(talkOffer, "Behind the box.")
	h.f.mu.Lock()
	head := h.f.conversation
	h.f.conversation = func(id string) transport.Answer {
		c, ans := api.DecodeConversationREST(head(id))
		if !ans.OK() || id != talkOffer || c.ReadPosition >= came.Position {
			return head(id)
		}
		c.Unread = 1
		return headAnswer(c)
	}
	h.f.mu.Unlock()
	h.drive(h.m.app.readPosts(h.m.app.conversation, queue.User))
	h.f.setConversations(func(api.ConversationQuery) transport.Answer {
		return transport.Answer{Class: transport.Temporary, Status: 503, Sent: true}
	})
	before = heads(h)
	h.drive(h.press("ctrl+s"))
	if !h.endsWith("Behind the box.", "", "Anna Albers (you)", "Yes.") || heads(h) != before+1 || h.f.readTo(talkOffer) != 6 {
		t.Errorf("%d head reads, was %d, read to %d\n%s", heads(h), before, h.f.readTo(talkOffer), h.talkText())
	}
	if c := h.m.app.conversationMarks[talkOffer]; c == nil || !c.unread || c.position != 6 || h.m.app.messageCounts[orgA].known {
		t.Errorf("the mark %+v, counts %+v", c, h.m.app.messageCounts[orgA])
	}

	h = newReadingHarness(t)
	h.f.setTalk(nil, longTalk(40))
	h.openTalk(orgA, talkOffer)
	h.drive(h.press("pgup"))
	h.f.say(talkOffer, "Below.")
	h.drive(h.press("R"))
	top := h.sight()[0]
	h.drive(h.reply("Yes."))
	if h.sight()[0] != top || h.paneNotice() != "New messages below." || len(h.f.readMarks()) != 1 {
		t.Errorf("%q, was %q, notice %q, marks %v", h.sight()[0], top, h.paneNotice(), h.f.readMarks())
	}
	if !h.endsWith("Below.", "", "Anna Albers (you)", "Yes.") {
		t.Errorf("the pane:\n%s", h.talkText())
	}
}

// Nobody knows whether it was sent: the box holds with its text, what came
// after the last message held and the head are read, once, and nothing is sent
// again by itself. The text stays a draft, and k with it is a new action.
func TestAnUnclearReplyIsReadBackNeverSentAgain(t *testing.T) {
	t.Parallel()

	for _, carried := range []bool{true, false} {
		h := newReadingHarness(t)
		h.f.answerReplies(func() transport.Answer { return replyLost }, carried)
		h.openTalk(orgA, talkOffer)
		talks, lists, inboxes := h.f.talkReads(), len(h.f.conversationReads()), len(h.f.inboxCalls())
		after := h.feed(messages(t, h.reply("Thursday."))...)
		if h.dialogLine() != "Not clear whether it was sent; reading the conversation…" || h.m.dialog.held == nil {
			t.Fatalf("line %q", h.dialogLine())
		}
		h.drive(after...)
		if h.dialogLine() != "Not clear whether it was sent; check the conversation behind this box" || dialogValues(h.m)[0] != "Thursday." {
			t.Fatalf("line %q", h.dialogLine())
		}
		if got := h.f.talkReads(); len(got) != len(talks)+2 || !slices.Contains(got, "posts "+talkOffer+" 100 after 4") {
			t.Errorf("reads %q", got)
		}
		if a, b := len(h.f.conversationReads())-lists, len(h.f.inboxCalls())-inboxes; a != 2 || b != 1 {
			t.Errorf("%d reads of the lists, %d of the inbox", a, b)
		}
		// The reads are the write's: what was new stays marked.
		if strings.Contains(h.talkText(), "Thursday.") != carried || !strings.Contains(h.talkText(), "2 new") {
			t.Errorf("carried %v:\n%s", carried, h.talkText())
		}
		for _, k := range []string{"ctrl+s", "esc", "R", "esc", "enter", "R"} {
			h.drive(h.press(k))
		}
		if n := len(h.f.replies()); n != 1 {
			t.Fatalf("sent %d times", n)
		}
		h.f.answerReplies(nil, false)
		if h.press("k"); h.m.dialog == nil || dialogValues(h.m)[0] != "Thursday." {
			t.Fatalf("no draft: %+v", h.m.dialog)
		}
		h.drive(h.press("ctrl+s"))
		if calls := h.f.replies(); len(calls) != 2 || calls[0].key == calls[1].key {
			t.Errorf("calls %+v", calls)
		}
	}
}

// The reads that would clear it up fail too, as a lost network makes them: the
// pane cannot say whether the message is there, so k stays away until R has
// read it. From then on a failed read is one like any other.
func TestAnUnclearReplyThatCannotBeReadBack(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]transport.Answer{
		"not sent":         {Class: transport.Temporary, Message: "refused"},
		"refused":          {Class: transport.Refused, Status: 400, Sent: true},
		"not to be placed": {Class: transport.Protocol, Status: 200, Sent: true},
	} {
		h := newReadingHarness(t)
		h.withoutWaiting()
		h.openTalk(orgA, talkOffer)
		down := func(string) transport.Answer { return answer }
		var heads, posts func(string) transport.Answer
		h.f.answerReplies(func() transport.Answer {
			heads, posts = h.f.conversation, h.f.posts
			h.f.setTalk(down, down)
			return replyLost
		}, true)
		h.drive(h.reply("Thursday."))
		if h.dialogLine() != "Not clear whether it was sent; the conversation could not be read. Esc, then R." {
			t.Fatalf("%s: line %q", name, h.dialogLine())
		}
		h.drive(h.press("esc"))
		if h.press("k"); h.offers(AddComment) || h.m.dialog != nil || strings.Contains(h.talkText(), "Thursday.") {
			t.Fatalf("%s: k beside a conversation nobody read: %s", name, h.helpText())
		}
		h.f.setTalk(heads, posts)
		h.drive(h.press("R"))
		if !h.offers(AddComment) || !strings.Contains(h.talkText(), "Thursday.") {
			t.Fatalf("%s: after R: %s\n%s", name, h.helpText(), h.talkText())
		}
		h.f.setTalk(down, down)
		refresh := h.press("R")
		if h.press("k"); h.m.dialog == nil || dialogValues(h.m)[0] != "Thursday." {
			t.Fatalf("%s: no draft: %s", name, h.helpText())
		}
		h.drive(refresh)
		h.f.setTalk(heads, posts)
		h.f.answerReplies(nil, false)
		h.drive(h.press("ctrl+s"))
		if h.m.dialog != nil || len(h.f.replies()) != 2 {
			t.Fatalf("%s: line %q, sent %d times", name, h.dialogLine(), len(h.f.replies()))
		}
	}
}

// What was read before the end of a reply was lost says nothing about it.
func TestAReadBeforeAnUnclearEndClearsNothingUp(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	h.f.answerReplies(func() transport.Answer { return replyLost }, true)
	out := h.reply("Thursday.")
	h.press("esc")
	h.drive(h.press("R"))
	h.feed(messages(t, out)...)
	if h.press("k"); h.offers(AddComment) || h.m.dialog != nil {
		t.Fatalf("k before the conversation was read back: %s", h.helpText())
	}

	// Nor does the page before the ones held, whatever it says of newer ones.
	h = newReadingHarness(t)
	h.withoutWaiting()
	h.f.setTalk(nil, longTalk(70))
	h.openTalk(orgA, talkOffer)
	h.up()
	posts := h.f.posts
	h.f.answerReplies(func() transport.Answer {
		h.f.setTalk(nil, func(string) transport.Answer {
			return transport.Answer{Class: transport.Temporary, Status: 503, Sent: true}
		})
		return replyLost
	}, false)
	h.drive(h.reply("Thursday."))
	h.press("esc")
	h.f.setTalk(nil, posts)
	older := messages(t, h.press("u"))
	if len(older) != 1 {
		t.Fatalf("%d reads of the page before", len(older))
	}
	page := older[0].(gateway.ConversationPostsResult)
	page.Posts.Meta.Newer = false
	if h.feed(page); len(h.m.app.conversation.posts.page.Data) != 60 || h.offers(AddComment) {
		t.Fatalf("%d posts, %s", len(h.m.app.conversation.posts.page.Data), h.helpText())
	}
}

// More came than one page holds: k waits for the last one, where the message
// would stand.
func TestAnUnclearReplyIsReadBackToItsEnd(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	h.f.answerReplies(func() transport.Answer {
		h.f.setTalk(nil, longTalk(134))
		return replyLost
	}, false)
	pages, cmds := 0, []tea.Cmd{h.reply("Thursday.")}
	for len(cmds) > 0 {
		var next []tea.Cmd
		for _, msg := range messages(t, cmds[0]) {
			next = append(next, h.feed(msg)...)
			if _, ok := msg.(gateway.ConversationPostsResult); ok {
				pages++
			}
			want := "Not clear whether it was sent; reading the conversation\u2026"
			if pages == 2 {
				want = "Not clear whether it was sent; check the conversation behind this box"
			}
			if h.dialogLine() != want {
				t.Errorf("page %d, %T: line %q", pages, msg, h.dialogLine())
			}
		}
		cmds = append(cmds[1:], next...)
	}
	if h.press("esc"); pages != 2 || !h.offers(AddComment) {
		t.Errorf("%d pages, then %s", pages, h.helpText())
	}
}

// While a reply is out, or its end is being cleared up, k opens no other box:
// neither here nor through a second Ctrl-S. Another conversation is free.
func TestOneReplyOfAConversationAtATime(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.f.answerReplies(func() transport.Answer { return replyLost }, false)
	h.openTalk(orgA, talkOffer)
	out := h.reply("One.")
	if h.press("ctrl+s") != nil {
		t.Fatal("the second ctrl+s made a command")
	}
	h.press("esc")
	if h.press("k"); h.offers(AddComment) || h.m.dialog != nil {
		t.Fatal("k while a reply is out")
	}
	after := h.feed(messages(t, out)...)
	if h.offers(AddComment) || h.status() != "Not clear whether it was sent in Angebot Relaunch; check the conversation" {
		t.Fatalf("k before the reads landed, status %q", h.status())
	}
	h.drive(after...)
	if !h.offers(AddComment) {
		t.Fatalf("no k after them: %s", h.helpText())
	}
	out = h.reply("Two.")
	h.press("esc")
	h.drive(h.press("esc"))
	h.m.app.messages.selected = talkRound
	h.drive(h.press("enter"))
	if !h.offers(AddComment) {
		t.Fatalf("no k in another conversation: %s", h.helpText())
	}
	h.f.answerReplies(nil, false)
	reads := h.f.talkReads()
	h.drive(out)
	if got := h.f.talkReads(); !slices.Equal(got, reads) {
		t.Errorf("reads %q, before %q", got, reads)
	}
	if strings.Contains(h.talkText(), "Two.") || h.m.app.conversation.id != talkRound || h.status() != "Reply sent in Angebot Relaunch" {
		t.Errorf("status %q\n%s", h.status(), h.talkText())
	}
	// Back there it stands, read again.
	h.drive(h.press("esc"))
	h.m.app.messages.selected = talkOffer
	h.drive(h.press("enter"))
	if !h.endsWith("Two.") {
		t.Errorf("back in it:\n%s", h.talkText())
	}
}

// Refused or not sent: the box stays with the text and says why, cleaned. What
// the conversation is, is read again after a refusal: where nobody else is left
// k goes, and the text with it until the conversation takes one again.
func TestARefusedReplyKeepsItsText(t *testing.T) {
	t.Parallel()

	hostile := transport.Answer{Class: transport.Refused, Status: 422, Sent: true, Message: `{"error":"alone","code":"refused","reason":"alone","errors":["No \u001b[31mred\u202e"]}`}
	for name, c := range map[string]struct {
		answer          transport.Answer
		line            string
		attempts, heads int
	}{
		"alone":        {recordedReply(t, "refused_alone"), "In dieser Unterhaltung ist sonst niemand mehr.", 1, 1},
		"blank":        {recordedReply(t, "refused_blank_body"), "Bitte schreibe eine Nachricht.", 1, 1},
		"hostile":      {hostile, "No  [31mred", 1, 1},
		"forbidden":    {transport.Answer{Class: transport.NoAccess, Status: 403, Sent: true}, "You may not write in this conversation", 1, 1},
		"read-only":    {transport.Answer{Class: transport.ReadOnly, Status: 403, Sent: true}, "Read-only token", 1, 1},
		"not sent":     {transport.Answer{Class: transport.Temporary, Message: "refused"}, "Not sent; the server was not reached", 2, 0},
		"rate limited": {transport.Answer{Class: transport.Temporary, Status: 429, Sent: true}, "Not sent; rate limited", 2, 0},
	} {
		h := newReadingHarness(t)
		h.withoutWaiting()
		h.openTalk(orgA, talkOffer)
		h.f.answerReplies(func() transport.Answer { return c.answer }, false)
		talks, lists := len(h.f.talkReads()), len(h.f.conversationReads())
		h.drive(h.reply("Yes,\nThursday."))
		if h.m.dialog == nil || h.m.dialog.locked() || h.dialogLine() != c.line || dialogValues(h.m)[0] != "Yes,\nThursday." {
			t.Fatalf("%s: line %q", name, h.dialogLine())
		}
		calls := h.f.replies()
		if len(calls) != c.attempts || calls[0] != calls[len(calls)-1] || len(h.f.talkReads())-talks != c.heads || len(h.f.conversationReads()) != lists {
			t.Errorf("%s: calls %+v, %d reads", name, calls, len(h.f.talkReads())-talks)
		}
		if !strings.Contains(h.talkText(), "2 new") {
			t.Errorf("%s: the line of what is new went:\n%s", name, h.talkText())
		}
		h.f.answerReplies(nil, false)
		h.drive(h.press("ctrl+s"))
		if again := h.f.replies(); again[len(again)-1].key == calls[0].key || h.m.dialog != nil {
			t.Errorf("%s: calls %+v", name, again)
		}
	}

	// The other one left while the person wrote.
	h := newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	h.writeReply("Yes.")
	head := recordedTalk(t).head("ok")
	open := headAnswer(head)
	head.State = "alone"
	h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, nil)
	h.f.answerReplies(func() transport.Answer { return recordedReply(t, "refused_alone") }, false)
	out := h.press("ctrl+s")
	h.press("esc")
	h.drive(out)
	if h.offers(AddComment) || h.paneNotice() != "No reply possible; nobody else is here." || h.status() != "Reply not sent in Angebot Relaunch: In dieser Unterhaltung ist sonst niemand mehr." {
		t.Fatalf("notice %q, status %q: %s", h.paneNotice(), h.status(), h.helpText())
	}
	h.f.setTalk(func(string) transport.Answer { return open }, nil)
	h.drive(h.press("R"))
	if h.press("k"); h.m.dialog == nil || dialogValues(h.m)[0] != "Yes." {
		t.Fatalf("no draft: %+v", h.m.dialog)
	}

	// The conversation is gone: its text leaves the pane, the draft stays.
	h = newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	h.f.answerReplies(func() transport.Answer {
		h.f.setTalk(func(string) transport.Answer { return restNotFound() }, nil)
		return transport.Answer{Class: transport.NotFound, Status: 404, Sent: true}
	}, false)
	h.drive(h.reply("Yes."))
	if h.dialogLine() != "Not found or no longer accessible." || h.m.shownConversation() != nil || dialogValues(h.m)[0] != "Yes." {
		t.Errorf("line %q\n%s", h.dialogLine(), h.talkText())
	}
}

// A read of the conversation that is out when a reply lands may lack it: it
// starts over, and nothing stays loading.
func TestAReplyStartsAReadThatIsOutOver(t *testing.T) {
	t.Parallel()

	for between, want := range map[bool]struct {
		posts int
		after string
	}{false: {61, "71"}, true: {62, "70"}} {
		h := newReadingHarness(t)
		head := h.f.conversation
		h.f.setTalk(func(id string) transport.Answer {
			c, _ := api.DecodeConversationREST(head(id))
			c.LastPostPosition = 70
			return headAnswer(c)
		}, longTalk(70))
		h.openTalk(orgA, talkOffer)
		h.up()
		old := h.press("u")
		h.writeReply("Yes.")
		refresh := h.m.app.refreshConversation()
		if between {
			h.f.say(talkOffer, "Before it.")
		}
		h.drive(h.press("ctrl+s"))
		h.drive(old)
		h.drive(refresh)
		d := h.m.app.conversation
		if d.head.loading || d.posts.loading || d.older.loading || h.paneNotice() != "" {
			t.Errorf("still loading: %v %v %v, notice %q", d.head.loading, d.posts.loading, d.older.loading, h.paneNotice())
		}
		posts := d.posts.page.Data
		for i := range posts[1:] {
			if posts[i+1].Position != posts[i].Position+1 {
				t.Fatalf("a gap behind %d", posts[i].Position)
			}
		}
		if len(posts) != want.posts || !h.endsWith("Anna Albers (you)", "Yes.") || strings.Contains(h.talkText(), "Before it.") != between {
			t.Errorf("%d posts\n%s", len(posts), h.talkText())
		}
		if got := h.f.talkReads(); !slices.Contains(got, "posts "+talkOffer+" 100 after "+want.after) {
			t.Errorf("reads %q", got)
		}
		// It is still the person's: what was new goes with it, and what came
		// since is.
		if strings.Contains(h.talkText(), " new") != between {
			t.Errorf("the line outlived the read:\n%s", h.talkText())
		}
	}
}

// The reply moves the read position where the mark did not go through: its
// notice goes, no other mark is sent, and the inbox is read again. A reply that
// names nothing seen moves nothing.
func TestAReplyIsAReadMarkToo(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.f.answerReads(func() transport.Answer {
		return transport.Answer{Class: transport.NoAccess, Status: 403, Sent: true}
	}, false)
	h.openTalk(orgA, talkOffer)
	if h.paneNotice() == "" {
		t.Fatal("marked all the same")
	}
	h.f.answerReads(nil, false)
	inboxes := len(h.f.inboxCalls())
	h.drive(h.reply("Yes."))
	if h.paneNotice() != "" || len(h.f.readMarks()) != 1 || h.f.readTo(talkOffer) != 4 || len(h.f.inboxCalls())-inboxes != 1 {
		t.Errorf("notice %q, marks %v, read to %d, %d reads of the inbox", h.paneNotice(), h.f.readMarks(), h.f.readTo(talkOffer), len(h.f.inboxCalls())-inboxes)
	}

	// The person is elsewhere when it lands: nobody knows here whether it moved
	// the position, and the inbox is read again. One that names nothing did not.
	for _, seen := range []bool{true, false} {
		h = newReadingHarness(t)
		h.openTalk(orgA, talkOffer)
		var refresh tea.Cmd
		if !seen {
			refresh = h.press("R")
		}
		out := h.reply("Yes.")
		h.drive(refresh)
		h.press("esc")
		h.press("esc")
		h.m.app.messages.selected = talkAlone
		h.drive(h.press("enter"))
		inboxes := len(h.f.inboxCalls())
		h.drive(out)
		if n := len(h.f.inboxCalls()) - inboxes; len(h.f.replies()) != 1 || h.f.replies()[0].seen == "" == seen || (n == 1) != seen {
			t.Errorf("seen %v: %+v, %d reads of the inbox", seen, h.f.replies(), n)
		}
	}

	h = newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	refresh := h.press("R")
	h.writeReply("Yes.")
	h.drive(refresh)
	h.drive(h.press("ctrl+s"))
	if calls := h.f.replies(); len(calls) != 1 || calls[0].seen != "" || len(h.f.readMarks()) != 1 {
		t.Errorf("%+v, marks %v", calls, h.f.readMarks())
	}
}

// Somebody wrote in between, and all is read in the end: the count of the
// organisation follows that of all, whichever of the reads after the reply
// lands first.
func TestTheCountsAfterAReplyBehindAnother(t *testing.T) {
	t.Parallel()

	for _, listFirst := range []bool{false, true} {
		h := newReadingHarness(t)
		h.openMessages("")
		h.m.app.messages.selected = talkOffer
		h.drive(h.press("enter"))
		all, org := messageCountShown(h.m, ""), messageCountShown(h.m, orgA)
		h.f.beforeReply(func() { h.f.say(talkOffer, "Meanwhile.") })
		h.replyLanding("Yes.", listFirst)
		if h.f.readTo(talkOffer) != 6 || messageCountShown(h.m, "") != all || messageCountShown(h.m, orgA) != org {
			t.Errorf("list first %v: read to %d, %q of all, %q of the organisation, were %q and %q", listFirst, h.f.readTo(talkOffer), messageCountShown(h.m, ""), messageCountShown(h.m, orgA), all, org)
		}
	}
}

// Behind a page that the memory kept a reply does not stand alone: the newest
// page is read whole, once, whether the list with the reply in it lands before
// or after it.
func TestAReplyBehindAPageFromTheMemory(t *testing.T) {
	t.Parallel()

	for _, listFirst := range []bool{false, true} {
		h := newReadingHarness(t)
		h.openTalk(orgA, talkOffer)
		h.drive(h.press("esc"))
		h.m.app.messages.selected = talkRound
		h.drive(h.press("enter"))
		h.drive(h.press("esc"))
		posts := h.f.posts
		h.f.setTalk(nil, func(string) transport.Answer {
			return transport.Answer{Class: transport.Temporary, Status: 503, Sent: true}
		})
		h.m.app.messages.selected = talkOffer
		h.drive(h.press("enter"))
		h.f.setTalk(nil, posts)
		if !strings.Contains(h.talkText(), "Hier ist es.") || h.m.app.conversation.posts.holdsServerData() {
			t.Fatalf("not from the memory: %q\n%s", h.paneNotice(), h.talkText())
		}
		reads := h.f.talkReads()
		h.replyLanding("Yes.", listFirst)
		if got := h.f.talkReads(); len(got) != len(reads)+1 || !h.endsWith("Yes.") || h.paneNotice() != "" {
			t.Errorf("list first %v: notice %q, reads %q, before %q\n%s", listFirst, h.paneNotice(), got, reads, h.talkText())
		}
	}
}

// What the memory holds of the conversation and of the lists it is in is older
// than the reply and goes, whatever can be read again. A list it is not in is
// not touched.
func TestAReplyLeavesNothingOlderInTheMemory(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	// The mark took all but the posts out.
	h.drive(h.chooseMessages(""))
	h.drive(h.chooseMessages(orgA))
	h.m.app.messages.selected = talkOffer
	h.drive(h.press("enter"))
	h.drive(h.press("R"))
	a := h.m.app
	keys := []cache.Key{a.conversationKey(orgA, talkOffer), a.conversationPostsKey(orgA, talkOffer), a.messagesKey(orgA, 1), a.messagesKey("", 1)}
	for _, k := range keys {
		if _, ok := a.store.Get(k); !ok {
			t.Fatalf("%+v was never kept", k)
		}
	}
	h.f.beforeReply(func() {
		h.f.setConversations(func(api.ConversationQuery) transport.Answer {
			return transport.Answer{Class: transport.Temporary, Status: 503, Sent: true}
		})
	})
	h.drive(h.reply("Yes."))
	for _, k := range keys {
		if _, ok := a.store.Get(k); ok {
			t.Errorf("%+v is still kept", k)
		}
	}

	h = newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	out := h.reply("Yes.")
	h.press("esc")
	h.drive(h.chooseMessages(orgB))
	lists := len(h.f.conversationReads())
	h.drive(out)
	if got := h.f.conversationReads()[lists:]; len(got) != 1 || got[0].OrganisationID != "" {
		t.Errorf("the lists read: %+v", got)
	}

	// The list of all has it too: its page is read beside the first, which
	// tells the counts.
	h = newReadingHarness(t)
	h.openMessages("")
	h.drive(h.press("]"))
	h.drive(h.press("enter"))
	lists = len(h.f.conversationReads())
	h.drive(h.reply("Yes."))
	got := h.f.conversationReads()[lists:]
	if len(got) != 2 || got[0].Page+got[1].Page != 3 || got[0].OrganisationID+got[1].OrganisationID != "" {
		t.Errorf("the lists read: %+v", got)
	}
}

// Names are foreign: the box's title and the line that tells the end have
// them cleaned.
func TestAReplyNamesAHostileConversation(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.openTalk(orgB, talkHostile)
	h.writeReply("Yes.")
	assertViewSafe(t, h.m.View().Content)
	if !strings.Contains(boxed(h.m), "Reply · Plan") {
		t.Fatalf("box:\n%s", boxed(h.m))
	}
	h.drive(h.press("ctrl+s"))
	assertViewSafe(t, h.m.View().Content)
	if !strings.HasPrefix(h.status(), "Reply sent in Plan") {
		t.Fatalf("status %q", h.status())
	}

	h = newReadingHarness(t)
	head := recordedTalk(t).head("ok")
	head.Title = strPtr(strings.Repeat("long ", 40))
	h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, nil)
	h.openTalk(orgA, talkOffer)
	h.drive(h.reply("Yes."))
	if want := "Reply sent in " + strings.Repeat("long ", 12) + "\u2026"; h.status() != want {
		t.Errorf("status %q", h.status())
	}
}

// The end of the session takes a reply with it; a 401 on one is such an end.
func TestAReplyAndTheEndOfTheSession(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	h.f.answerReplies(func() transport.Answer {
		return transport.Answer{Class: transport.Unauthenticated, Status: 401, Sent: true}
	}, false)
	h.drive(h.reply("Yes."))
	if a := h.m.app; !a.expired || h.m.dialog != nil || len(a.replies) != 0 || len(a.drafts) != 0 {
		t.Fatalf("expired %v, dialog %v, drafts %q", a.expired, h.m.dialog != nil, a.drafts)
	}
	h = newReadingHarness(t)
	h.openTalk(orgA, talkOffer)
	h.reply("Yes.")
	canceled := 0
	h.m.app.replies[talkOffer].cancel = func() { canceled++ }
	h.m.expire()
	if canceled != 1 {
		t.Errorf("canceled %d times", canceled)
	}
}

// The person's own messages need no read mark: only what somebody else wrote
// behind the read position is marked, or what may stand before the pane's first
// message.
func TestOwnMessagesAreNotMarked(t *testing.T) {
	t.Parallel()

	me, ben := &api.Ref{ID: idOf(11), Name: "Anna Albers"}, &api.Ref{ID: idOf(12), Name: "Ben Berger"}
	text := strPtr("words")
	own, his := api.ConversationPost{Author: me, Text: text}, api.ConversationPost{Author: ben, Text: text}
	entry := api.ConversationPost{Author: ben, Kind: api.PostSystem, SystemEvent: strPtr("participant_added")}
	for name, c := range map[string]struct {
		posts []api.ConversationPost
		read  int
		cut   int // the first posts the pane does not hold
		marks int
	}{
		"own ones behind the mark":    {[]api.ConversationPost{his, own, own}, 1, 0, 0},
		"own ones alone":              {[]api.ConversationPost{own}, 0, 0, 0},
		"his before the own one":      {[]api.ConversationPost{his, his, own}, 1, 0, 1},
		"a system entry of his":       {[]api.ConversationPost{his, entry}, 1, 0, 1},
		"nobody's":                    {[]api.ConversationPost{his, {Text: text}}, 1, 0, 1},
		"what the pane does not hold": {[]api.ConversationPost{his, his, own, own}, 1, 2, 1},
	} {
		h := newReadingHarness(t)
		page := postsOf(c.posts...)
		page.Data = page.Data[c.cut:]
		head := recordedTalk(t).head("ok")
		head.ReadPosition, head.Unread, head.LastPostPosition = c.read, 0, len(c.posts)
		h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, func(string) transport.Answer { return objectAnswer(page) })
		h.openTalk(orgA, talkOffer)
		if n := len(h.f.readMarks()); n != c.marks {
			t.Errorf("%s: %d marks", name, n)
		}
	}
}
