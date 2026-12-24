package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/launch"
	"github.com/lalabase/lalabase-cli/internal/transport"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
)

// N5: the doors out of a conversation, both into the browser. w opens its
// page; Tab marks a file of its messages, Enter opens the marked one. Neither
// reads anything of the server.

// filesTalk are n messages; those numbered in with carry one file each,
// "file <number>.txt".
func filesTalk(n int, with ...int) func(string) transport.Answer {
	var posts []api.ConversationPost
	for i := 1; i <= n; i++ {
		p := api.ConversationPost{Text: strPtr(fmt.Sprintf("message %d", i)), Author: &api.Ref{ID: idOf(12), Name: "Ben Berger"}}
		if slices.Contains(with, i) {
			p.Files = []api.Attachment{{ID: strPtr(talkFileID(i)), Filename: fmt.Sprintf("file %d.txt", i)}}
		}
		posts = append(posts, p)
	}
	return func(string) transport.Answer { return objectAnswer(postsOf(posts...)) }
}

func talkFileID(n int) string { return idOf(880000 + n) }

// marked is the file whose line in the pane has the mark, "" for none, and
// whether that line is in sight.
func (h *harness) marked() (name string, inSight bool) {
	h.t.Helper()
	top, capacity := h.paneTop()
	for i, line := range h.m.objectColumn().Wrapped {
		if rest, ok := strings.CutPrefix(line, "> "); ok {
			if name != "" {
				h.t.Fatalf("two marks: %q and %q", name, line)
			}
			name, _, _ = strings.Cut(rest, " · ")
			inSight = i >= top && i < top+capacity
		}
	}
	return name, inSight
}

// entersFile: Enter opens a file now, and the help says so.
func (h *harness) entersFile() bool {
	h.t.Helper()
	offered := h.offers(OpenList) || h.offers(Submit) && h.m.fileMarked()
	if said := strings.Contains(strings.Join(strings.Fields(h.helpText()), " "), "enter open file"); said != offered {
		h.t.Fatalf("enter opens a file: %v, the help: %q", offered, h.helpText())
	}
	return offered
}

// tabTo presses Tab and says which file has the mark then; it must be in sight.
func (h *harness) tabTo() string {
	h.t.Helper()
	h.drive(h.press("tab"))
	name, inSight := h.marked()
	if name != "" && !inSight {
		h.t.Fatalf("%q was marked out of sight", name)
	}
	return name
}

func TestWOpensTheConversationShownInTheBrowser(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	f := h.withLauncher()
	h.openTalk(orgA, talkOffer)
	reads := len(h.f.talkReads())
	if !h.offers(OpenPage) || !strings.Contains(helpText(h.m), "open in browser") {
		t.Fatalf("w is not offered: %q", helpText(h.m))
	}
	if !strings.Contains(h.helpText(), "ctrl+o open in browser") {
		t.Fatalf("help %q", h.helpText())
	}
	// The pane's conversation, not the row under the list's cursor.
	h.m.app.messages.selected = talkAlone
	cmd := h.openPage()
	want := launch.Page{Kind: launch.ConversationPage, Org: orgA, ID: talkOffer}
	if calls := f.pages(); len(calls) != 1 || calls[0] != want {
		t.Fatalf("pages %+v", calls)
	}
	if got := h.status(); got != "Opening the conversation in the browser…" {
		t.Fatalf("status %q", got)
	}
	h.openPage()
	if n := len(f.pages()); n != 1 || h.offers(OpenPage) {
		t.Fatalf("%d opens, offered %v", n, h.offers(OpenPage))
	}
	h.drive(cmd)
	if got := h.status(); got != "Sent the conversation to the browser" {
		t.Fatalf("status %q", got)
	}
	if !h.offers(OpenPage) || h.m.focus != view.Object || len(h.f.talkReads()) != reads {
		t.Fatalf("after: offered %v, focus %v, %d reads", h.offers(OpenPage), h.m.focus, len(h.f.talkReads())-reads)
	}
}

// The organisation is the conversation's own, in the list of all of them too.
func TestWTakesTheConversationsOwnOrganisation(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	f := h.withLauncher()
	h.openTalk("", talkHostile)
	h.drive(h.openPage())
	want := launch.Page{Kind: launch.ConversationPage, Org: orgB, ID: talkHostile}
	if calls := f.pages(); len(calls) != 1 || calls[0] != want {
		t.Fatalf("pages %+v", calls)
	}
}

// A conversation that came through its inbox row and stands in no list has its
// page and its files too.
func TestTheBrowserIsReachedThroughTheInboxDoor(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	f := h.withLauncher()
	h.aboutTalks(talkOffer)
	h.drive(h.throughTheDoor("", 0))
	h.m.app.messages.rows = nil
	h.drive(h.openPage())
	if calls := f.pages(); len(calls) != 1 || calls[0] != (launch.Page{Kind: launch.ConversationPage, Org: orgA, ID: talkOffer}) {
		t.Fatalf("pages %+v", calls)
	}
	h.tabTo()
	h.drive(h.press("enter"))
	if calls := f.opened(); len(calls) != 1 || calls[0].ticket != (launch.Ticket{Org: orgA, ID: talkOffer}) || calls[0].file.ID != idOf(139) {
		t.Fatalf("opened %+v", calls)
	}
}

// w acts where the conversation is in the pane and has the focus: not beside
// the list, not on the facts of a row nobody opened or whose messages did not
// come.
func TestWNeedsTheConversationInThePane(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	f := h.withLauncher()
	h.openTalk(orgA, talkOffer)
	h.drive(h.press("esc"))
	if h.offers(OpenPage) || len(h.actionsOf()) != 0 {
		t.Fatalf("beside the list: offered %v, actions %q", h.offers(OpenPage), h.actionsOf())
	}
	h.f.setTalk(nil, func(string) transport.Answer { return transport.Answer{Class: transport.Temporary, Status: 503} })
	h.openTalk(orgA, talkAlone)
	if h.m.focus != view.Object || h.m.shownConversation() != nil {
		t.Fatal("the messages came")
	}
	if h.offers(OpenPage) {
		t.Fatal("w is offered without the messages")
	}
	h.drive(h.openPage())
	if calls := f.pages(); len(calls) != 0 {
		t.Fatalf("pages %+v", calls)
	}
}

// What came of it stands with its conversation: another one shows nothing of
// it, and without a program for the browser the pane says so.
func TestTheBrowsersAnswerStandsWithItsConversation(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	f := h.withLauncher()
	f.openKind = launch.NoOpener
	h.openTalk(orgA, talkOffer)
	h.drive(h.openPage())
	if got := h.status(); got != "No browser can be opened here" {
		t.Fatalf("status %q", got)
	}
	h.openTalk(orgA, talkAlone)
	if got := h.status(); got != "" {
		t.Fatalf("beside another conversation: %q", got)
	}
	f.openKind = launch.NotHandedOver
	h.drive(h.openPage())
	if got := h.status(); got != "The page's address did not pass its check" {
		t.Fatalf("status %q", got)
	}
}

// The recorded conversation has one file, in its third message.
func TestTabMarksAFileOfAMessageAndEnterOpensIt(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	f := h.withLauncher()
	h.openTalk(orgA, talkOffer)
	reads := len(h.f.talkReads())
	if h.entersFile() {
		t.Fatal("enter is offered without a marked file")
	}
	h.drive(h.press("enter"))
	if name, _ := h.marked(); name != "" || len(f.opened()) != 0 {
		t.Fatalf("before tab: mark %q, opened %+v", name, f.opened())
	}
	if !h.offers(NextArea) || !strings.Contains(helpText(h.m), "tab next file") {
		t.Fatalf("tab is not offered: %q", helpText(h.m))
	}
	if got := h.tabTo(); got != "test_document.pdf" {
		t.Fatalf("marked %q", got)
	}
	if !h.entersFile() {
		t.Fatalf("enter is not offered: %q", helpText(h.m))
	}
	cmd := h.press("enter")
	calls := f.opened()
	want := launch.File{Kind: launch.MessageFile, Post: idOf(133), ID: idOf(139), Name: "test_document.pdf"}
	if len(calls) != 1 || calls[0].file != want || calls[0].ticket != (launch.Ticket{Org: orgA, ID: talkOffer}) {
		t.Fatalf("opened %+v", calls)
	}
	if got := h.status(); got != "Opening test_document.pdf…" {
		t.Fatalf("status %q", got)
	}
	if !h.offers(NextArea) {
		t.Fatal("tab is not offered while the browser is asked")
	}
	h.press("enter")
	h.openPage()
	if n := len(f.opened()) + len(f.pages()); n != 1 {
		t.Fatalf("%d opens at once", n)
	}
	h.drive(cmd)
	if got := h.status(); got != "Sent test_document.pdf to the browser" {
		t.Fatalf("status %q", got)
	}
	if name, _ := h.marked(); name != "test_document.pdf" || len(h.f.talkReads()) != reads {
		t.Fatalf("after: mark %q, %d reads", name, len(h.f.talkReads())-reads)
	}
}

// Without a file, or without a way to open one, Tab does nothing and is not
// offered.
func TestTabNeedsAFileAndALauncher(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openTalk(orgA, talkOffer)
	if h.offers(NextArea) || h.offers(OpenPage) || slices.Contains(h.actionsOf(), "w open in browser") {
		t.Fatalf("without a launcher: %q, actions %q", helpText(h.m), h.actionsOf())
	}
	h.withLauncher()
	h.openTalk(orgA, talkAlone)
	if h.offers(NextArea) {
		t.Fatalf("without a file: %q", helpText(h.m))
	}
	if got := h.tabTo(); got != "" || h.entersFile() {
		t.Fatalf("marked %q", got)
	}
	// No id, an empty one, or a file on a system entry, which the pane does
	// not show: none of them is a stop.
	h.f.setTalk(nil, func(string) transport.Answer {
		return objectAnswer(postsOf(
			api.ConversationPost{Files: []api.Attachment{{Filename: "nameless.txt"}, {ID: strPtr(""), Filename: "empty.txt"}}},
			api.ConversationPost{Kind: api.PostSystem, Files: []api.Attachment{{ID: strPtr(talkFileID(1)), Filename: "of a system entry.txt"}}},
		))
	})
	h.openTalk(orgA, talkUntitled)
	if h.offers(NextArea) {
		t.Fatalf("with files nobody can open: %q", helpText(h.m))
	}
	if got := h.tabTo(); got != "" || h.entersFile() {
		t.Fatalf("marked %q", got)
	}
}

// Tab begins with what is in sight and goes on from the mark, round the files
// the pane holds and by way of the field of the next message. A mark the person
// scrolled away from is no start: the next Tab begins with what is in sight
// again.
func TestTabGoesFromWhatIsInSight(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.withLauncher()
	h.f.setTalk(nil, filesTalk(28, 3, 12, 25, 27))
	h.openTalk(orgA, talkUntitled)
	h.feed(tea.WindowSizeMsg{Width: 120, Height: 24})
	var got []string
	for range 7 {
		got = append(got, h.tabTo())
	}
	if want := []string{"file 25.txt", "file 27.txt", "", "file 25.txt", "file 27.txt", "", "file 25.txt"}; !slices.Equal(got, want) {
		t.Fatalf("marked %q", got)
	}
	h.up()
	if name, inSight := h.marked(); name != "file 25.txt" || inSight {
		t.Fatalf("scrolled away: %q, in sight %v", name, inSight)
	}
	if got := h.tabTo(); got != "file 3.txt" {
		t.Fatalf("at the top: marked %q", got)
	}
	for !h.m.app.conversation.atEnd {
		h.press("pgdown")
	}
	if got := h.tabTo(); got != "file 25.txt" {
		t.Fatalf("at the end: marked %q", got)
	}
}

// Wherever the pane stands and however its lines wrap, Tab takes the first file
// from its first line on and shows it, though the help grows by a key with it.
func TestTabShowsTheFileAtEveryWidthAndPlace(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.withLauncher()
	files := filesTalk(28, 1, 4, 5, 9, 14, 20, 21, 27)
	h.f.setTalk(nil, func(id string) transport.Answer {
		page, ans := api.DecodeConversationPostsREST(files(id))
		if !ans.OK() {
			return ans
		}
		for i := range page.Data {
			page.Data[i].Text = strPtr(strings.Repeat("words ", 5*(i%7)+1))
		}
		return objectAnswer(page)
	})
	h.openTalk(orgA, talkUntitled)
	d := h.m.app.conversation
	for width := 64; width <= 124; width += 6 {
		h.feed(tea.WindowSizeMsg{Width: width, Height: 24})
		for start := 0; ; start++ {
			d.file, d.offset, d.atEnd = talkFile{}, start, false
			top, _ := h.paneTop()
			if top < start {
				break
			}
			want := h.firstFileFrom(top)
			if want == "" {
				want = "file 27.txt" // the last one
			}
			if got := h.tabTo(); got != want {
				t.Fatalf("%d columns, from line %d: marked %q, want %q", width, start, got, want)
			}
		}
	}
}

// firstFileFrom is the first file of the pane's text from line top on.
func (h *harness) firstFileFrom(top int) string {
	for _, line := range h.m.objectColumn().Wrapped[top:] {
		if name, _, ok := strings.Cut(line, " · "); ok && strings.HasPrefix(name, "file ") {
			return name
		}
	}
	return ""
}

// The mark is a start wherever it is in sight, in the pane's first line and in
// its last one, and no start in the line after that.
func TestTheEdgesOfTheSightOfAMark(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.withLauncher()
	h.f.setTalk(nil, filesTalk(28, 3, 12, 14, 25))
	h.openTalk(orgA, talkUntitled)
	h.feed(tea.WindowSizeMsg{Width: 120, Height: 24})
	h.up()
	h.tabTo()
	h.tabTo()
	d := h.m.app.conversation
	top, capacity := h.paneTop()
	line := d.wrap.files[1].line
	for _, c := range []struct {
		name string
		top  int
		want string
	}{
		{"the first line", line, "file 14.txt"},
		{"the last line", line - capacity + 1, "file 14.txt"},
		{"the line below", line - capacity, "file 12.txt"},
		{"the line above", line + 1, "file 14.txt"},
	} {
		d.file = d.wrap.files[1].talkFile
		h.m.scrollObject(h.m.geometry(), c.top-top)
		if top, _ = h.paneTop(); top != c.top {
			t.Fatalf("%s: the top is line %d, not %d", c.name, top, c.top)
		}
		if got := h.tabTo(); got != c.want {
			t.Errorf("%s: marked %q", c.name, got)
		}
		top, _ = h.paneTop()
	}
}

// With no file from the pane's first line on, the last one above it is next,
// and one just above the pane is brought into sight too.
func TestTabBringsTheFileJustAboveThePaneIntoSight(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.withLauncher()
	h.f.setTalk(nil, filesTalk(28, 3, 14))
	h.openTalk(orgA, talkUntitled)
	h.feed(tea.WindowSizeMsg{Width: 120, Height: 24})
	h.up()
	h.tabTo()
	if got := h.tabTo(); got != "file 14.txt" {
		t.Fatalf("marked %q", got)
	}
	d := h.m.app.conversation
	top, _ := h.paneTop()
	line := d.wrap.files[1].line
	h.m.scrollObject(h.m.geometry(), line+1-top)
	if top, _ = h.paneTop(); top != line+1 {
		t.Fatalf("the top is line %d, not %d", top, line+1)
	}
	if got := h.tabTo(); got != "file 14.txt" {
		t.Fatalf("marked %q", got)
	}
}

// Only the person's own scroll leaves the mark behind. The notice of a file that
// was opened may take the pane's last line, and the mark with it: the next Tab
// goes on all the same.
func TestTabGoesOnUnderTheNoticeOfAnOpenedFile(t *testing.T) {
	t.Parallel()

	const files = 8
	talk := func(string) transport.Answer {
		p := api.ConversationPost{Text: strPtr("one\ntwo\nthree")}
		for i := range files {
			p.Files = append(p.Files, api.Attachment{ID: strPtr(talkFileID(i)), Filename: fmt.Sprintf("%02d %s.txt", i, strings.Repeat("name ", 19))})
		}
		return objectAnswer(postsOf(p))
	}
	hidden := 0
	for height := 20; height < 26; height++ {
		for opened := range files - 1 {
			h := newMessagesHarness(t)
			h.withLauncher()
			h.f.setTalk(nil, talk)
			h.openTalk(orgA, talkUntitled)
			h.feed(tea.WindowSizeMsg{Width: 80, Height: height})
			h.up()
			for range opened + 1 {
				h.drive(h.press("tab"))
			}
			// A scroll that leaves the mark in sight does not leave it behind.
			h.press("down")
			h.press("up")
			if _, inSight := h.marked(); !inSight {
				t.Fatalf("%d lines, file %d: a line down and up hid the mark", height, opened)
			}
			h.drive(h.press("enter"))
			if _, inSight := h.marked(); !inSight {
				hidden++
			}
			h.drive(h.press("tab"))
			if f, ok := h.m.app.conversation.markedFile(); !ok || f.ID != talkFileID(opened+1) {
				t.Errorf("%d lines, file %d opened: tab marked %q", height, opened, f.Name[:2])
			}
		}
	}
	if hidden == 0 {
		t.Error("the notice never hid the mark")
	}
}

// With no file from the top of the pane on, the last one above it is next.
func TestTabAtTheEndGoesBackToTheLastFile(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.withLauncher()
	h.f.setTalk(nil, filesTalk(28, 3, 12))
	h.openTalk(orgA, talkUntitled)
	h.feed(tea.WindowSizeMsg{Width: 120, Height: 24})
	if got := h.tabTo(); got != "file 12.txt" {
		t.Fatalf("marked %q", got)
	}
	// Its message is in sight with it, and the pane no longer follows its end.
	if !slices.Contains(h.sight(), "message 12") || h.m.app.conversation.atEnd {
		t.Fatalf("sight %q, at the end %v", h.sight(), h.m.app.conversation.atEnd)
	}
}

// A file in sight is marked where it stands: the text does not move.
func TestAMarkInSightMovesNothing(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.withLauncher()
	h.f.setTalk(nil, filesTalk(28, 25, 27))
	h.openTalk(orgA, talkUntitled)
	h.feed(tea.WindowSizeMsg{Width: 120, Height: 24})
	h.tabTo() // enter comes into the help
	top, _ := h.paneTop()
	wraps := h.m.app.conversation.wraps
	h.tabTo()
	if now, _ := h.paneTop(); now != top || !h.m.app.conversation.atEnd {
		t.Fatalf("the top went from line %d to %d", top, now)
	}
	if n := h.m.app.conversation.wraps - wraps; n != 1 {
		t.Fatalf("one mark wrapped the text %d times", n)
	}
}

// What can be opened is what the server named: a file without an id is no
// stop, one listed twice in a message is one, and the same id in two messages
// are two files.
func TestTabStopsAtTheFilesThatCanBeOpened(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	f := h.withLauncher()
	file := func(id, name string) api.Attachment { return api.Attachment{ID: strPtr(id), Filename: name} }
	h.f.setTalk(nil, func(string) transport.Answer {
		return objectAnswer(postsOf(
			api.ConversationPost{Files: []api.Attachment{{Filename: "nameless.txt"}, file(talkFileID(1), "one.txt"), file(talkFileID(1), "one again.txt")}},
			api.ConversationPost{Files: []api.Attachment{file(talkFileID(2), "two.txt"), file(talkFileID(2), "two again.txt"), file(talkFileID(1), "one elsewhere.txt")}},
		))
	})
	h.openTalk(orgA, talkUntitled)
	var got, posts []string
	for range 5 {
		got = append(got, h.tabTo())
		h.drive(h.press("enter"))
	}
	for _, o := range f.opened() {
		posts = append(posts, o.file.Post+" "+o.file.ID+" "+o.file.Name)
	}
	if want := []string{"one.txt", "two.txt", "one elsewhere.txt", "", "one.txt"}; !slices.Equal(got, want) {
		t.Fatalf("marked %q", got)
	}
	want := []string{
		idOf(990000) + " " + talkFileID(1) + " one.txt", idOf(990001) + " " + talkFileID(2) + " two.txt",
		idOf(990001) + " " + talkFileID(1) + " one elsewhere.txt", idOf(990000) + " " + talkFileID(1) + " one.txt",
	}
	if !slices.Equal(posts, want) {
		t.Fatalf("opened %q", posts)
	}
}

// A file that is no longer there takes its mark along: nothing is marked and
// Enter opens nothing, whatever stands in its place.
func TestAMarkGoesWithItsFile(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	f := h.withLauncher()
	h.f.setTalk(nil, filesTalk(3, 2, 3))
	h.openTalk(orgA, talkUntitled)
	h.tabTo()
	d := h.m.app.conversation
	d.show(func() api.ConversationPosts {
		page := d.posts.page
		page.Data = slices.Clone(page.Data)
		page.Data[1].Files, page.Data[1].WithdrawnFiles = nil, 1
		return page
	}())
	if name, _ := h.marked(); name != "" || h.entersFile() {
		t.Fatalf("mark %q, enter offered %v", name, h.entersFile())
	}
	h.drive(h.press("enter"))
	if len(f.opened()) != 0 {
		t.Fatalf("opened %+v", f.opened())
	}
	if got := h.tabTo(); got != "file 3.txt" {
		t.Fatalf("marked %q", got)
	}
}

// A conversation that opens again opens at its end, with nothing marked.
func TestAnOpenStartsWithoutAMark(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.withLauncher()
	h.openTalk(orgA, talkOffer)
	h.tabTo()
	h.drive(h.press("esc"))
	if _, f, ok := h.m.fileTarget(); ok {
		t.Fatalf("beside the list %q can be opened", f.Name)
	}
	h.drive(h.press("enter"))
	if name, _ := h.marked(); name != "" || h.m.shownConversation() == nil {
		t.Fatalf("mark %q", name)
	}
}

// A reply takes the pane to its end, so what was marked further up is marked no
// more. Who had messages below keeps the place, and the mark with it.
func TestAReplyAtTheEndTakesTheMarkAway(t *testing.T) {
	t.Parallel()

	for _, below := range []bool{false, true} {
		h := newReadingHarness(t)
		h.withLauncher()
		h.openTalk(orgA, talkOffer)
		h.m.app.conversation.below = below
		out := h.reply("Thursday")
		h.tabTo()
		h.drive(out)
		if len(h.f.replies()) != 1 {
			t.Fatal("no reply went out")
		}
		want := ""
		if below {
			want = "test_document.pdf"
		}
		if name, _ := h.marked(); name != want || h.entersFile() != below {
			t.Errorf("messages below %v: marked %q, enter offered %v", below, name, h.entersFile())
		}
	}
}

// The name of a file is foreign wherever it is said.
func TestAHostileFileNameReachesNoTerminal(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	f := h.withLauncher()
	h.f.setTalk(nil, func(string) transport.Answer {
		return objectAnswer(postsOf(api.ConversationPost{Files: []api.Attachment{{ID: strPtr(talkFileID(1)), Filename: "in\x1b[2Jvoice" + override + ".pdf"}}}))
	})
	h.openTalk(orgB, talkHostile)
	h.press("tab")
	cmd := h.press("enter")
	for range 2 {
		screen := h.rendered()
		if strings.Contains(screen, "\x1b[2J") || strings.Contains(screen, override) || !strings.Contains(h.status(), "voice.pdf") {
			t.Fatalf("status %q", h.status())
		}
		h.drive(cmd)
		cmd = nil
	}
	if len(f.opened()) != 1 {
		t.Fatalf("opened %+v", f.opened())
	}
}
