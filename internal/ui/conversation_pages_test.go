package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/gateway"
	"github.com/lalabase/lalabase-cli/internal/present"
	"github.com/lalabase/lalabase-cli/internal/transport"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
)

// N2b: the posts beside those the pane holds. Page up at the top reads older
// ones, R what is new, and a line says from where on it is new.

const olderHint = "Older messages: ctrl+u at the top."

// up pages up until the top is in sight.
func (h *harness) up() {
	h.t.Helper()
	for range 100 {
		if top, _ := h.paneTop(); top == 0 {
			return
		}
		h.drive(h.press("pgup"))
	}
	h.t.Fatal("no top after 100 pages")
}

// newReads are the reads of the conversation since the last call.
func (h *harness) newReads(seen *[]string) []string {
	h.t.Helper()
	all := h.f.talkReads()
	out := slices.Clone(all)
	for _, r := range *seen {
		if i := slices.Index(out, r); i >= 0 {
			out = slices.Delete(out, i, i+1)
		}
	}
	*seen = all
	return out
}

func talkMessages(from, to int) (out []string) {
	for i := from; i <= to; i++ {
		out = append(out, fmt.Sprintf("message %d", i))
	}
	return out
}

// shownMessages are the messages the pane holds, in its order.
func (h *harness) shownMessages() (out []string) {
	h.t.Helper()
	for _, line := range h.m.objectColumn().Wrapped {
		if strings.HasPrefix(line, "message ") {
			out = append(out, line)
		}
	}
	return out
}

// Page up reads the older posts once the top is reached, and what was in sight
// stays where it is: they stand above it. Down to the first post, then no more.
func TestPageUpAtTheTopReadsOlderPosts(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.f.setTalk(func(string) transport.Answer {
		c := recordedTalk(t).head("ok")
		c.ReadPosition, c.Unread = 70, 0
		return headAnswer(c)
	}, longTalk(70))
	h.openTalk(orgA, talkOffer)
	seen := h.f.talkReads()
	if got := h.shownMessages(); !slices.Equal(got, talkMessages(41, 70)) {
		t.Fatalf("opened with %q", got)
	}
	h.up()
	if got := h.newReads(&seen); len(got) != 0 {
		t.Fatalf("scrolling read %q", got)
	}
	if got := h.sight(); got[0] != "Angebot Relaunch" || got[2] != olderHint || got[4] != "Ben Berger  3 Jan 09:00" || got[5] != "message 41" {
		t.Fatalf("at the top:\n%s", strings.Join(got, "\n"))
	}
	h.drive(h.press("pgdown"))
	if got := h.newReads(&seen); len(got) != 0 {
		t.Fatalf("page down at the top read %q", got)
	}
	h.up()
	for _, page := range []struct {
		read        string
		first, held int
	}{{"posts " + talkOffer + " 30 before 41", 11, 41}, {"posts " + talkOffer + " 30 before 11", 1, 11}} {
		before := h.sight()
		h.drive(h.press("pgup"))
		if got := h.newReads(&seen); !slices.Equal(got, []string{page.read}) {
			t.Fatalf("read %q, want %q", got, page.read)
		}
		if got := h.shownMessages(); !slices.Equal(got, talkMessages(page.first, 70)) || h.paneNotice() != "" {
			t.Fatalf("holds %q, notice %q", got, h.paneNotice())
		}
		// The head and the hint gave way to the posts before; the rest stands.
		if got := h.sight(); !slices.Equal(got[4:], before[4:]) || got[2] != fmt.Sprintf("message %d", page.held-1) {
			t.Fatalf("the text moved from\n%s\nto\n%s", strings.Join(before, "\n"), strings.Join(got, "\n"))
		}
		h.up()
	}
	if got := h.sight(); slices.Contains(got, olderHint) || !slices.Contains(got, "message 1") {
		t.Fatalf("at the first post:\n%s", strings.Join(got, "\n"))
	}
	h.drive(h.press("pgup"))
	if got := h.newReads(&seen); len(got) != 0 {
		t.Fatalf("before the first post read %q", got)
	}
}

// While the older posts are read a line says so and page up asks no second
// time; when that fails it says what went wrong, and page up tries again.
func TestTheReadOfOlderPostsSaysWhereItIs(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	all := longTalk(70)
	h.f.setTalk(nil, all)
	h.openTalk(orgA, talkOffer)
	h.up()
	line := func() string { return h.m.objectColumn().Wrapped[2] }
	read := h.press("pgup")
	if read == nil || line() != "Loading older messages…" || h.paneNotice() != "" {
		t.Fatalf("while it is read: %q, notice %q", line(), h.paneNotice())
	}
	if h.press("pgup") != nil {
		t.Fatal("page up read a second time")
	}
	// Another read that lands meanwhile leaves the line as it is.
	h.drive(h.refresh())
	if line() != "Loading older messages…" {
		t.Fatalf("after another read: %q", line())
	}
	h.f.setTalk(nil, func(string) transport.Answer { return failing(transport.Temporary, 503) })
	h.drive(read)
	if line() != "Older messages failed: ctrl+u retries." || len(h.shownMessages()) != 30 {
		t.Fatalf("an outage: %q", line())
	}
	h.f.setTalk(nil, func(string) transport.Answer {
		return transport.Answer{Class: transport.Refused, Status: 400, Message: "no \x1b[31mmore", Sent: true}
	})
	h.drive(h.press("pgup"))
	if got := h.m.objectColumn().Wrapped[2:4]; !strings.Contains(got[0], "more") || strings.Contains(got[0], "\x1b") || got[1] != olderHint {
		t.Fatalf("a refusal: %q", got)
	}
	h.f.setTalk(nil, all)
	h.drive(h.press("pgup"))
	if got := h.shownMessages(); len(got) != 60 {
		t.Fatalf("after them: %d messages", len(got))
	}
	h.up()
	if line() != olderHint {
		t.Fatalf("the failure stayed: %q", line())
	}
}

// Not found, whichever read says it, takes every page of the posts out of the
// memory; found again, the conversation says nothing of a failure before.
func TestNotFoundTakesTheOlderPostsToo(t *testing.T) {
	t.Parallel()

	gone := func(string) transport.Answer { return restNotFound() }
	for name, c := range map[string]struct {
		head, posts func(string) transport.Answer
		key         string
	}{"the older posts": {nil, gone, "pgup"}, "the head": {gone, nil, "ctrl+r"}} {
		h := newMessagesHarness(t)
		heads := h.f.conversation
		h.f.setTalk(nil, longTalk(100))
		h.openTalk(orgA, talkOffer)
		h.up()
		h.drive(h.press("pgup"))
		h.up()
		h.f.setTalk(nil, func(string) transport.Answer { return failing(transport.Temporary, 503) })
		h.drive(h.press("pgup"))
		h.f.setTalk(nil, longTalk(100))
		h.f.setTalk(c.head, c.posts)
		h.drive(h.press(c.key))
		if h.m.shownConversation() != nil || h.paneNotice() != "Not found or no longer accessible." {
			t.Fatalf("%s: %q", name, h.paneNotice())
		}
		a := h.m.app
		if w := a.conversation.wrap; len(w.lines) != 0 {
			t.Errorf("%s: %d lines of its text are kept", name, len(w.lines))
		}
		for _, before := range []int{0, 71} {
			k := a.conversationPostsKey(orgA, talkOffer)
			k.PostsBefore = before
			if _, ok := a.store.Get(k); ok {
				t.Errorf("%s: the page before %d stayed in memory", name, before)
			}
		}
		h.f.setTalk(heads, longTalk(100))
		h.drive(h.refresh())
		if got := h.m.objectColumn().Wrapped; len(got) < 3 || got[2] != olderHint {
			t.Errorf("%s: found again: %q", name, got[:min(3, len(got))])
		}
	}
}

// The head answered as not found while the posts are out: they come back
// neither to the pane nor to the memory.
func TestPostsOutWhenTheConversationIsNotFoundDoNotComeBack(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openTalk(orgA, talkOffer)
	h.f.setTalk(func(string) transport.Answer { return restNotFound() }, nil)
	parts, _ := h.refresh()().(tea.BatchMsg)
	h.drive(parts[0])
	a := h.m.app
	for id, w := range a.waiters {
		if !w.canceled {
			t.Errorf("read %v of it still out", id)
		}
	}
	h.drive(parts[1])
	if h.m.shownConversation() != nil || h.paneNotice() != "Not found or no longer accessible." || strings.Contains(h.rendered(), "Hier ist es.") {
		t.Fatalf("notice %q\n%s", h.paneNotice(), h.meetingText())
	}
	k := a.conversationPostsKey(orgA, talkOffer)
	k.PostsAfter, k.PostsPerPage = 4, gateway.ConversationNewerSize
	if _, ok := a.store.Get(k); ok || a.scope.Pending() != 0 {
		t.Errorf("filed %v, %d reads out", ok, a.scope.Pending())
	}
}

// With every post in sight there is nothing to scroll, and page up is offered
// for the older ones all the same.
func TestPageUpIsOfferedWhereThePageFits(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.f.setTalk(nil, longTalk(35))
	h.openTalk(orgA, talkOffer)
	h.feed(tea.WindowSizeMsg{Width: 120, Height: 120})
	if !h.offers(PageUp) || strings.Contains(h.helpText(), "scroll") {
		t.Fatalf("offers %q", h.helpText())
	}
	h.drive(h.press("pgup"))
	if got := h.shownMessages(); len(got) != 35 {
		t.Fatalf("%d messages", len(got))
	}
	if h.offers(PageUp) {
		t.Fatalf("still offers %q", h.helpText())
	}
}

// R asks for what came after the newest post held, and on while the server has
// more; the older posts loaded stay.
func TestRReadsWhatIsNew(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.f.setTalk(nil, longTalk(70))
	h.openTalk(orgA, talkOffer)
	h.up()
	h.drive(h.press("pgup"))
	h.drive(h.press("esc"))
	h.drive(h.press("enter"))
	seen := h.f.talkReads()
	h.drive(h.refresh())
	if got := h.newReads(&seen); !slices.Equal(got, refreshed(talkOffer, 70)) || len(h.shownMessages()) != 60 {
		t.Fatalf("nothing new: read %q, %d messages", got, len(h.shownMessages()))
	}
	h.f.setTalk(nil, longTalk(275))
	parts, _ := h.refresh()().(tea.BatchMsg)
	h.drive(parts[0])
	on := h.feed(parts[1]())
	if h.paneNotice() != "Refreshing…" || len(on) == 0 {
		t.Fatalf("while it reads on: %q", h.paneNotice())
	}
	h.drive(on...)
	want := append(refreshed(talkOffer, 70), "posts "+talkOffer+" 100 after 170", "posts "+talkOffer+" 100 after 270")
	if got := h.newReads(&seen); !slices.Equal(got, slices.Sorted(slices.Values(want))) {
		t.Fatalf("read %q, want %q", got, want)
	}
	if got := h.shownMessages(); !slices.Equal(got, talkMessages(11, 275)) || h.paneNotice() != "" {
		t.Fatalf("holds %d messages, notice %q", len(got), h.paneNotice())
	}
	// The pane stood at its end and still does.
	if got := h.sight(); got[len(got)-1] != "message 275" {
		t.Fatalf("shows\n%s", strings.Join(got, "\n"))
	}
	// The memory keeps the newest page alone: a page beside a post is joined,
	// never read from there, and takes no place in it.
	a := h.m.app
	if _, ok := a.store.Get(a.conversationPostsKey(orgA, talkOffer)); !ok {
		t.Error("the newest page left the memory")
	}
	for _, beside := range [][2]int{{41, 0}, {0, 70}, {0, 170}, {0, 270}} {
		k := a.conversationPostsKey(orgA, talkOffer)
		k.PostsBefore, k.PostsAfter = beside[0], beside[1]
		if beside[1] > 0 {
			k.PostsPerPage = 100
		}
		if _, ok := a.store.Get(k); ok {
			t.Errorf("the page beside %v stayed in memory", beside)
		}
	}
	// A read on that fails keeps what came before it, and R goes on from there.
	h.f.setTalk(nil, func(string) transport.Answer { return failing(transport.Temporary, 503) })
	h.drive(h.refresh())
	if h.paneNotice() != "Possibly stale" || len(h.shownMessages()) != 265 {
		t.Fatalf("an outage: %q", h.paneNotice())
	}
	h.newReads(&seen)
	h.f.setTalk(nil, longTalk(276))
	h.drive(h.refresh())
	if got := h.newReads(&seen); !slices.Equal(got, refreshed(talkOffer, 275)) || len(h.shownMessages()) != 266 {
		t.Fatalf("after the outage read %q, %d messages", got, len(h.shownMessages()))
	}
}

// Who scrolled up keeps the place when something new comes, and is told of it
// until the end is in sight.
func TestNewPostsBelowTheSightAreNamed(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.f.setTalk(nil, longTalk(31))
	h.openTalk(orgA, talkOffer)
	h.drive(h.press("pgup"))
	before := h.sight()
	h.drive(h.refresh())
	if h.paneNotice() != "" {
		t.Fatalf("nothing came: %q", h.paneNotice())
	}
	h.f.setTalk(nil, longTalk(33))
	h.drive(h.refresh())
	if got := h.sight(); h.paneNotice() != "New messages below." || !slices.Equal(got[:10], before[:10]) {
		t.Fatalf("notice %q, the text moved to\n%s", h.paneNotice(), strings.Join(got, "\n"))
	}
	// What a read brings of its own comes first, and the older posts do not
	// take the word back.
	h.f.setTalk(nil, func(string) transport.Answer { return failing(transport.Temporary, 503) })
	h.drive(h.refresh())
	if h.paneNotice() != "Possibly stale" {
		t.Fatalf("an outage: %q", h.paneNotice())
	}
	h.f.setTalk(nil, longTalk(33))
	h.drive(h.refresh())
	h.up()
	h.drive(h.press("pgup"))
	if h.paneNotice() != "New messages below." || len(h.shownMessages()) != 33 {
		t.Fatalf("with the older ones: %q, %d messages", h.paneNotice(), len(h.shownMessages()))
	}
	for range 9 {
		h.drive(h.press("pgdown"))
	}
	if got := h.sight(); h.paneNotice() != "" || got[len(got)-1] != "message 33" {
		t.Fatalf("at the end: %q", h.paneNotice())
	}
	h.drive(h.press("pgup"))
	if h.paneNotice() != "" {
		t.Fatalf("seen, and named again: %q", h.paneNotice())
	}
	// Enter goes to the end, where nothing is below.
	h.f.setTalk(nil, longTalk(34))
	h.drive(h.refresh())
	h.drive(h.press("esc"))
	h.drive(h.press("enter"))
	if h.paneNotice() != "" {
		t.Fatalf("after Enter: %q", h.paneNotice())
	}
}

// Another width wraps the text anew; the post at the top of the pane stays
// there.
func TestAResizeKeepsThePlaceInTheConversation(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	long := func(string) transport.Answer {
		var posts []api.ConversationPost
		for i := range 30 {
			posts = append(posts, api.ConversationPost{Text: strPtr(fmt.Sprintf("message %d %s", i+1, strings.Repeat("word ", 60)))})
		}
		return objectAnswer(postsOf(posts...))
	}
	h.f.setTalk(nil, long)
	h.openTalk(orgA, talkOffer)
	first := func() string {
		for _, line := range h.sight() {
			if strings.HasPrefix(line, "message ") {
				return strings.Join(strings.Fields(line)[:2], " ")
			}
		}
		return "none"
	}
	h.drive(h.press("pgup"))
	h.drive(h.press("pgup"))
	want := first()
	for _, width := range []int{200, 60, 90, 120} {
		h.feed(tea.WindowSizeMsg{Width: width, Height: 40})
		if got := first(); got != want {
			t.Errorf("%d columns: %s at the top, was %s", width, got, want)
		}
	}
	// Deep in a long post, a width that needs fewer lines for it than were
	// above the place shows its end, not the next post.
	h.feed(tea.WindowSizeMsg{Width: 60, Height: 40})
	for !strings.HasPrefix(h.sight()[0], "Unknown user") {
		h.press("up")
	}
	in := strings.Fields(h.sight()[1])[1]
	for range 8 {
		h.press("down")
	}
	h.feed(tea.WindowSizeMsg{Width: 200, Height: 40})
	c := h.m.objectColumn()
	top, _ := h.paneTop()
	above := slices.IndexFunc(c.Wrapped, func(line string) bool { return strings.HasPrefix(line, "message "+in+" ") })
	if next := slices.IndexFunc(c.Wrapped[above:], func(line string) bool { return line == "" }); top < above || top > above+next {
		t.Errorf("line %d at the top, message %s stands in %d to %d", top, in, above, above+next)
	}
	h.up()
	h.feed(tea.WindowSizeMsg{Width: 60, Height: 40})
	if top, _ := h.paneTop(); top != 0 {
		t.Errorf("the top moved to line %d", top)
	}
}

// What the memory kept of an earlier look shows at once, and the newest page
// is read whole then: posts loaded meanwhile stay where they join it, and
// leave where they do not.
func TestTheNewestPageOverPostsHeld(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		then, now int
		want      []string
		older     bool
	}{
		"they join":                  {70, 90, talkMessages(11, 90), true},
		"they join, from the first":  {50, 60, talkMessages(1, 60), false},
		"too much came":              {70, 120, talkMessages(91, 120), true},
		"right behind them, perhaps": {70, 100, talkMessages(71, 100), true},
		"from the last one on":       {70, 99, talkMessages(11, 99), true},
	} {
		h := newMessagesHarness(t)
		h.f.setTalk(nil, longTalk(c.then))
		h.openTalk(orgA, talkOffer)
		h.drive(h.press("esc"))
		h.drive(h.press("down"))
		h.drive(h.press("up"))
		open, _ := h.press("enter")().(tea.BatchMsg)
		if h.paneNotice() != "Cached" || len(open) != 2 || h.refresh() != nil || h.offers(Refresh) {
			t.Fatalf("%s: %q, %d reads, R offered %v", name, h.paneNotice(), len(open), h.offers(Refresh))
		}
		h.up()
		h.drive(h.press("pgup"))
		if got := h.shownMessages(); !slices.Equal(got, talkMessages(max(1, c.then-59), c.then)) {
			t.Fatalf("%s: older ones over the cached page: %d", name, len(got))
		}
		h.f.setTalk(nil, longTalk(c.now))
		for _, cmd := range open {
			h.drive(cmd)
		}
		if got := h.shownMessages(); !slices.Equal(got, c.want) || h.paneNotice() == "Cached" {
			t.Errorf("%s: holds %d messages from %s, notice %q", name, len(got), got[0], h.paneNotice())
		}
		d := h.m.app.conversation
		if older := d.olderPosts(); older != c.older {
			t.Errorf("%s: older posts %v", name, older)
		}
		// Joined, the place stays and the new ones are below; with nothing of
		// the text left the pane opens anew, at its end.
		joined := c.want[0] != fmt.Sprintf("message %d", c.now-29)
		if below := h.paneNotice() == "New messages below."; below != joined || d.atEnd == joined {
			t.Errorf("%s: notice %q, at the end %v", name, h.paneNotice(), d.atEnd)
		}
	}
}

// A newest page without a post takes what is held away, and does no harm.
func TestAnEmptyNewestPageOverPostsHeld(t *testing.T) {
	t.Parallel()

	for name, ups := range map[string]int{"at the end": 0, "at the top": 200} {
		h := newMessagesHarness(t)
		h.f.setTalk(nil, longTalk(40))
		h.openTalk(orgA, talkOffer)
		h.drive(h.press("esc"))
		h.drive(h.press("down"))
		h.drive(h.press("up"))
		h.f.setTalk(nil, func(string) transport.Answer { return objectAnswer(postsOf()) })
		read := h.press("enter")
		for range ups {
			h.press("up")
		}
		h.drive(read)
		if got := h.shownMessages(); len(got) != 0 || h.paneNotice() != "No messages." {
			t.Fatalf("%s: %d messages, %q", name, len(got), h.paneNotice())
		}
	}
	// A page that does not say whether there are older ones offers none.
	page := postsOf(api.ConversationPost{Text: strPtr("one")})
	page.Meta.Older = nil
	if d := (&conversationDetail{posts: conversationPosts{page: page}}); d.olderPosts() {
		t.Error("older posts nobody named")
	}
}

// The end of the text coming into sight by a larger terminal is the end as
// well: what is new shows, and nothing is said to be below.
func TestAResizeThatShowsTheEndFollowsIt(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct{ messages, ups, height int }{"all of it fits": {12, 1, 80}, "its end is in sight": {30, 5, 40}} {
		h := newMessagesHarness(t)
		h.f.setTalk(nil, longTalk(c.messages))
		h.openTalk(orgA, talkOffer)
		h.feed(tea.WindowSizeMsg{Width: 120, Height: 24})
		for range c.ups {
			h.press("up")
		}
		h.feed(tea.WindowSizeMsg{Width: 120, Height: c.height})
		h.f.setTalk(nil, longTalk(c.messages+3))
		h.drive(h.refresh())
		if got := h.sight(); h.paneNotice() != "" || got[len(got)-1] != fmt.Sprintf("message %d", c.messages+3) {
			t.Errorf("%s: notice %q, last in sight %q", name, h.paneNotice(), got[len(got)-1])
		}
	}
}

// An answer that comes when the pane begins elsewhere by now is not joined to
// it: the gap would not show.
func TestOlderPostsThatNoLongerJoinAreDropped(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.f.setTalk(nil, longTalk(70))
	h.openTalk(orgA, talkOffer)
	h.drive(h.press("esc"))
	h.drive(h.press("down"))
	h.drive(h.press("up"))
	open, _ := h.press("enter")().(tea.BatchMsg)
	h.up()
	older := h.press("pgup")
	h.f.setTalk(nil, longTalk(120))
	for _, cmd := range open {
		h.drive(cmd)
	}
	h.drive(older)
	if got := h.shownMessages(); !slices.Equal(got, talkMessages(91, 120)) {
		t.Fatalf("holds %d messages from %s", len(got), got[0])
	}
	if d := h.m.app.conversation; d.older.loading || h.m.app.scope.Pending() != 0 {
		t.Fatalf("still loading: %+v", d.older)
	}
}

// The line "n new" stands above the first message behind the read position
// that somebody else wrote: the server's number, none for a conversation read.
func TestTheLineAboveWhatIsNew(t *testing.T) {
	t.Parallel()

	head := func(read, unread int) func(string) transport.Answer {
		return func(string) transport.Answer {
			c := recordedTalk(t).head("ok")
			c.ReadPosition, c.Unread = read, unread
			return headAnswer(c)
		}
	}
	lineAt := func(h *harness) string {
		c := h.m.objectColumn()
		for i, line := range c.Wrapped {
			if strings.HasSuffix(line, " new") && c.Styles[i].StyleAt(0) == present.New {
				return line + " above " + c.Wrapped[i+2] + ", " + c.Wrapped[i+3]
			}
		}
		return ""
	}
	h := newMessagesHarness(t)
	h.openTalk(orgA, talkOffer)
	if got := lineAt(h); got != "2 new above Ben Berger  2 Jan 09:02 · new, Hier ist es." {
		t.Errorf("as recorded: %q", got)
	}
	h.f.setTalk(head(1, 3), nil)
	h.drive(h.refresh())
	if got := lineAt(h); !strings.HasPrefix(got, "3 new above Ben Berger  2 Jan 09:02") {
		t.Errorf("one more: %q", got)
	}
	for name, c := range map[string]struct {
		read, unread int
		want         string
	}{
		"read":                       {40, 0, ""},
		"only the own behind it":     {3, 0, ""},
		"the own one is not new":     {7, 9, "9 new above Ben Berger  3 Jan 09:00 · new, message 9"},
		"none of them somebody's":    {40, 3, ""},
		"all of them, and older":     {2, 33, "33 new above Ben Berger  3 Jan 09:00 · new, message 11"},
		"the read position on a gap": {12, 20, "20 new above Ben Berger  3 Jan 09:00 · new, message 13"},
	} {
		h := newMessagesHarness(t)
		h.f.setTalk(head(c.read, c.unread), longTalk(40))
		h.openTalk(orgA, talkOffer)
		if c.read == 7 {
			h.up()
			h.drive(h.press("pgup"))
		}
		if got := lineAt(h); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	// A system entry is nobody's message.
	h = newMessagesHarness(t)
	h.f.setTalk(head(1, 1), func(string) transport.Answer {
		return objectAnswer(postsOf(
			api.ConversationPost{Text: strPtr("first")},
			api.ConversationPost{Kind: api.PostSystem, SystemEvent: strPtr("participant_added")},
			api.ConversationPost{Text: strPtr("second")},
		))
	})
	h.openTalk(orgA, talkOffer)
	if got := lineAt(h); got != "1 new above Unknown user  3 Jan 09:00 · new, second" {
		t.Errorf("behind a system entry: %q", got)
	}
	// The facts of the row alone name no read position, and no line.
	h = newMessagesHarness(t)
	h.f.setTalk(func(string) transport.Answer { return failing(transport.Temporary, 503) }, nil)
	h.openTalk(orgA, talkOffer)
	if got := lineAt(h); got != "" || h.m.focus != view.Object {
		t.Errorf("without the head: %q", got)
	}
}

// A part that is out when the list tells of a newer entry is not asked for by
// every look; the part that is in is read again once.
func TestNewsWhileOnePartIsOutReadsTheOtherOnce(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA)
	list := h.refresh()
	open, _ := h.press("enter")().(tea.BatchMsg)
	h.drive(open[0])
	rows := conversationRows(t, orgA)
	rows[0].LastPostAt = "2026-01-04T08:00:00Z"
	h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
	h.drive(list)
	for i := range 5 {
		h.drive(h.feed(tea.WindowSizeMsg{Width: 130 + i, Height: 40})...)
	}
	if got, want := h.f.talkReads(), []string{"head " + talkOffer, "head " + talkOffer}; !slices.Equal(got, want) {
		t.Fatalf("five looks read %q", got)
	}
	h.drive(open[1])
	h.drive(h.press("left"))
	h.drive(h.press("right"))
	h.drive(h.press("left"))
	h.drive(h.press("right"))
	want := []string{"head " + talkOffer, "head " + talkOffer, "posts " + talkOffer + " 100 after 4", "posts " + talkOffer + " 30"}
	if got := h.f.talkReads(); !slices.Equal(got, want) {
		t.Fatalf("with both in: %q, want %q", got, want)
	}
}

// A row that names an entry the pane holds, or an older one, is no news; one
// that names a later one is. What is no time comes before every time, so no two
// parts can each be news to the other for ever.
func TestWhatIsNewsToThePane(t *testing.T) {
	t.Parallel()

	const at = "2026-01-02T09:03:00Z"
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{at, at, false}, {"2026-01-02T10:03:00+01:00", at, false}, {"2026-01-02T09:02:59Z", at, false}, {"2026-01-02T09:03:01Z", at, true},
		{at, "", true}, {"", "", false}, {"", at, false}, {"soon", "soon", false}, {"soon", at, false}, {at, "soon", true}, {"b", "a", true}, {"a", "b", false}, {"soon", "", true}, {"", "soon", false},
	} {
		if got := later(c.a, c.b); got != c.want {
			t.Errorf("%q after %q: %v", c.a, c.b, got)
		}
	}

	// R brought a message the list does not name: going to the list and back
	// reads nothing again.
	h := newMessagesHarness(t)
	h.openTalk(orgA, talkOffer)
	head, page := recordedTalk(t).head("ok"), recordedTalk(t).posts("ok")
	page.Data = append(page.Data, api.ConversationPost{ID: idOf(999), Position: 5, Kind: api.PostMessage, Text: strPtr("One more."), CreatedAt: "2026-01-02T09:30:00Z", Files: []api.Attachment{}})
	head.LastPostAt, head.LastPostPosition = "2026-01-02T09:30:00Z", 5
	h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, func(string) transport.Answer { return objectAnswer(page) })
	h.drive(h.refresh())
	seen := len(h.f.talkReads())
	h.drive(h.press("esc"))
	h.drive(h.press("enter"))
	if got := h.f.talkReads(); len(got) != seen || !strings.Contains(h.talkText(), "One more.") {
		t.Fatalf("%q", got[seen:])
	}
	// The head knows of an entry the posts lack: they are read on for it once,
	// and the list that names it is no news any more.
	head.LastPostAt, head.LastPostPosition = "2026-01-02T09:40:00Z", 6
	h.f.setTalk(func(string) transport.Answer { return headAnswer(head) }, nil)
	seen = len(h.f.talkReads())
	h.drive(h.refresh())
	if n := len(h.f.talkReads()) - seen; n != 3 {
		t.Fatalf("R read %d", n)
	}
	rows := conversationRows(t, orgA)
	rows[0].LastPostAt = "2026-01-02T09:40:00Z"
	h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
	h.drive(h.press("esc"))
	h.drive(h.refresh())
	seen = len(h.f.talkReads())
	h.drive(h.press("enter"))
	if n := len(h.f.talkReads()) - seen; n != 0 {
		t.Fatalf("%d reads", n)
	}
}
