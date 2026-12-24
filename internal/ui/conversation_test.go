package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/cache"
	"github.com/lalabase/lalabase-cli/internal/gateway"
	"github.com/lalabase/lalabase-cli/internal/present"
	"github.com/lalabase/lalabase-cli/internal/transport"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
)

// N2a: the conversation in the object pane.

// Enter reads what the conversation is and its newest posts, and shows them
// oldest first under its head: who wrote each, when, the words, the files; the
// person's own marked by the id, not by the name.
func TestEnterOpensTheConversation(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA)
	if len(h.f.talkReads()) != 0 {
		t.Fatalf("the list read %q", h.f.talkReads())
	}
	h.narrow()
	open := h.press("enter")
	if d := h.m.app.conversation; !d.head.loading || !d.posts.loading || h.paneNotice() != "Loading…" {
		t.Fatalf("while it is read: %q, head %v, posts %v", h.paneNotice(), d.head.loading, d.posts.loading)
	}
	h.drive(open)
	if got := h.f.talkReads(); !slices.Equal(got, opened(talkOffer)) {
		t.Fatalf("read %q", got)
	}
	want := `Angebot Relaunch
Nordlicht GmbH · Website-Relaunch
Ben Berger, Anna Albers (you)

Ben Berger  2 Jan 09:00
Guten Morgen Anna, das Angebot ist fertig.

Anna Albers (you)  2 Jan 09:01
Danke.
Ich lese es heute.

2 new

Ben Berger  2 Jan 09:02 · new
Hier ist es.
test_document.pdf · application/pdf · 452 B

Ben Berger  2 Jan 09:03 · new
Passt dir Donnerstag für die Durchsicht?`
	c := h.m.objectColumn()
	if h.m.focus != view.Object || c.Title.String() != "Angebot Relaunch" || c.Notice.String() != "" || h.talkText() != want {
		t.Fatalf("focus %d, title %q, notice %q\n%s", h.m.focus, c.Title.String(), c.Notice.String(), h.talkText())
	}
	for i, line := range c.Wrapped {
		if tone, ok := map[string]present.Style{"Ben Berger  2": present.Author, "Anna Albers (": present.Own}[line[:min(13, len(line))]]; ok && c.Styles[i].StyleAt(0) != tone {
			t.Errorf("%q in style %v", line, c.Styles[i].StyleAt(0))
		}
	}
	// In a wide pane the facts stand in the bar, and not in the text.
	h.feed(tea.WindowSizeMsg{Width: 200, Height: 40})
	c = h.m.objectColumn()
	var bar []string
	for _, l := range c.Meta {
		bar = append(bar, l.Text.String())
	}
	if got := strings.Join(bar, "|"); got != "Organisation|Nordlicht GmbH||Project|Website-Relaunch||People|Ben Berger|Anna Albers (you)" {
		t.Errorf("bar %q", got)
	}
	if got := strings.Join(c.Wrapped[:3], "|"); got != "Angebot Relaunch||Ben Berger  2 Jan 09:00" {
		t.Errorf("head %q", got)
	}
	// What acts here stands in it where no field has the keys.
	h = newMessagesHarness(t)
	h.setToken(boolPtr(true))
	h.openTalk(orgA, talkOffer)
	if got := h.actionsOf(); !slices.Equal(got, []string{"R refresh"}) {
		t.Errorf("actions %q", got)
	}
}

// A system entry is one faint line: a sentence per key the client knows, a
// general one for any other, never the person it is about. An erased account
// is unknown.
func TestASystemEntryIsOneSentence(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.narrow()
	h.openTalk(orgA, talkAlone)
	if got := h.talkText(); !strings.HasSuffix(got, "Danke, dann bin ich raus.\n\nAnna Albers removed somebody. · 1 Jan 09:02") {
		t.Fatalf("%s", got)
	}
	if c := h.m.objectColumn(); c.Styles[len(c.Wrapped)-1].StyleAt(0) != present.Faint {
		t.Error("the entry is not faint")
	}
	if got := h.talkText(); strings.Contains(got, "Website") || !strings.Contains(got, "Übergabe\nNordlicht GmbH\nAnna Albers (you)\n") {
		t.Errorf("without a project:\n%s", got)
	}
	ben := &api.Ref{ID: idOf(12), Name: "Ben"}
	for key, want := range map[string]string{
		"participant_added": "Ben added somebody.", "participant_removed": "Ben removed somebody.",
		"invitation_accepted": "Ben accepted an invitation and takes part now.", "membership_ended": "Somebody no longer takes part.",
		"successor_joined": "A successor joined, agreed by Ben.", "title_changed": "The conversation was changed.",
	} {
		if got := systemEntry(api.ConversationPost{SystemEvent: &key, Author: ben}); got != want {
			t.Errorf("%s: %q", key, got)
		}
	}
	if got := systemEntry(api.ConversationPost{Author: ben}); got != "The conversation was changed." {
		t.Errorf("without a key: %q", got)
	}
	added := "participant_added"
	if got := systemEntry(api.ConversationPost{SystemEvent: &added}); got != "Unknown user added somebody." {
		t.Errorf("without an author: %q", got)
	}
}

// What a message may lack has words of its own, and a page that has older
// posts before it says so.
func TestAMessageWithoutWordsAndAPageWithOlderPosts(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	older, size := true, int64(2048)
	h.f.setTalk(nil, func(string) transport.Answer {
		page := postsOf(
			api.ConversationPost{Files: []api.Attachment{{Filename: "plan.pdf", ByteSize: &size}, {Filename: " "}}},
			api.ConversationPost{WithdrawnFiles: 1},
			api.ConversationPost{Text: strPtr(" \n"), WithdrawnFiles: 2, Author: &api.Ref{ID: idOf(66)}},
			api.ConversationPost{},
		)
		page.Meta.Older = &older
		return objectAnswer(page)
	})
	h.openTalk(orgA, talkUntitled)
	want := `Older messages: ctrl+u at the top.

Unknown user  3 Jan 09:00
plan.pdf · type unknown · 2.0 KiB
Unnamed file · type unknown · size unknown

Unknown user  3 Jan 09:00
1 file taken back

Unknown user  3 Jan 09:00
2 files taken back

Unknown user  3 Jan 09:00
No text`
	if _, got, _ := strings.Cut(h.talkText(), "\n\n"); got != want {
		t.Fatalf("%s", got)
	}
	h = newMessagesHarness(t)
	h.f.setTalk(nil, func(string) transport.Answer { return objectAnswer(postsOf()) })
	h.openTalk(orgA, talkUntitled)
	if got := h.paneNotice(); got != "No messages." {
		t.Errorf("without a post: %q", got)
	}
}

// A message is told from another by what the server says of it alone: who
// wrote it by the account and not by the name, a system entry by its kind.
// Words stand indented, so none of them passes for the line of an author, and
// characters nobody sees are no words.
func TestAMessageIsWhatTheServerSays(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	namesake := &api.Ref{ID: idOf(66), Name: "Anna Albers"}
	h.f.setTalk(nil, func(string) transport.Answer {
		return objectAnswer(postsOf(
			api.ConversationPost{Author: namesake, Text: strPtr("Not me.")},
			api.ConversationPost{Author: namesake, Kind: "poll", Text: strPtr("Which day?\nBen Berger  3 Jan 09:00")},
			api.ConversationPost{Author: namesake, Text: strPtr(" \u200b" + override)},
		))
	})
	h.openTalk(orgA, talkUntitled)
	want := `Anna Albers  3 Jan 09:00
  Not me.

Anna Albers  3 Jan 09:00
  Which day?
  Ben Berger  3 Jan 09:00

Anna Albers  3 Jan 09:00
  No text`
	c := h.m.objectColumn()
	var lines []string
	for i, line := range c.Wrapped {
		lines = append(lines, strings.Repeat(" ", c.Styles[i].Indent)+line)
	}
	if _, got, _ := strings.Cut(strings.Join(lines, "\n"), "\n\n"); got != want {
		t.Fatalf("%s", got)
	}
}

// The title, the names, the words, a file's name and its type, the project:
// all of them foreign, all cleaned.
func TestAHostileConversationReachesNoTerminal(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openTalk(orgB, talkHostile)
	for _, width := range []int{120, 200} {
		h.feed(tea.WindowSizeMsg{Width: width, Height: 40})
		screen := h.rendered()
		for _, bad := range []string{"\x1b[31mred", "\x1b]52", "\x1b]0;", "\x1b[2J", "\x07", override} {
			if strings.Contains(screen, bad) {
				t.Errorf("%d columns: %q reached the screen", width, bad)
			}
		}
		for _, want := range []string{"evil", "Mallory", "second line", "voice.pdf", "added somebody.", "ject"} {
			if !strings.Contains(screen, want) {
				t.Errorf("%d columns: no %q:\n%s", width, want, screen)
			}
		}
	}
}

// The arrow opens it as Enter does. A row the cursor passes reads nothing (the
// preview waits for the pause); back on a conversation opened before, the pane
// shows it from memory, and Enter reads it once more.
func TestAConversationIsReadOnceForItsLooks(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA)
	h.drive(h.press("down"))
	h.drive(h.press("pgdown"))
	h.drive(h.press("pgup"))
	h.drive(h.press("up"))
	h.drive(h.feed(tea.WindowSizeMsg{Width: 130, Height: 40})...)
	if n := len(h.f.talkReads()); n != 0 || h.m.objectColumn().Title.String() != "Angebot Relaunch" {
		t.Fatalf("%d reads for rows the cursor passed", n)
	}
	h.drive(h.press("right"))
	if got := h.f.talkReads(); !slices.Equal(got, opened(talkOffer)) || h.m.shownConversation() == nil {
		t.Fatalf("the arrow read %q", got)
	}
	// Beside the list it stays while its row is the selected one, and neither
	// the arrow nor a resize nor Enter reads it again.
	h.drive(h.press("left"))
	if h.m.focus != view.List || h.m.shownConversation() == nil {
		t.Fatal("the pane lost the conversation beside its row")
	}
	h.drive(h.press("right"))
	h.drive(h.feed(tea.WindowSizeMsg{Width: 120, Height: 40})...)
	h.drive(h.press("esc"))
	h.drive(h.press("enter"))
	if n := len(h.f.talkReads()); n != 2 {
		t.Fatalf("a fresh conversation was read again: %d reads", n)
	}
	h.drive(h.press("esc"))
	h.drive(h.press("down"))
	if h.m.shownConversation() != nil || !strings.HasPrefix(h.talkText(), "Übergabe") || strings.Contains(h.talkText(), "Hier ist es.") {
		t.Fatal("the next row shows the conversation before it")
	}
	h.drive(h.press("up"))
	if got := h.paneNotice(); got != "Cached" || !strings.Contains(h.talkText(), "Hier ist es.") {
		t.Fatalf("from memory: %q\n%s", got, h.talkText())
	}
	again := h.press("enter")
	h.drive(again)
	if n := len(h.f.talkReads()); n != 4 || h.paneNotice() != "" {
		t.Fatalf("%d reads, %q", n, h.paneNotice())
	}
	h.drive(h.press("esc"))
	h.drive(h.press("pgdown"))
	if h.m.shownConversation() != nil || h.m.app.conversation.id != h.m.app.messages.selected {
		t.Fatal("a page further the pane shows the conversation before it")
	}
}

// What the pane holds is as old as the row was when it was read: a row that
// tells of a newer entry makes it read again, by Enter, by the arrow, and
// when the list comes with the focus on the pane. Once, not at every look.
func TestARowWithANewEntryReadsItsConversationAgain(t *testing.T) {
	t.Parallel()

	for name, look := range map[string]func(h *harness, list tea.Cmd){
		"Enter":     func(h *harness, list tea.Cmd) { h.drive(list); h.drive(h.press("enter")) },
		"the arrow": func(h *harness, list tea.Cmd) { h.drive(list); h.drive(h.press("right")) },
		"the list":  func(h *harness, list tea.Cmd) { h.drive(h.press("right")); h.drive(list) },
	} {
		h := newMessagesHarness(t)
		h.openTalk(orgA, talkOffer)
		h.drive(h.press("esc"))
		rows := conversationRows(t, orgA)
		rows[0].LastPostAt = "2026-01-04T08:00:00Z"
		h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
		page := recordedTalk(t).posts("ok")
		page.Data = append(page.Data, postsOf(api.ConversationPost{Text: strPtr("Brand new.")}).Data...)
		page.Data[4].Position = 5
		h.f.setTalk(nil, func(string) transport.Answer { return objectAnswer(page) })
		look(h, h.refresh())
		if got := h.talkText(); h.m.focus != view.Object || !strings.Contains(got, "Brand new.") || !strings.Contains(got, "Hier ist es.") {
			t.Fatalf("%s: the pane shows\n%s", name, got)
		}
		h.drive(h.press("esc"))
		h.drive(h.press("enter"))
		h.drive(h.press("left"))
		h.drive(h.press("right"))
		if n := len(h.f.talkReads()); n != 4 {
			t.Errorf("%s: %d reads for two looks at an entry", name, n)
		}
	}
}

// The news of a row is not lost to a read that was out before it came: that
// answer may be older than the row, and the next look asks once more for that
// part. The one that was in is read again when the list comes.
func TestARowsNewEntryDuringAReadIsReadAtTheNextLook(t *testing.T) {
	t.Parallel()

	// Which parts are still out when the list comes: both, or the one.
	for name, in := range map[string][]int{"both": nil, "the posts": {0}, "the head": {1}} {
		h := newMessagesHarness(t)
		h.openMessages(orgA)
		list := h.refresh()
		open, _ := h.press("enter")().(tea.BatchMsg)
		rows := conversationRows(t, orgA)
		rows[0].LastPostAt = "2026-01-04T08:00:00Z"
		h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
		for _, i := range in {
			h.drive(open[i])
		}
		h.drive(list)
		for i := range open {
			if !slices.Contains(in, i) {
				h.drive(open[i])
			}
		}
		seen := []string{}
		first, want := opened(talkOffer), refreshed(talkOffer, 4)
		for _, i := range in {
			first, want = append(first, want[i]), slices.Delete(want, i, i+1)
		}
		if got := h.newReads(&seen); !slices.Equal(got, slices.Sorted(slices.Values(first))) {
			t.Fatalf("%s out: read %q, want %q", name, got, first)
		}
		h.drive(h.press("esc"))
		h.drive(h.press("enter"))
		if got := h.newReads(&seen); !slices.Equal(got, want) {
			t.Fatalf("%s out: the next look read %q, want %q", name, got, want)
		}
		h.drive(h.press("left"))
		h.drive(h.press("right"))
		if got := h.newReads(&seen); len(got) != 0 {
			t.Fatalf("%s out: the look after it read %q", name, got)
		}
	}
}

// An entry of the memory that answers another question, or none, is not shown
// and goes.
func TestAConversationInMemoryIsCheckedAgain(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA)
	a := h.m.app
	head, posts := a.conversationKey(orgA, talkOffer), a.conversationPostsKey(orgA, talkOffer)
	put := func(c api.Conversation, p api.ConversationPosts) {
		a.store.Apply(head, cache.Replace, headAnswer(c).Payload, h.now)
		a.store.Apply(posts, cache.Replace, objectAnswer(p).Payload, h.now)
	}
	for name, page := range map[string]api.ConversationPosts{
		"no answer of the server's": {Data: []api.ConversationPost{{ID: "a"}}},
		"more than was asked for":   postsOf(make([]api.ConversationPost, gateway.ConversationPostsSize+1)...),
	} {
		put(recordedTalk(t).head("ok_alone"), page)
		a.dropConversation()
		d := a.selectedConversation()
		if d.head.known || d.posts.known {
			t.Fatalf("%s: shown: %+v", name, d)
		}
		for _, k := range []cache.Key{head, posts} {
			if _, ok := a.store.Get(k); ok {
				t.Errorf("%s: %s stayed in memory", name, k)
			}
		}
	}
}

// The pane opens at its end, and stays there when new posts come; who scrolled
// up keeps the place.
func TestTheConversationOpensAtTheNewestPost(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	long := func(n int) func(string) transport.Answer {
		var posts []api.ConversationPost
		for i := range n {
			posts = append(posts, api.ConversationPost{Text: strPtr("message " + string(rune('A'+i)))})
		}
		return func(string) transport.Answer { return objectAnswer(postsOf(posts...)) }
	}
	h.f.setTalk(nil, long(20))
	h.openMessages(orgA)
	h.feed(tea.WindowSizeMsg{Width: 120, Height: 20})
	h.drive(h.press("enter"))
	sight := func() string { return strings.Join(h.sight(), "\n") }
	if got := sight(); !strings.HasSuffix(got, "message T") || !strings.Contains(h.rendered(), "message T") {
		t.Fatalf("opened at\n%s", got)
	}
	h.f.setTalk(nil, long(22))
	h.drive(h.refresh())
	if got := sight(); !strings.HasSuffix(got, "message V") {
		t.Fatalf("after new posts\n%s", got)
	}
	// One line up holds the place; the last line in sight again follows.
	h.press("up")
	before := sight()
	h.f.setTalk(nil, long(24))
	h.drive(h.refresh())
	if got := sight(); !strings.HasPrefix(before, got) { // the notice takes a line
		t.Fatalf("scrolled up, then\n%s\nwant\n%s", got, before)
	}
	for range 10 {
		h.press("down")
	}
	h.f.setTalk(nil, long(26))
	h.drive(h.refresh())
	if got := sight(); !strings.HasSuffix(got, "message Z") {
		t.Fatalf("scrolled to the end, then\n%s", got)
	}
	h.press("pgup")
	h.drive(h.press("esc"))
	h.drive(h.press("enter"))
	if got := sight(); !strings.HasSuffix(got, "message Z") {
		t.Fatalf("opened again at\n%s", got)
	}
	// The arrow opens another one at its end too.
	h.drive(h.press("esc"))
	h.drive(h.press("down"))
	h.drive(h.press("right"))
	if got := sight(); h.m.app.conversation.id != talkAlone || !strings.HasSuffix(got, "message Z") {
		t.Fatalf("the arrow opened at\n%s", got)
	}
}

// Its text is wrapped once per width and page of posts, not on every frame.
func TestTheConversationIsWrappedOncePerWidth(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openTalk(orgA, talkOffer)
	d := h.m.app.conversation
	h.rendered()
	n := d.wraps
	h.press("up")
	h.rendered()
	if d.wraps != n {
		t.Fatalf("wrapped %d times more", d.wraps-n)
	}
	h.feed(tea.WindowSizeMsg{Width: 100, Height: 40})
	if h.rendered(); d.wraps != n+1 {
		t.Fatalf("another width wrapped it %d times", d.wraps-n)
	}
	h.drive(h.refresh())
	if h.rendered(); d.wraps != n+1 {
		t.Fatalf("nothing new wrapped it %d times", d.wraps-n-1)
	}
	h.f.setTalk(nil, longTalk(5))
	h.drive(h.refresh())
	if h.rendered(); d.wraps != n+2 {
		t.Fatalf("new posts wrapped it %d times", d.wraps-n-1)
	}
	// Narrower with the same head: the lines are cut anew all the same.
	for _, width := range []int{200, 160} {
		h.feed(tea.WindowSizeMsg{Width: width, Height: 40})
		h.rendered()
	}
	if d.wraps != n+4 {
		t.Fatalf("two widths with the bar wrapped it %d times", d.wraps-n-2)
	}
}

// R in the pane reads both parts, and the list no more; in the list it reads
// the list alone.
func TestRReadsTheConversationInThePane(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openTalk(orgA, talkOffer)
	lists := len(h.f.conversationReads())
	h.drive(h.refresh())
	if n := len(h.f.talkReads()); n != 4 || len(h.f.conversationReads()) != lists {
		t.Fatalf("%d reads of the conversation, %d of the list", n, len(h.f.conversationReads())-lists)
	}
	h.drive(h.press("esc"))
	h.drive(h.refresh())
	if n := len(h.f.talkReads()); n != 4 || len(h.f.conversationReads()) != lists+1 {
		t.Fatalf("R in the list: %d reads of the conversation, %d of the list", n, len(h.f.conversationReads())-lists)
	}
}

// One read of each part is out at a time: with one part in and the other's
// answer not taken yet, R reads the one alone.
func TestRReadsNoPartThatIsOut(t *testing.T) {
	t.Parallel()

	for early, read := range refreshed(talkOffer, 4) {
		h := newMessagesHarness(t)
		h.openTalk(orgA, talkOffer)
		gate := make(chan struct{})
		h.f.mu.Lock()
		h.f.gate, h.f.gateTalk = gate, true
		h.f.mu.Unlock()
		batch, _ := h.refresh()().(tea.BatchMsg)
		if len(batch) != 2 {
			t.Fatalf("%d commands", len(batch))
		}
		parts := []<-chan tea.Msg{h.background(batch[0]), h.background(batch[1])}
		h.waitFor("both reads on the wire", func() bool { return len(h.f.talkReads()) == 4 })
		if h.offers(Refresh) || h.refresh() != nil || h.paneNotice() != "Refreshing…" {
			t.Fatalf("R while it is read: %q", h.paneNotice())
		}
		close(gate)
		h.feed(h.receive(parts[early]))
		d := h.m.app.conversation
		if !h.offers(Refresh) || d.head.loading != (early == 1) || d.posts.loading != (early == 0) {
			t.Errorf("with %q in: head loading %v, posts loading %v", read, d.head.loading, d.posts.loading)
		}
		h.drive(h.refresh())
		h.feed(h.receive(parts[1-early]))
		want := slices.Sorted(slices.Values(append(append(opened(talkOffer), refreshed(talkOffer, 4)...), read)))
		if got := h.f.talkReads(); !slices.Equal(got, want) {
			t.Fatalf("R with %q in read %q", read, got)
		}
	}
}

// A result lands only in the conversation whose key it carries: one the pane
// no longer holds changes nothing there, whichever part it is.
func TestAResultOfAnotherConversationLandsNowhere(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openTalk(orgA, talkOffer)
	gate := make(chan struct{})
	h.f.mu.Lock()
	h.f.gate, h.f.gateTalk = gate, true
	h.f.mu.Unlock()
	batch, _ := h.refresh()().(tea.BatchMsg)
	if len(batch) != 2 {
		t.Fatalf("%d commands", len(batch))
	}
	parts := []<-chan tea.Msg{h.background(batch[0]), h.background(batch[1])}
	h.waitFor("both reads on the wire", func() bool { return len(h.f.talkReads()) == 4 })
	// The pane holds another conversation while the reads of the first are
	// still awaited.
	a := h.m.app
	other := &conversationDetail{id: talkAlone, atEnd: true}
	other.head.key, other.posts.key = a.conversationKey(orgA, talkAlone), a.conversationPostsKey(orgA, talkAlone)
	a.conversation = other
	close(gate)
	for _, part := range parts {
		h.feed(h.receive(part))
	}
	if other.head.known || other.posts.known || other.gen != 0 || other.head.record.ID != "" || len(other.posts.page.Data) != 0 {
		t.Fatalf("another conversation's answers landed: %+v", other)
	}
}

// Each part fails for itself: the posts show under the row's name without the
// head, and what went wrong stands above them. Enter and R read what is
// missing, the arrow does not.
func TestAPartOfAConversationThatFails(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	heads, posts := h.f.conversation, h.f.posts
	refuse := func(string) transport.Answer {
		return transport.Answer{Class: transport.Refused, Status: 400, Message: "no \x1b[31mhead", Sent: true}
	}
	down := func(string) transport.Answer { return failing(transport.Temporary, 503) }
	h.f.setTalk(refuse, nil)
	h.narrow()
	h.openTalk(orgA, talkOffer)
	if got := h.paneNotice(); !strings.Contains(got, "head") || strings.Contains(got, "\x1b") {
		t.Fatalf("notice %q", got)
	}
	if got := h.talkText(); !strings.HasPrefix(got, "Angebot Relaunch\nNordlicht GmbH\nBen Berger, Anna Albers (you)\n\nBen Berger  2 Jan 09:00") {
		t.Fatalf("%s", got)
	}
	h.f.setTalk(heads, down)
	reads := len(h.f.talkReads())
	h.drive(h.press("left"))
	h.drive(h.press("right"))
	if n := len(h.f.talkReads()) - reads; n != 0 {
		t.Fatalf("the arrow read %d parts again", n)
	}
	h.drive(h.press("esc"))
	h.drive(h.press("enter"))
	if got := h.f.talkReads(); len(got) != 3 || h.paneNotice() != "" || !strings.Contains(h.talkText(), "Website-Relaunch") {
		t.Fatalf("%q, notice %q", got, h.paneNotice())
	}
	h.drive(h.refresh())
	if got := h.paneNotice(); got != "Possibly stale" || !strings.Contains(h.talkText(), "Hier ist es.") {
		t.Fatalf("an outage: %q", got)
	}
	reads = len(h.f.talkReads())
	h.drive(h.press("left"))
	h.drive(h.press("right"))
	if n := len(h.f.talkReads()) - reads; n != 0 {
		t.Fatalf("the arrow read %d parts again after the outage", n)
	}
	h.drive(h.press("esc"))
	h.drive(h.press("down"))
	h.drive(h.press("enter"))
	if c := h.m.objectColumn(); c.Notice.String() != "Could not reach the server. R retry." || c.Title.String() != "Übergabe" || !strings.HasPrefix(c.Text.String(), "Übergabe\nNordlicht GmbH\nAnna Albers (you)\n\nBen Berger\nDanke, dann bin ich raus.") {
		t.Fatalf("never read: %q %q\n%s", c.Title.String(), c.Notice.String(), c.Text.String())
	}
	h.f.setTalk(nil, posts)
	h.drive(h.refresh())
	if h.m.shownConversation() == nil || !strings.HasPrefix(h.paneNotice(), "No reply possible") {
		t.Fatalf("after the outage: %q", h.paneNotice())
	}
}

// Both parts failing, the posts' error stands: it is the one that leaves the
// pane empty.
func TestTheErrorOfThePostsStandsBeforeTheHeads(t *testing.T) {
	t.Parallel()

	refused := func(what string) func(string) transport.Answer {
		return func(string) transport.Answer {
			return transport.Answer{Class: transport.Refused, Status: 400, Message: what, Sent: true}
		}
	}
	h := newMessagesHarness(t)
	h.f.setTalk(refused("the head"), refused("the posts"))
	h.openTalk(orgA, talkOffer)
	if got := h.paneNotice(); !strings.Contains(got, "the posts") || strings.Contains(got, "the head") {
		t.Fatalf("notice %q", got)
	}
}

// The row's facts are the head until it was read, and they are kept: a list
// without the row takes no name away, and no other row lends its own.
func TestTheRowsNameStaysWithoutTheHead(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.f.setTalk(func(string) transport.Answer { return failing(transport.Temporary, 503) }, nil)
	h.openMessages(orgA)
	h.press("down")
	list := h.refresh()
	open := h.press("enter")
	h.serveConversations(map[string][]api.ConversationRow{orgA: conversationRows(t, orgA)[2:5]})
	h.drive(list)
	if got := h.m.objectColumn().Text.String(); strings.Contains(got, "Title:") {
		t.Fatalf("another row's facts while it is read:\n%s", got)
	}
	h.drive(open)
	if c := h.m.objectColumn(); c.Title.String() != "Übergabe" || !strings.HasPrefix(h.talkText(), "Übergabe\n") {
		t.Fatalf("title %q\n%s", c.Title.String(), h.talkText())
	}
}

// Not found is the server's one answer for a conversation the person reads no
// more: whichever part says so, nothing of it stays in the pane or in memory,
// and the list stays as it is.
func TestAConversationNoLongerReadLeavesThePane(t *testing.T) {
	t.Parallel()

	gone := func(string) transport.Answer { return restNotFound() }
	for name, set := range map[string]func(f *fakes){
		"the head":  func(f *fakes) { f.setTalk(gone, nil) },
		"the posts": func(f *fakes) { f.setTalk(nil, gone) },
	} {
		h := newMessagesHarness(t)
		// The list names it otherwise than its head does.
		rows, listTitle := conversationRows(t, orgA), "Angebot, as the list names it"
		rows[0].Title = &listTitle
		h.serveConversations(map[string][]api.ConversationRow{orgA: rows, orgB: conversationRows(t, orgB)})
		h.openTalk(orgA, talkOffer)
		if got := h.m.objectColumn().Title.String(); rows[0].ID != talkOffer || got != "Angebot Relaunch" {
			t.Fatalf("%s: opened as %q", name, got)
		}
		set(h.f)
		h.drive(h.refresh())
		a, c := h.m.app, h.m.objectColumn()
		if d := a.conversation; d.head.known || d.posts.known {
			t.Errorf("%s: a part still counts as read: %+v", name, d)
		}
		if c.Notice.String() != "Not found or no longer accessible." || h.m.focus != view.Object || h.m.shownConversation() != nil || strings.Contains(h.meetingText(), "Hier ist es.") {
			t.Errorf("%s: %q\n%s", name, c.Notice.String(), h.meetingText())
		}
		if _, ok := a.store.Get(a.conversationKey(orgA, talkOffer)); ok {
			t.Errorf("%s: the head stayed in memory", name)
		}
		if _, ok := a.store.Get(a.conversationPostsKey(orgA, talkOffer)); ok {
			t.Errorf("%s: the posts stayed in memory", name)
		}
		if len(a.messages.rows) != 25 || a.conversation.head.loading || a.conversation.posts.loading || !h.offers(Refresh) {
			t.Errorf("%s: %d rows, %+v", name, len(a.messages.rows), a.conversation)
		}
		if a.scope.Pending() != 0 || len(a.waiters) != 0 {
			t.Errorf("%s: %d reads never settled", name, len(a.waiters))
		}
		// A look asks no more: that is Enter's and R's.
		reads := len(h.f.talkReads())
		h.drive(h.press("left"))
		h.drive(h.press("right"))
		if n := len(h.f.talkReads()) - reads; n != 0 {
			t.Errorf("%s: the arrow read %d parts again", name, n)
		}
		// Read again, the posts come and the head fails: the posts stand
		// under the row's name, not under none, nor the head's gone.
		posts := recordedTalk(t).posts("ok")
		h.f.setTalk(func(string) transport.Answer { return failing(transport.Temporary, 503) }, func(string) transport.Answer { return objectAnswer(posts) })
		h.drive(h.refresh())
		if c := h.m.objectColumn(); h.m.shownConversation() == nil || c.Title.String() != listTitle || !slices.Contains(metaText(c), "Nordlicht GmbH") {
			t.Errorf("%s: read again, title %q\n%s", name, c.Title.String(), h.talkText())
		}
	}
}

// The conversation a person reads stays in the pane whatever a new list
// brings, also none; back in the list the pane is the selected row's again.
func TestANewListLeavesTheOpenConversation(t *testing.T) {
	t.Parallel()

	for name, rows := range map[string][]api.ConversationRow{"its row left": conversationRows(t, orgA)[1:4], "the list is empty": {}} {
		h := newMessagesHarness(t)
		h.openMessages(orgA)
		list := h.refresh()
		h.drive(h.press("enter"))
		h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
		h.drive(list)
		if h.m.focus != view.Object || !strings.Contains(h.talkText(), "Hier ist es.") || len(h.m.app.messages.rows) != len(rows) {
			t.Fatalf("%s: focus %d\n%s", name, h.m.focus, h.talkText())
		}
		if got := h.f.talkReads(); !slices.Equal(got, opened(talkOffer)) {
			t.Fatalf("%s: without its row read %q", name, got)
		}
		// The row is back with a newer entry, and the selection is another
		// one's: what is read again is the conversation in the pane.
		back := conversationRows(t, orgA)
		back[0].LastPostAt = "2026-01-04T08:00:00Z"
		h.serveConversations(map[string][]api.ConversationRow{orgA: back})
		h.drive(h.m.app.refreshMessages())
		if got, want := h.f.talkReads(), slices.Sorted(slices.Values(append(opened(talkOffer), refreshed(talkOffer, 4)...))); !slices.Equal(got, want) || h.m.app.conversation.id != talkOffer {
			t.Fatalf("%s: its row back, read %q", name, got)
		}
		h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
		h.drive(h.m.app.refreshMessages())
		if !h.offers(Refresh) || strings.Contains(h.helpText(), "scroll") {
			t.Errorf("%s: help %q", name, h.helpText())
		}
		h.drive(h.press("esc"))
		if d := h.m.app.conversation; d != nil && d.id == talkOffer || h.m.shownConversation() != nil || strings.Contains(h.meetingText(), "Hier ist es.") {
			t.Errorf("%s: the pane kept it beside the list", name)
		}
	}
	// An organisation out of reach takes the conversation with it.
	h := newMessagesHarness(t)
	h.openMessages(orgA)
	list := h.refresh()
	h.drive(h.press("enter"))
	h.serveConversations(map[string][]api.ConversationRow{})
	h.drive(list)
	if h.m.app.conversation != nil || h.m.focus != view.List {
		t.Errorf("out of reach: focus %d, %+v", h.m.focus, h.m.app.conversation)
	}
}

// Rows that come behind the focus: the pane had it with nothing to read, and
// reads the first row's conversation once it is there.
func TestAListBehindTheFocusReadsItsFirstConversation(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.start()
	list := h.chooseMessages(orgA)
	h.press("right")
	if len(h.f.talkReads()) != 0 || h.m.focus != view.Object {
		t.Fatalf("read %q before a row was there", h.f.talkReads())
	}
	h.drive(list)
	if got := h.f.talkReads(); !slices.Equal(got, opened(talkOffer)) || h.m.shownConversation() == nil {
		t.Fatalf("read %q", got)
	}
}

// Leaving takes the reads back: another list, another page, another row; a
// late answer changes nothing, and an ended session keeps nothing.
func TestLeavingAConversationTakesItsReadsBack(t *testing.T) {
	t.Parallel()

	for name, leave := range map[string]func(h *harness){
		"another section": func(h *harness) { h.choose(orgA) },
		"another page":    func(h *harness) { h.press("left"); h.press("]") },
		"another row":     func(h *harness) { h.press("left"); h.press("down") },
	} {
		h := newMessagesHarness(t)
		h.openMessages(orgA)
		gate := make(chan struct{})
		h.f.gate, h.f.gateTalk = gate, true
		batch, _ := h.press("enter")().(tea.BatchMsg)
		var results []<-chan tea.Msg
		for _, cmd := range batch {
			results = append(results, h.background(cmd))
		}
		h.waitFor("both reads on the wire", func() bool { return len(h.f.talkReads()) == 2 })
		leave(h)
		there := func() bool { d := h.m.app.conversation; return d != nil && (d.id == talkOffer || d.posts.known) }
		if there() {
			t.Errorf("%s: still there", name)
		}
		for _, r := range results {
			msg := h.receive(r)
			if got := msg.(gateway.Received).Header().Answer.Class; got != transport.Canceled {
				t.Errorf("%s: a read went on: %v", name, got)
			}
			h.feed(msg)
		}
		if there() {
			t.Errorf("%s: a late answer opened it", name)
		}
		close(gate)
	}
	h := newMessagesHarness(t)
	h.openTalk(orgA, talkOffer)
	h.f.setTalk(func(string) transport.Answer {
		return transport.Answer{Class: transport.Unauthenticated, Status: 401, Sent: true}
	}, nil)
	h.drive(h.refresh())
	if a := h.m.app; !a.expired || a.conversation != nil || strings.Contains(h.rendered(), "Hier ist es.") {
		t.Fatalf("expired %v, still there: %+v", a.expired, a.conversation)
	}
}

// A server that lists the conversations and reads none (or one that names one
// of the two reads alone) keeps what the row says, and Enter is not offered.
func TestWithoutTheReadOfAConversationThePaneShowsItsRow(t *testing.T) {
	t.Parallel()

	h := newFactsHarness(t)
	h.openMessages(orgA)
	if h.offers(OpenList) {
		t.Errorf("Enter is offered: %q", h.helpText())
	}
	if _, cmd := h.m.openConversation(); cmd != nil {
		t.Error("Enter reads")
	}
	h.drive(h.press("right"))
	if h.m.focus != view.Object || len(h.f.talkReads()) != 0 || !strings.HasSuffix(h.talkText(), "Ben Berger\nPasst dir Donnerstag für die Durchsicht?") {
		t.Errorf("focus %d, read %q", h.m.focus, h.f.talkReads())
	}
}
