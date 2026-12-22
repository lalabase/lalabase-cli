package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/gboyke/lalabase-cli/internal/agents"
	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/gateway"
	"github.com/gboyke/lalabase-cli/internal/present"
	"github.com/gboyke/lalabase-cli/internal/queue"
	"github.com/gboyke/lalabase-cli/internal/transport"
	"github.com/gboyke/lalabase-cli/internal/ui/view"
)

// N8: the conversation of the row the cursor rests on.

// onlyPosts are the reads of the preview of a conversation with nothing unread.
func onlyPosts(id string) []string { return []string{"posts " + id + " 30"} }

// After the pause the pane shows the conversation itself: its posts, and where
// something is unread what the conversation is too, whose read position says
// which are new. A row passed reads nothing. Nothing is marked as read, and
// every count stays.
func TestTheCursorPreviewsItsConversation(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.openMessages(orgA)
	seen := []string{}
	h.previewDue()
	if got := h.newReads(&seen); !slices.Equal(got, opened(talkOffer)) {
		t.Fatalf("an unread one read %q", got)
	}
	if got := h.talkText(); h.m.focus != view.List || !strings.Contains(got, "Danke.") || !strings.Contains(got, "2 new\n\nBen Berger  2 Jan 09:02 · new\nHier ist es.") {
		t.Fatalf("focus %d\n%s", h.m.focus, got)
	}
	if c := h.m.objectColumn(); c.Title.String() != "Angebot Relaunch" || c.Notice.String() != "" || c.Offset != len(c.Wrapped) {
		t.Errorf("title %q, notice %q, line %d", c.Title.String(), c.Notice.String(), c.Offset)
	}
	h.press("down")
	passed := h.m.app.previewToken
	h.press("down")
	h.drive(h.feed(gateway.Due{Session: h.m.app.session, Token: passed})...)
	h.drive(h.feed(gateway.Due{Session: h.m.app.session + 1, Token: h.m.app.previewToken})...)
	if got := h.newReads(&seen); len(got) != 0 {
		t.Fatalf("a row that was passed read %q", got)
	}
	h.previewDue()
	if got := h.newReads(&seen); !slices.Equal(got, onlyPosts(talkUntitled)) || h.m.shownConversation() == nil || strings.Contains(h.talkText(), "new") {
		t.Fatalf("a read one read %q\n%s", got, h.talkText())
	}
	// The pause is over once: the timer that fires late reads nothing more.
	h.previewDue()
	if got := h.newReads(&seen); len(got) != 0 {
		t.Errorf("read twice: %q", got)
	}
	if h.m.scheduleConversationPreview() != nil {
		t.Error("a timer runs for what would read nothing")
	}
	if marks := h.f.readMarks(); len(marks) != 0 {
		t.Errorf("a preview marked %v", marks)
	}
	if got := h.m.app.messages.rows[0].Unread; got != 2 || messageCountShown(h.m, orgA) != "3" {
		t.Errorf("unread %d, the count %s", got, messageCountShown(h.m, orgA))
	}
}

// One unread message is enough for the preview to read what the conversation
// is, whose read position says where it begins; none is not.
func TestOneUnreadReadsTheHead(t *testing.T) {
	t.Parallel()

	for unread, want := range map[int][]string{1: opened(talkOffer), 0: onlyPosts(talkOffer)} {
		h := newMessagesHarness(t)
		h.openMessages(orgA)
		h.m.app.messages.rows[0].Unread = unread
		h.previewDue()
		if got := h.f.talkReads(); !slices.Equal(got, want) {
			t.Errorf("unread %d: read %q, want %q", unread, got, want)
		}
	}
}

// Going into a conversation that was previewed reads what the preview did not,
// and marks it as read like any other.
func TestEnterAfterAPreview(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"enter", "right"} {
		h := newReadingHarness(t)
		h.openMessages(orgA)
		h.previewDue()
		seen := h.f.talkReads()
		h.drive(h.press(key))
		if got := h.newReads(&seen); len(got) != 0 {
			t.Errorf("%s: a conversation in the pane was read again: %q", key, got)
		}
		if marks := h.f.readMarks(); len(marks) != 1 || marks[0].id != talkOffer || !strings.Contains(h.talkText(), "2 new") {
			t.Errorf("%s: marked %v", key, marks)
		}
		// Back in the list what was new still says so; the next look has none.
		h.drive(h.press("esc"))
		if !strings.Contains(h.talkText(), "2 new") {
			t.Errorf("%s: beside the list\n%s", key, h.talkText())
		}
		h.drive(h.press("down"))
		h.press("down")
		h.previewDue()
		seen = h.f.talkReads()
		h.drive(h.press(key))
		if got := h.newReads(&seen); !slices.Equal(got, []string{"head " + talkUntitled}) || h.m.app.conversation.head.record.Project != nil {
			t.Errorf("%s: a read one read %q", key, got)
		}
		h.drive(h.press("esc"))
		h.press("up")
		h.press("up")
		h.previewDue()
		if got := h.talkText(); !strings.Contains(got, "Hier ist es.") || strings.Contains(got, "new") {
			t.Errorf("%s: seen before\n%s", key, got)
		}
	}
}

// heldPreview has the preview of the selected conversation wait in the queue for
// its spent budget, and returns its reads.
func (h *harness) heldPreview() (held []<-chan tea.Msg) {
	h.t.Helper()
	h.spendBudgets()
	cmds := h.feed(gateway.Due{Session: h.m.app.session, Token: h.m.app.previewToken})
	batch, _ := cmds[0]().(tea.BatchMsg)
	for _, cmd := range batch {
		held = append(held, h.background(cmd))
	}
	for _, w := range h.m.app.waiters {
		share := w.ticket.ShareKey()
		h.waitFor("the preview in the queue", func() bool { return h.q.Sharers(share) == 1 })
	}
	return held
}

// The cursor moves on: what of the preview waits still is taken back.
func TestAPreviewLeftIsTakenBack(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA)
	held := h.heldPreview()
	h.press("down")
	for _, r := range held {
		h.driveWithin(h.feed(h.receive(r))...)
	}
	if got := h.f.talkReads(); len(held) != 2 || len(got) != 0 || len(h.m.app.waiters) != 0 || h.paneNotice() != "" {
		t.Errorf("%d reads held, read %q, %d waiters, %q", len(held), got, len(h.m.app.waiters), h.paneNotice())
	}
}

// A preview the queue holds for its budget becomes the person's read when they
// go into the conversation: it goes out at once, and once.
func TestAnOpenTakesThePreviewAlong(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"enter", "right"} {
		h := newMessagesHarness(t)
		h.openMessages(orgA)
		held := h.heldPreview()
		if len(held) != 2 || h.paneNotice() != "Loading…" || !strings.HasSuffix(h.talkText(), "Passt dir Donnerstag für die Durchsicht?") {
			t.Fatalf("%s: %d reads, %q\n%s", key, len(held), h.paneNotice(), h.talkText())
		}
		h.driveWithin(h.press(key))
		if got := h.f.talkReads(); !slices.Equal(got, opened(talkOffer)) || h.m.shownConversation() == nil {
			t.Fatalf("%s: read %q", key, got)
		}
		for _, r := range held {
			h.driveWithin(h.feed(h.receive(r))...)
		}
		if got := h.f.talkReads(); len(got) != 2 || strings.Count(h.talkText(), "Hier ist es.") != 1 || h.paneNotice() != "" {
			t.Errorf("%s: read %q, %q\n%s", key, got, h.paneNotice(), h.talkText())
		}
	}
}

// A conversation seen before shows from the memory at once, and is read again
// after the pause.
func TestAPreviewFromTheMemory(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA)
	h.press("down")
	h.press("down")
	h.previewDue()
	h.press("up")
	if h.m.shownConversation() != nil {
		t.Fatal("the row above shows the conversation before it")
	}
	h.press("down")
	if h.m.shownConversation() == nil || h.paneNotice() != "Cached" {
		t.Fatalf("from memory: %q\n%s", h.paneNotice(), h.talkText())
	}
	h.previewDue()
	if got := h.f.talkReads(); len(got) != 2 || h.paneNotice() != "" {
		t.Errorf("read %q, %q", got, h.paneNotice())
	}
	// The list's page from the memory brings the preview of its row, whatever
	// becomes of its own read.
	h.m.focus = view.List
	h.drive(h.choose(orgA))
	h.f.setConversations(func(api.ConversationQuery) transport.Answer { return failing(transport.Temporary, 503) })
	list := h.chooseMessages(orgA)
	if h.m.shownConversation() == nil || h.paneNotice() != "Cached" {
		t.Errorf("before the list was read again: %q\n%s", h.paneNotice(), h.talkText())
	}
	h.drive(list)
	h.previewDue()
	if got := h.f.talkReads(); len(got) != 3 || h.m.app.messages.selected != talkUntitled || h.m.shownConversation() == nil {
		t.Errorf("a list from the memory: read %q", got)
	}
	h.drive(h.press("]"))
	h.drive(h.press("["))
	if h.m.app.conversation == nil || h.m.app.conversation.id != h.m.app.messages.selected {
		t.Errorf("a page from the memory previews nothing: %+v", h.m.app.conversation)
	}
}

// A row that tells of a newer entry has the preview read what is new; as many
// pages as there are, all of them within the previews' budget.
func TestAPreviewFollowsItsRow(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.f.setTalk(nil, longTalk(4))
	h.openMessages(orgA)
	h.previewDue()
	rows := conversationRows(t, orgA)
	rows[0].LastPostAt = "2026-01-04T08:00:00Z"
	h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
	h.f.setTalk(nil, longTalk(120))
	h.drive(h.press("R"))
	seen := h.f.talkReads()
	next := h.feed(gateway.Due{Session: h.m.app.session, Token: h.m.app.previewToken})
	for len(next) > 0 {
		for _, w := range h.m.app.waiters {
			if !w.canceled && w.ticket.Area == gateway.Conversation && w.ticket.Priority != queue.Preview {
				t.Errorf("a read of the preview is the person's: %+v", w.ticket)
			}
		}
		var msgs []tea.Msg
		for _, cmd := range next {
			msgs = append(msgs, messages(t, cmd)...)
		}
		next = h.feed(msgs...)
	}
	want := append(refreshed(talkOffer, 4), "posts "+talkOffer+" 100 after 104")
	if got := h.newReads(&seen); !slices.Equal(got, slices.Sorted(slices.Values(want))) || !strings.Contains(h.talkText(), "message 120") {
		t.Errorf("read %q, want %q", got, want)
	}
	h.previewDue()
	if got := h.newReads(&seen); len(got) != 0 {
		t.Errorf("read again: %q", got)
	}
}

// A preview that failed says so and is left alone until R, which reads the list
// and then the preview once more, or Enter.
func TestAPreviewThatFails(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		key    string
		posts  bool // which part fails
		notice string
		want   []string
	}{
		"the posts, R":     {"R", true, "Could not reach the server. R retry.", onlyPosts(talkOffer)},
		"the posts, Enter": {"enter", true, "Could not reach the server. R retry.", onlyPosts(talkOffer)},
		"the head, R":      {"R", false, "Could not reach the server. R retry.", []string{"head " + talkOffer}},
	} {
		h := newMessagesHarness(t)
		heads, posts := h.f.conversation, h.f.posts
		down := func(string) transport.Answer { return failing(transport.Temporary, 503) }
		if c.posts {
			h.f.setTalk(nil, down)
		} else {
			h.f.setTalk(down, nil)
		}
		h.openMessages(orgA)
		h.previewDue()
		if got := h.paneNotice(); got != c.notice || !strings.Contains(h.talkText(), "Passt dir Donnerstag für die Durchsicht?") {
			t.Fatalf("%s: %q\n%s", name, got, h.talkText())
		}
		h.f.setTalk(heads, posts)
		seen := h.f.talkReads()
		h.drive(h.feed(tea.WindowSizeMsg{Width: 130, Height: 40})...)
		h.previewDue()
		// Nor by a list a mark or a reply reads.
		h.drive(h.m.app.refreshMessages())
		h.previewDue()
		if got := h.newReads(&seen); len(got) != 0 {
			t.Errorf("%s: read again by itself: %q", name, got)
		}
		token := h.m.app.previewToken
		h.drive(h.press(c.key))
		if timer := h.m.app.previewToken != token; timer != (c.key == "R") {
			t.Errorf("%s: a timer runs: %v", name, timer)
		}
		h.previewDue()
		if got := h.newReads(&seen); !slices.Equal(got, c.want) || h.paneNotice() != "" || !strings.Contains(h.talkText(), "2 new") {
			t.Errorf("%s: read %q, want %q, %q", name, got, c.want, h.paneNotice())
		}
	}
}

// What the pane holds of the conversation itself is kept in step like its posts,
// with nothing unread too: from the memory it is read again, and going in finds
// it fresh.
func TestAPreviewRenewsAHeadThatWasRead(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openTalk(orgA, talkUntitled)
	h.drive(h.press("esc"))
	h.drive(h.press("down"))
	h.drive(h.press("up"))
	if h.paneNotice() != "Cached" {
		t.Fatalf("%q", h.paneNotice())
	}
	seen := h.f.talkReads()
	h.previewDue()
	if got := h.newReads(&seen); !slices.Equal(got, opened(talkUntitled)) || h.paneNotice() != "" {
		t.Errorf("read %q, %q", got, h.paneNotice())
	}
	h.drive(h.press("right"))
	if got := h.newReads(&seen); len(got) != 0 || h.paneNotice() != "" {
		t.Errorf("going in: read %q, %q", got, h.paneNotice())
	}
}

// Somebody writes after the list was read: the posts of the preview tell of it
// and the row does not, so the head is read behind them. The messages are new,
// the row counts them, and going in marks them.
func TestThePostsTellMoreThanTheirRow(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.f.setTalk(nil, longTalk(4))
	h.f.reading.positions[talkOffer] = 4
	h.openMessages(orgA)
	seen, lists := h.f.talkReads(), len(h.f.conversationReads())
	h.f.setTalk(nil, func(id string) transport.Answer {
		page, _ := api.DecodeConversationPostsREST(longTalk(6)(id))
		page.Data[5].CreatedAt = "2026-01-04T08:00:00Z"
		return objectAnswer(page)
	})
	if h.m.app.messages.rows[0].Unread != 0 {
		t.Fatal("the row counts it already")
	}
	h.previewDue()
	if got := h.newReads(&seen); !slices.Equal(got, opened(talkOffer)) || !strings.Contains(h.talkText(), "2 new") {
		t.Fatalf("read %q\n%s", got, h.talkText())
	}
	if h.m.app.messages.rows[0].Unread != 2 || len(h.f.conversationReads()) != lists+1 {
		t.Errorf("the row counts %d, %d reads of the lists", h.m.app.messages.rows[0].Unread, len(h.f.conversationReads())-lists)
	}
	h.previewDue()
	h.drive(h.press("right"))
	if marks := h.f.readMarks(); len(marks) != 1 || len(h.newReads(&seen)) != 0 {
		t.Errorf("marked %v", marks)
	}
}

// Somebody writes after the preview, and the list knows nothing of it. Going in,
// what the client then learns brings the message into the pane: the head names a
// later entry than the posts end with, or, where the head was read too, the
// answer to the mark still counts something unread.
func TestGoingInShowsWhatCameSinceThePreview(t *testing.T) {
	t.Parallel()

	const old, late = "2026-01-02T09:03:00Z", "2026-01-04T08:00:00Z" // old is the row's
	talk := func(n int) func(string) transport.Answer {
		return func(id string) transport.Answer {
			page, _ := api.DecodeConversationPostsREST(longTalk(n)(id))
			for i := range page.Data {
				page.Data[i].CreatedAt = old
			}
			if n > 5 {
				page.Data[5].CreatedAt = late
			}
			return objectAnswer(page)
		}
	}
	for name, c := range map[string]struct {
		read        int // how far the person has read
		marks       int
		first, then []string // the reads of the preview, and of going in
	}{
		"nothing unread": {5, 1, onlyPosts(talkOffer), []string{"head " + talkOffer, "posts " + talkOffer + " 100 after 5"}},
		"one unread":     {4, 2, opened(talkOffer), []string{"posts " + talkOffer + " 100 after 5"}},
	} {
		for _, key := range []string{"enter", "right"} {
			h := newReadingHarness(t)
			h.f.setTalk(nil, talk(5))
			h.f.reading.positions[talkOffer] = c.read
			h.openMessages(orgA)
			seen := []string{}
			h.previewDue()
			if got := h.newReads(&seen); !slices.Equal(got, c.first) {
				t.Errorf("%s: the preview read %q", name, got)
			}
			heads := h.f.conversation
			h.f.setTalk(func(id string) transport.Answer {
				head, _ := api.DecodeConversationREST(heads(id))
				head.LastPostAt, head.LastPostPosition = late, 6
				return headAnswer(head)
			}, talk(6))
			h.drive(h.press(key))
			if got := h.shownMessages(); !slices.Equal(got, talkMessages(1, 6)) {
				t.Errorf("%s, %s: the pane holds %q", name, key, got)
			}
			if got := h.newReads(&seen); !slices.Equal(got, c.then) {
				t.Errorf("%s, %s: going in read %q", name, key, got)
			}
			if marks := h.f.readMarks(); len(marks) != c.marks || h.m.app.messages.rows[0].Unread != 0 {
				t.Errorf("%s, %s: %d marks, the row counts %d", name, key, len(marks), h.m.app.messages.rows[0].Unread)
			}
		}
	}
}

// The same where nothing is marked: the counts are read, and the message all the
// same. A head that names a later entry than any message has them read once.
func TestALaterEntryIsLookedForOnce(t *testing.T) {
	t.Parallel()

	const late = "2026-01-04T08:00:00Z"
	h := newMessagesHarness(t)
	h.f.setTalk(func(string) transport.Answer {
		head := recordedTalk(t).head("ok")
		head.LastPostAt = late
		return headAnswer(head)
	}, nil)
	rows := conversationRows(t, orgA)
	rows[0].Unread = 0
	h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
	h.openMessages(orgA)
	seen, lists := []string{}, len(h.f.conversationReads())
	h.previewDue()
	h.drive(h.press("enter"))
	want := append(opened(talkOffer), "posts "+talkOffer+" 100 after 4")
	if got := h.newReads(&seen); !slices.Equal(got, slices.Sorted(slices.Values(want))) || len(h.f.conversationReads()) != lists+1 {
		t.Errorf("read %q and %d times the list", got, len(h.f.conversationReads())-lists)
	}
	h.drive(h.press("esc"))
	rows[0].LastPostAt, rows[0].Unread = late, 2
	h.drive(h.press("R"))
	h.previewDue()
	if got := h.newReads(&seen); len(got) != 0 {
		t.Errorf("the list names the entry the head did: read %q", got)
	}
}

// What the client learns has no posts read that failed, or that nobody sees.
func TestWhatIsLearnedReadsNoPostsUnasked(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.f.setTalk(func(string) transport.Answer {
		head := recordedTalk(t).head("ok")
		head.LastPostAt = "2026-01-04T08:00:00Z"
		return headAnswer(head)
	}, func(string) transport.Answer { return failing(transport.Refused, 422) }) // which the queue does not retry
	h.openMessages(orgA)
	batch, _ := h.feed(gateway.Due{Session: h.m.app.session, Token: h.m.app.previewToken})[0]().(tea.BatchMsg)
	for _, cmd := range slices.Backward(batch) { // the posts fail first
		h.drive(cmd)
	}
	if got := h.f.talkReads(); !slices.Equal(got, opened(talkOffer)) {
		t.Errorf("posts that failed: read %q", got)
	}

	h = newReadingHarness(t)
	h.f.editMark(func(m api.ConversationMark) api.ConversationMark { m.Unread = 1; return m })
	h.feed(tea.WindowSizeMsg{Width: 60, Height: 30})
	landed, open := h.openWithMarkHeld(talkOffer)
	h.drive(h.press("esc"))
	open()
	h.drive(h.feed(h.receive(landed))...)
	if got := h.f.talkReads(); !slices.Equal(got, opened(talkOffer)) || h.m.app.conversation == nil {
		t.Errorf("one column, on the list: read %q", got)
	}
	// Going in looks for it.
	seen := h.f.talkReads()
	h.drive(h.press("enter"))
	if got := h.newReads(&seen); !slices.Contains(got, "posts "+talkOffer+" 100 after 4") {
		t.Errorf("one column, going in: read %q", got)
	}
}

// A head that names a later entry lands where the posts cannot be read on: they
// are still out, or the pane is not in sight. They are read as soon as they can
// be, or by going in.
func TestALaterEntryIsNotForgotten(t *testing.T) {
	t.Parallel()

	const late = "2026-01-04T08:00:00Z"
	later := func(h *harness) {
		h.f.setTalk(func(string) transport.Answer {
			head := recordedTalk(t).head("ok")
			head.LastPostAt = late
			return headAnswer(head)
		}, nil)
	}
	on := "posts " + talkOffer + " 100 after 4"

	h := newMessagesHarness(t)
	later(h)
	h.openMessages(orgA)
	batch, _ := h.feed(gateway.Due{Session: h.m.app.session, Token: h.m.app.previewToken})[0]().(tea.BatchMsg)
	h.drive(batch...) // the head first
	if got, want := h.f.talkReads(), append(opened(talkOffer), on); !slices.Equal(got, slices.Sorted(slices.Values(want))) {
		t.Errorf("the posts out: read %q", got)
	}

	h = newMessagesHarness(t)
	h.feed(tea.WindowSizeMsg{Width: 60, Height: 30})
	h.openTalk(orgA, talkOffer)
	later(h)
	seen := h.f.talkReads()
	refresh, _ := h.press("R")().(tea.BatchMsg)
	h.press("esc")
	h.drive(refresh[1]) // the posts first
	h.drive(refresh[0])
	if got := h.newReads(&seen); len(got) != 2 {
		t.Errorf("one column, on the list: read %q", got)
	}
	h.drive(h.press("enter"))
	if got := h.newReads(&seen); !slices.Equal(got, []string{on}) {
		t.Errorf("going in: read %q", got)
	}
}

// Whose read it is that follows what was learned: the person's while the pane is
// theirs, also from the agents over it, with every budget spent; else the
// preview's.
func TestWhoseReadFollows(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		keys []string
		prio queue.Priority
	}{
		"in the pane":   {nil, queue.User},
		"in the agents": {[]string{"A"}, queue.User},
		"on the list":   {[]string{"esc"}, queue.Preview},
	} {
		h := newMessagesHarness(t)
		h.withWatcher(agentOn(6, agents.Working, h.now))
		h.openTalk(orgA, talkOffer)
		for _, key := range c.keys {
			h.press(key)
		}
		if cmd := h.m.readOn(h.m.app.conversation); cmd == nil || len(h.m.app.waiters) != 1 {
			t.Fatalf("%s: nothing is read", name)
		}
		for _, w := range h.m.app.waiters {
			if w.ticket.Priority != c.prio {
				t.Errorf("%s: priority %d, want %d", name, w.ticket.Priority, c.prio)
			}
		}
	}
}

// A mark that ends when the pane shows another conversation has nothing read
// for that one.
func TestAMarkOfAnotherConversationReadsNothing(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.f.editMark(func(m api.ConversationMark) api.ConversationMark { m.Unread = 1; return m })
	landed, open := h.openWithMarkHeld(talkOffer)
	h.drive(h.press("esc"))
	h.press("down")
	h.previewDue()
	seen := h.f.talkReads()
	open()
	h.drive(h.feed(h.receive(landed))...)
	if got := h.newReads(&seen); len(got) != 0 {
		t.Errorf("read %q", got)
	}
}

// A server that goes on counting something unread behind the last message has it
// asked for once, not for ever.
func TestAMarkThatStillCountsReadsOnce(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.f.editMark(func(m api.ConversationMark) api.ConversationMark { m.Unread = 1; return m })
	h.openTalk(orgA, talkOffer)
	want := append(opened(talkOffer), "posts "+talkOffer+" 100 after 4")
	if got := h.f.talkReads(); !slices.Equal(got, slices.Sorted(slices.Values(want))) || len(h.f.readMarks()) != 1 {
		t.Errorf("read %q, %d marks", got, len(h.f.readMarks()))
	}
}

// The head comes from the memory and its read is lost, while the posts land:
// they are no news of it, so the arrow asks for it again.
func TestPostsAreNoNewsOfAHeadFromTheMemory(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openTalk(orgA, talkUntitled)
	h.drive(h.press("esc"))
	h.drive(h.press("up"))
	h.drive(h.press("down"))
	d := h.m.app.conversation
	if d.heard(); d.head.asOf != "" || d.posts.asOf != "" {
		t.Errorf("from the memory: the head follows %q, the posts %q", d.head.asOf, d.posts.asOf)
	}
	d.posts.fresh(h.now)
	if d.heard(); d.head.asOf != "" || d.posts.asOf == "" {
		t.Errorf("the head follows %q, the posts %q", d.head.asOf, d.posts.asOf)
	}
}

// The cursor rests on a conversation, and the person reads it in the browser:
// the list R reads counts nothing any more, and the line of what is new goes
// with the number. Enter marks nothing the server has as read.
func TestReadElsewhereBesideItsPreview(t *testing.T) {
	t.Parallel()

	for _, fast := range []bool{false, true} {
		h := newReadingHarness(t)
		h.openMessages(orgA)
		h.previewDue()
		h.f.reading.positions[talkOffer] = 4
		seen := h.f.talkReads()
		h.drive(h.press("R"))
		if !fast {
			h.previewDue()
			if h.m.app.messages.rows[0].Unread != 0 || strings.Contains(h.talkText(), "new") {
				t.Errorf("after R:\n%s", h.talkText())
			}
		}
		h.drive(h.press("enter"))
		if got := h.newReads(&seen); !slices.Equal(got, []string{"head " + talkOffer}) || strings.Contains(h.talkText(), "new") {
			t.Errorf("fast %v: read %q\n%s", fast, got, h.talkText())
		}
		if marks := h.f.readMarks(); len(marks) != 0 {
			t.Errorf("fast %v: marked %v", fast, marks)
		}
	}
	// With the focus on the pane the line outlives such a list: it is being read.
	h := newMessagesHarness(t) // a server without the mark
	h.openTalk(orgA, talkOffer)
	h.m.app.messages.rows[0].Unread = 0
	rows := conversationRows(t, orgA)
	rows[0].Unread = 0
	h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
	seen := h.f.talkReads()
	h.drive(h.m.app.refreshMessages())
	if got := h.newReads(&seen); len(got) != 0 || !strings.Contains(h.talkText(), "2 new") {
		t.Errorf("in the pane: read %q\n%s", got, h.talkText())
	}
}

// Read elsewhere, a conversation without a title loses the line of what is new
// as any other, also where an older head lands after the list that knows of it,
// and also the second time.
func TestReadElsewhereWithoutATitle(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	unread := 2
	head := func(unread int) func(string) transport.Answer {
		return func(string) transport.Answer {
			head := recordedTalk(t).head("ok")
			head.Title, head.Unread = nil, unread
			if unread == 0 {
				head.ReadPosition = 4
			}
			return headAnswer(head)
		}
	}
	list := func(n int) {
		rows := conversationRows(t, orgA)
		rows[0].Title, rows[0].Unread = nil, n
		h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
	}
	list(unread)
	h.f.setTalk(head(2), nil)
	h.openMessages(orgA)
	h.previewDue()
	for i := range 2 {
		// The list knows of it first.
		list(0)
		h.drive(h.press("R"))
		h.previewDue()
		if !strings.Contains(h.talkText(), "2 new") {
			t.Fatalf("%d: an old head without its line", i)
		}
		h.f.setTalk(head(0), nil)
		h.drive(h.press("R"))
		h.previewDue()
		h.drive(h.press("R"))
		h.previewDue()
		if strings.Contains(h.talkText(), "new") {
			t.Fatalf("%d: read elsewhere\n%s", i, h.talkText())
		}
		// Unread again, under the same entry.
		list(2)
		h.f.setTalk(head(2), nil)
		h.drive(h.press("R"))
		h.previewDue()
		if !strings.Contains(h.talkText(), "2 new") {
			t.Fatalf("%d: unread again\n%s", i, h.talkText())
		}
	}
}

// What the list says otherwise than the head has it read again: more unread
// under the same entry, another title, which the core changes without an entry.
func TestAListThatSaysOtherwiseHasTheHeadRead(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*api.ConversationHead){
		"more unread":   func(head *api.ConversationHead) { head.Unread = 3 },
		"another title": func(head *api.ConversationHead) { head.Title = strPtr("Neuer Name") },
	} {
		h := newMessagesHarness(t)
		h.openMessages(orgA)
		h.previewDue()
		rows, head := conversationRows(t, orgA), recordedTalk(t).head("ok")
		change(&rows[0].ConversationHead)
		change(&head.ConversationHead)
		h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
		h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, nil)
		seen := h.f.talkReads()
		h.drive(h.press("R"))
		h.previewDue()
		if got := h.newReads(&seen); !slices.Equal(got, []string{"head " + talkOffer}) {
			t.Errorf("%s: read %q", name, got)
		}
		if c := h.m.objectColumn(); c.Title.String() != titleOf(head.ConversationHead) || !strings.Contains(h.talkText(), fmt.Sprintf("%d new", head.Unread)) {
			t.Errorf("%s: %q\n%s", name, c.Title.String(), h.talkText())
		}
	}
}

// A list and a head that never agree: the head is read once for what the list
// says, not each time the counts bring the same list again.
func TestAListAndAHeadThatDisagree(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.f.setTalk(func(string) transport.Answer {
		head := recordedTalk(t).head("ok")
		head.Unread = 0
		return headAnswer(head)
	}, nil)
	h.serveConversations(map[string][]api.ConversationRow{orgA: conversationRows(t, orgA)})
	h.openMessages("") // its page is the counts' too
	for range 5 {
		h.previewDue()
	}
	if heads := len(h.f.talkReads()) - 1; heads > 2 || len(h.f.conversationReads()) > 3 {
		t.Errorf("read %q and %d times the list", h.f.talkReads(), len(h.f.conversationReads()))
	}
}

// The agents opened from the pane take its focus and give it back: a list that
// lands meanwhile leaves what the person reads as it is.
func TestTheAgentsLeaveWhatIsReadAlone(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.withWatcher(agentOn(6, agents.Working, h.now))
	h.openTalk(orgA, talkOffer)
	h.press("A")
	rows := conversationRows(t, orgA)
	rows[0].Unread = 0
	h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
	seen := h.f.talkReads()
	h.drive(h.m.app.refreshMessages())
	h.drive(h.press("esc"))
	if got := h.newReads(&seen); h.m.focus != view.Object || len(got) != 0 || !strings.Contains(h.talkText(), "2 new") {
		t.Errorf("focus %d, read %q\n%s", h.m.focus, got, h.talkText())
	}
}

// R on the list reads a head that failed once more, with nothing unread too.
func TestRReadsAFailedHeadOfAReadConversation(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	heads := h.f.conversation
	h.f.setTalk(func(string) transport.Answer { return failing(transport.Temporary, 503) }, nil)
	h.openTalk(orgA, talkUntitled)
	h.drive(h.press("esc"))
	if got := h.paneNotice(); got != "Could not reach the server. R retry." {
		t.Fatalf("%q", got)
	}
	h.f.setTalk(heads, nil)
	seen := h.f.talkReads()
	h.drive(h.press("R"))
	h.previewDue()
	if got := h.newReads(&seen); !slices.Equal(got, []string{"head " + talkUntitled}) || h.paneNotice() != "" {
		t.Errorf("read %q, %q", got, h.paneNotice())
	}
}

// Nobody knows the end of a mark, and by the list the server has it. Of a head
// that was never read the pane does not say that it is less far.
func TestAMarkOfAHeadNotReadSaysNothing(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.openMessages(orgA)
	d := h.m.app.selectedConversation()
	h.m.app.conversationMarks[d.id] = &conversationMark{conversation: d.id, position: 4, err: present.NewInline("lost")}
	if got := h.m.app.markNotice(d); got.String() != "" {
		t.Errorf("never read: %q", got)
	}
	d.head.known = true
	if got := h.m.app.markNotice(d); got.String() != "lost" {
		t.Errorf("read, less far: %q", got)
	}
}

// Another title in the list is the pane's too while the row is all it has.
func TestThePaneFollowsTheNameOfItsRow(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA)
	h.press("down")
	h.press("down")
	h.previewDue()
	rows := conversationRows(t, orgA)
	rows[2].Title = strPtr("Neuer Name")
	h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
	h.drive(h.press("R"))
	if got := h.m.objectColumn().Title.String(); got != "Neuer Name" {
		t.Errorf("the pane is named %q", got)
	}
	// Once the conversation was read it knows better than a row read before it.
	h = newMessagesHarness(t)
	h.f.setTalk(func(string) transport.Answer {
		head := recordedTalk(t).head("ok")
		head.Title = strPtr("Neuer Name")
		return headAnswer(head)
	}, nil)
	h.openMessages(orgA)
	h.previewDue()
	h.drive(h.feed(tea.WindowSizeMsg{Width: 130, Height: 40})...)
	if got := h.m.objectColumn().Title.String(); got != "Neuer Name" {
		t.Errorf("read since its row was, the pane is named %q", got)
	}
}

// The list tells of a newer entry while the preview is still out: it is not
// asked for a second time, and the news stays for the next look.
func TestAPreviewStillOutIsReadOnce(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA)
	held := h.heldPreview()
	h.m.app.messages.rows[0].LastPostAt = "2026-01-04T08:00:00Z"
	if cmds := h.feed(gateway.Due{Session: h.m.app.session, Token: h.m.app.previewToken}); len(held) != 2 || len(cmds) != 0 || len(h.m.app.waiters) != 2 {
		t.Errorf("%d reads held, %d more, %d waiters", len(held), len(cmds), len(h.m.app.waiters))
	}
	if h.m.scheduleConversationPreview() == nil {
		t.Error("the news is lost")
	}
}

// That a conversation takes no reply is said where k would stand: with the
// focus on it, not for each one the cursor passes.
func TestNoReplyIsSaidInThePaneAlone(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA)
	h.press("down")
	h.previewDue()
	if d := h.m.shownConversation(); d == nil || d.id != talkAlone || h.paneNotice() != "" {
		t.Fatalf("beside the list: %q", h.paneNotice())
	}
	h.drive(h.press("right"))
	if got := h.paneNotice(); !strings.HasPrefix(got, "No reply possible") {
		t.Errorf("in the pane: %q", got)
	}
}

// Where no preview is due: a pane that is not in sight, a dialog or the agents
// in front, an ended session, a server that reads no conversation, no row.
func TestWhereNothingIsPreviewed(t *testing.T) {
	t.Parallel()

	for name, away := range map[string]func(h *harness){
		"one column":  func(h *harness) { h.feed(tea.WindowSizeMsg{Width: 60, Height: 30}) },
		"too small":   func(h *harness) { h.feed(tea.WindowSizeMsg{Width: 20, Height: 5}) },
		"a dialog":    func(h *harness) { h.m.mode = Dialog },
		"the agents":  func(h *harness) { h.press("A") },
		"the session": func(h *harness) { h.m.app.expired = true },
		"no row":      func(h *harness) { h.m.app.messages.rows = nil },
	} {
		h := newMessagesHarness(t)
		h.withWatcher(agentOn(6, agents.Working, h.now))
		h.openMessages(orgA)
		token := h.m.app.previewToken
		away(h)
		h.drive(h.feed(gateway.Due{Session: h.m.app.session, Token: token})...)
		h.previewDue()
		if got := h.f.talkReads(); len(got) != 0 {
			t.Errorf("%s: read %q", name, got)
		}
		if cmd := h.m.scheduleConversationPreview(); cmd != nil {
			t.Errorf("%s: a timer runs", name)
		}
	}
	h := newFactsHarness(t)
	h.openMessages(orgA)
	h.previewDue()
	if got := h.f.talkReads(); len(got) != 0 || h.m.scheduleConversationPreview() != nil {
		t.Errorf("a server that reads none: %q", got)
	}
	// Without the gateway's events there are no timers.
	h = newMessagesHarness(t)
	h.openMessages(orgA)
	h.m.app.deps.Events = nil
	if h.m.scheduleConversationPreview() != nil {
		t.Error("a timer without events")
	}
	// A pane that comes into sight has its preview due.
	h = newMessagesHarness(t)
	h.feed(tea.WindowSizeMsg{Width: 60, Height: 30})
	h.openMessages(orgA)
	token := h.m.app.previewToken
	h.feed(tea.WindowSizeMsg{Width: 120, Height: 30})
	if h.m.app.previewToken == token {
		t.Error("a wider terminal sets no timer")
	}
	h.previewDue()
	if got := h.f.talkReads(); len(got) != 2 {
		t.Errorf("a wider terminal read %q", got)
	}
}

// The door from the inbox opens a conversation as the person's: the row the
// list had selected is not previewed beside it.
func TestTheDoorPreviewsNoOther(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA) // its page is in the memory now
	far := idOf(720030)
	h.aboutTalks(far)
	h.drive(h.choose(orgA))
	seen := h.f.talkReads()
	h.drive(h.press("enter"))
	h.previewDue()
	if got := h.newReads(&seen); !slices.Equal(got, opened(far)) || h.m.app.conversation.id != far {
		t.Errorf("read %q", got)
	}
}

// What the server says of the conversation is taken in a preview as well: read
// elsewhere, its row and the counts follow; more unread than the list knew, the
// counts are read, as no mark will do it.
func TestThePreviewAndTheCounts(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct{ row, unread, lists int }{
		"read elsewhere":        {2, 0, 1},
		"as the list says":      {2, 2, 0},
		"new since the list":    {0, 1, 1},
		"nothing new, as known": {0, 0, 0},
	} {
		h := newReadingHarness(t)
		h.f.setTalk(func(string) transport.Answer {
			head := recordedTalk(t).head("ok")
			head.Unread = c.unread
			return headAnswer(head)
		}, nil)
		h.openMessages(orgA)
		h.m.app.messages.rows[0].Unread = c.row
		if c.row == 0 {
			// Its head is from the memory: it is read again.
			head := &h.m.app.selectedConversation().head
			head.known, head.cached = true, true
		}
		lists := len(h.f.conversationReads())
		h.previewDue()
		if got := h.m.app.messages.rows[0].Unread; got != c.unread || len(h.f.conversationReads())-lists != c.lists {
			t.Errorf("%s: unread %d, %d reads of the list", name, got, len(h.f.conversationReads())-lists)
		}
	}
}

// New is what somebody else wrote behind the read position: the person's own
// message there and a system entry carry no word, nor does what was read.
func TestEachNewMessageSaysSo(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	anna := &api.Ref{ID: idOf(11), Name: "Anna Albers"}
	h.f.setTalk(func(string) transport.Answer {
		head := recordedTalk(t).head("ok")
		head.ReadPosition, head.Unread = 1, 2
		return headAnswer(head)
	}, func(string) transport.Answer {
		return objectAnswer(postsOf(
			api.ConversationPost{Text: strPtr("read")},
			api.ConversationPost{Text: strPtr("first")},
			api.ConversationPost{Text: strPtr("own"), Author: anna},
			api.ConversationPost{Kind: api.PostSystem, SystemEvent: strPtr("participant_added")},
			api.ConversationPost{Text: strPtr("second")},
		))
	})
	h.openMessages(orgA)
	h.previewDue()
	c := h.m.objectColumn()
	at := "  " + timeOf("2026-01-03T09:00:00Z", h.now, time.UTC)
	want := []string{
		"Angebot Relaunch", "Nordlicht GmbH · Website-Relaunch", "Ben Berger, Anna Albers (you)", "", "Unknown user" + at, "read", "", "2 new", "",
		"Unknown user" + at + " · new", "first", "", "Anna Albers (you)" + at, "own", "",
		"Unknown user added somebody. ·" + at[1:], "", "Unknown user" + at + " · new", "second",
	}
	if got := c.Wrapped; !slices.Equal(got, want) {
		t.Fatalf("%q\nwant\n%q", got, want)
	}
	for i, line := range want {
		word := strings.HasSuffix(line, "new")
		if got := c.Styles[i].StyleAt(max(0, len(line)-1)) == present.New; got != word {
			t.Errorf("%q: the last word drawn as new: %v", line, got)
		}
	}
	if !c.Styles[7].Rule {
		t.Error("no rule beside how many are new")
	}
	if head, line := c.Styles[9], want[9]; head.StyleAt(0) != present.Author || head.StyleAt(len("Unknown user")+3) != present.Faint ||
		head.StyleAt(len(line)-len("new")-1) != present.Faint || c.Styles[1].StyleAt(0) != present.Faint {
		t.Errorf("the author and the time of a new message: %+v", head)
	}
}
