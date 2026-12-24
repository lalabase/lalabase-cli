package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/lalabase/lalabase-cli/internal/agents"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/cache"
	"github.com/lalabase/lalabase-cli/internal/gateway"
	"github.com/lalabase/lalabase-cli/internal/present"
	"github.com/lalabase/lalabase-cli/internal/queue"
	"github.com/lalabase/lalabase-cli/internal/transport"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
)

// N1: the person's conversations, under all organisations and under each,
// page by page; read only, in memory only.

// With conversations.list the messages stand beside the inbox, of all
// organisations and of each; without it there is no entry and nothing opens.
func TestMessagesStandBesideTheInboxWithTheirCapability(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.start()
	var got []section
	for _, e := range h.m.app.entries() {
		got = append(got, e.section)
	}
	each := []section{sectionInbox, sectionMessages, sectionTickets, sectionMeetings}
	if want := slices.Concat([]section{sectionInbox, sectionMessages, sectionPeople}, each, each); !slices.Equal(got, want) {
		t.Fatalf("sections %v, want %v", got, want)
	}
	if row := chooserRow(h.m, "", sectionMessages); !strings.Contains(row.Primary.String(), "Messages") {
		t.Fatalf("row %+v", row)
	}

	old := newMessagesHarness(t)
	old.setToken(old.d.me.Token.ReadOnly, "conversations.list")
	old.start()
	for _, e := range old.m.app.entries() {
		if e.section == sectionMessages {
			t.Fatalf("an entry without the capability: %+v", e)
		}
	}
	if cmd := old.chooseMessages(""); cmd != nil || old.m.app.messages != nil || len(old.f.conversationReads()) != 0 {
		t.Fatal("the messages opened without the capability")
	}
}

// Of all organisations: the newest first, the title or the other people's
// names, the unread messages at the end, bold, the time and the last word
// below, whoever wrote it.
func TestTheConversationsOfAllOrganisationsShowNewestFirst(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages("")
	// The start's, for the counts (N9), and the list's own.
	if all := (api.ConversationQuery{Page: 1, PerPage: gateway.ConversationPageSize}); !slices.Equal(h.f.conversationReads(), []api.ConversationQuery{all, all}) {
		t.Fatalf("reads %+v", h.f.conversationReads())
	}
	c := h.m.listColumn()
	if c.Title.String() != "Messages" || len(c.Rows) != gateway.ConversationPageSize || c.Notice.String() != "" {
		t.Fatalf("title %q, %d rows, notice %q", c.Title.String(), len(c.Rows), c.Notice.String())
	}
	for i, want := range [][3]string{
		1: {"Angebot Relaunch", "2", "2 Jan 09:03 · Ben Berger: Passt dir Donnerstag für die Durchsicht?"},
		2: {"Übergabe", "1", "1 Jan 09:02 · Ben Berger: Danke, dann bin ich raus."},
		3: {"Ben Berger", "", "31 Dec 2025 09:00 · You: Wann passt dir der Termin?"},
		4: {"Runde", "1", "30 Dec 2025 09:02 · Unknown user: Ich bin dabei."},
		5: {"Conversation 5", "", "26 Dec 2025 09:00 · Ben Berger: Passt dir Donnerstag für die Durchsicht?"},
	} {
		r := c.Rows[i]
		if i > 0 && (r.Primary.String() != want[0] || r.Trailing.String() != want[1] || r.Secondary.String() != want[2]) {
			t.Errorf("row %d: %q | %q | %q, want %q", i, r.Primary.String(), r.Trailing.String(), r.Secondary.String(), want)
		}
		if i > 0 && (r.TrailingStyle == present.Strong) != (want[1] != "") {
			t.Errorf("row %d: the count's style %v", i, r.TrailingStyle)
		}
	}
	if got := h.m.context().String(); got != "All organisations › Messages · page 1 of 2" {
		t.Fatalf("path %q", got)
	}
	// Its counts stand at the entries: of all, and of every organisation.
	for org, want := range map[string]string{"": "4", orgA: "3", orgB: "1"} {
		row := chooserRow(h.m, org, sectionMessages)
		if row.Trailing.String() != want || row.TrailingStyle != present.Strong || row.Active != (org == "") {
			t.Errorf("%q: %+v, want %s", org, row, want)
		}
	}
}

// Until the messages are there the pane shows what the row says, where the
// conversation will stand and without a request: its name, who is in it and its
// last message.
func TestThePaneShowsWhatTheRowSays(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA)
	h.narrow()
	for _, c := range []struct {
		title, facts, last string
		tone               present.Style
	}{
		{"Angebot Relaunch", "Nordlicht GmbH\nBen Berger, Anna Albers (you)", "Ben Berger\nPasst dir Donnerstag für die Durchsicht?", present.Author},
		{"Übergabe", "Nordlicht GmbH\nAnna Albers (you)", "Ben Berger\nDanke, dann bin ich raus.", present.Author},
		{"Ben Berger", "Nordlicht GmbH\nAnna Albers (you), Ben Berger", "You\nWann passt dir der Termin?", present.Own},
	} {
		pane, want := h.m.objectColumn(), c.title+"\n"+c.facts+"\n\n"+c.last
		if pane.Title.String() != c.title || pane.Text.String() != want || pane.Styles[4].StyleAt(0) != c.tone || len(pane.Meta) != 0 {
			t.Errorf("%s, %+v:\n%s\nwant\n%s", pane.Title.String(), pane.Styles, pane.Text.String(), want)
		}
		h.press("down")
	}
	// In a wide pane the facts stand in the bar, as the conversation's will.
	h.feed(tea.WindowSizeMsg{Width: 200, Height: 40})
	h.press("pgup")
	if c := h.m.objectColumn(); len(c.Meta) != 6 || c.Meta[1].Text.String() != "Nordlicht GmbH" || c.Text.String() != "Angebot Relaunch\n\nBen Berger\nPasst dir Donnerstag für die Durchsicht?" {
		t.Errorf("wide: %+v\n%s", c.Meta, c.Text.String())
	}
	h.press("down")
	if h.m.app.messages.selected != talkAlone || len(h.f.conversationReads()) != 2 {
		t.Fatalf("selected %q, %d reads", h.m.app.messages.selected, len(h.f.conversationReads()))
	}
	// Of files alone with nobody else in it: what there is to say.
	h.drive(h.chooseMessages(orgB))
	h.press("down")
	row, pane := h.m.listColumn().Rows[1], h.m.objectColumn().Text.String()
	if row.Primary.String() != "Untitled conversation" || !strings.HasSuffix(row.Secondary.String(), "· You: 2 files") || !strings.HasSuffix(pane, "You\n2 files") {
		t.Fatalf("%q | %q\n%s", row.Primary.String(), row.Secondary.String(), pane)
	}
}

// A title, a name and a message are foreign: what they would do to a
// terminal is cleaned away where they are shown, and the row says the first
// line alone.
func TestAConversationIsCleanedWhereItIsShown(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgB)
	row := h.m.listColumn().Rows[0]
	pane := h.m.objectColumn().Text.String()
	screen := h.m.View().Content
	for name, text := range map[string]string{"title": row.Primary.String(), "last word": row.Secondary.String(), "pane": pane, "screen": ansi.Strip(screen)} {
		if strings.ContainsAny(text, "\x1b\x07\u202e") {
			t.Errorf("%s not cleaned: %q", name, text)
		}
	}
	if strings.Contains(screen, "\x1b]52;") || strings.Contains(screen, "\x1b[2Jline") {
		t.Fatal("a sequence of the message reached the screen")
	}
	if !strings.Contains(row.Primary.String(), "Plan") || !strings.Contains(row.Secondary.String(), "Mallory") || !strings.Contains(row.Secondary.String(), "first") || strings.Contains(row.Secondary.String(), "second line") {
		t.Fatalf("%q | %q", row.Primary.String(), row.Secondary.String())
	}
	if !strings.Contains(pane, "second line") {
		t.Fatalf("the pane cuts the message:\n%s", pane)
	}
	// Without a title its names stand in the title's place, cleaned as well.
	h.serveConversations(map[string][]api.ConversationRow{orgB: func() []api.ConversationRow {
		rows := conversationRows(t, orgB)
		blank := " \u200b\t"
		rows[0].Title = &blank
		return rows
	}()})
	h.drive(h.press("R"))
	if got := h.m.listColumn().Rows[0].Primary.String(); !strings.Contains(got, "Mallory") || strings.ContainsAny(got, "\x1b\x07\u202e") {
		t.Fatalf("name %q", got)
	}
}

// Pages, R, Esc and the remembered position behave as the inbox's, per
// organisation.
func TestMessagePagesRefreshAndTheRememberedPosition(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	// The inbox is left as it always is: its page and row are remembered.
	h.start()
	h.drive(h.choose(orgA))
	h.drive(h.press("]"))
	h.press("down")
	row := h.m.app.active.selected
	h.drive(h.chooseMessages(orgA))
	h.drive(h.choose(orgA))
	if v := h.m.app.active; v == nil || v.page != 2 || v.selected != row {
		t.Fatalf("the inbox forgot its place: %+v", v)
	}
	h.drive(h.chooseMessages(orgA))
	if !h.offers(NextPage) || h.offers(PrevPage) || !h.offers(Refresh) || !h.offers(OpenList) || h.offers(Search) {
		t.Fatalf("page 1 offers %q", h.actionsOf())
	}
	// Before the first page there is none, whether the help offers [ or not.
	if _, cmd := h.m.turnMessagesPage(-1); cmd != nil || h.m.app.messages.page != 1 {
		t.Fatal("[ went before the first page")
	}
	h.drive(h.press("]"))
	if c := h.m.listColumn(); len(c.Rows) != 5 || c.Rows[0].Primary.String() != "Conversation 26" || h.offers(NextPage) || !h.offers(PrevPage) {
		t.Fatalf("page 2: %d rows, %q", len(c.Rows), h.actionsOf())
	}
	if cmd := h.press("]"); cmd != nil || h.m.app.messages.page != 2 {
		t.Fatal("] went past the last page")
	}
	h.press("down")
	selected := h.m.app.messages.selected
	h.press("esc")
	if h.m.focus != view.Navigation || h.m.app.messages == nil {
		t.Fatal("esc did not lead to the chooser, the list kept")
	}
	h.press("esc")
	if h.m.focus != view.List {
		t.Fatal("esc did not lead back to the list")
	}
	// Another list and back: the page and the row, from memory at once.
	h.drive(h.chooseMessages(orgB))
	if v := h.m.app.messages; v.org != orgB || v.page != 1 || v.selected != talkHostile {
		t.Fatalf("B's: %+v", v)
	}
	reads := len(h.f.conversationReads())
	reload := h.chooseMessages(orgA)
	if v := h.m.app.messages; v.page != 2 || v.selected != selected || !v.cached || len(v.rows) != 5 || !strings.HasSuffix(h.m.context().String(), "page 2 of 2") {
		t.Fatalf("the position was not kept, or not shown from memory: %+v", v)
	}
	h.drive(reload)
	h.drive(h.press("R"))
	got := h.f.conversationReads()[reads:]
	if want := (api.ConversationQuery{OrganisationID: orgA, Page: 2, PerPage: 25}); !slices.Equal(got, []api.ConversationQuery{want, want}) {
		t.Fatalf("the return and R read %+v", got)
	}
	if h.m.app.messages.cached {
		t.Fatal("still shown as cached after the reload")
	}
	// The inbox, the tickets and the messages take each other's place.
	h.drive(h.choose(orgA))
	if a := h.m.app; a.messages != nil || a.active == nil {
		t.Fatal("the inbox did not take the messages' place")
	}
	h.drive(h.chooseMessages(orgA))
	if a := h.m.app; a.messages == nil || a.active != nil {
		t.Fatal("the messages did not take the inbox's place")
	}
	h.drive(h.chooseTickets(orgA))
	if a := h.m.app; a.messages != nil || a.projects == nil {
		t.Fatal("the tickets did not take the messages' place")
	}
	h.drive(h.chooseMessages(orgA))
	if a := h.m.app; a.messages == nil || a.projects != nil || a.messages.page != 2 {
		t.Fatal("the messages did not take the tickets' place")
	}
}

// The line under the title says what the list is: loading, refreshing,
// possibly stale, or why it is not there; a list taken away or empty leaves
// no conversation behind and the focus on itself.
func TestTheListOfConversationsSaysWhatItIs(t *testing.T) {
	t.Parallel()

	h := newFactsHarness(t)
	h.start()
	notice := func() string { return h.m.listColumn().Notice.String() }
	all := h.f.conversations
	h.f.setConversations(func(api.ConversationQuery) transport.Answer { return failing(transport.Temporary, 503) })
	open := h.chooseMessages(orgA)
	if notice() != "Loading…" || h.m.context().String() != "Nordlicht GmbH › Messages" {
		t.Fatalf("while loading: %q, path %q", notice(), h.m.context().String())
	}
	h.drive(open)
	if notice() != "Could not reach the server. R retry." {
		t.Fatalf("out of reach: %q", notice())
	}
	h.f.setConversations(all)
	h.drive(h.press("R"))
	if notice() != "" || len(h.m.app.messages.rows) != 25 {
		t.Fatalf("after R: %q", notice())
	}
	h.f.setConversations(func(api.ConversationQuery) transport.Answer { return failing(transport.Temporary, 503) })
	again := h.press("R")
	if notice() != "Refreshing…" {
		t.Fatalf("while refreshing: %q", notice())
	}
	h.drive(again)
	if notice() != "Possibly stale" || len(h.m.app.messages.rows) != 25 {
		t.Fatalf("stale: %q", notice())
	}
	h.f.setConversations(func(api.ConversationQuery) transport.Answer {
		return transport.Answer{Class: transport.Refused, Status: 400, Message: "no \x1b[31mpage", Sent: true}
	})
	h.drive(h.press("R"))
	if got := notice(); !strings.Contains(got, "page") || strings.Contains(got, "\x1b") || len(h.m.app.messages.rows) != 25 {
		t.Fatalf("refused: %q", got)
	}
	for name, served := range map[string]map[string][]api.ConversationRow{
		"Not found or no longer accessible.": {},
		"No conversations.":                  {orgA: {}},
	} {
		h.f.setConversations(all)
		h.m.focus = view.List
		h.drive(h.press("R"))
		h.press("right")
		if h.m.focus != view.Object || len(h.m.app.messages.rows) != 25 {
			t.Fatalf("focus %d", h.m.focus)
		}
		h.serveConversations(served)
		h.drive(h.press("R"))
		if c := h.m.listColumn(); c.Notice.String() != name || len(c.Rows) != 0 || h.m.objectColumn().Text.String() != "No item opened" || h.m.focus != view.List {
			t.Fatalf("notice %q, %d rows, focus %d", c.Notice.String(), len(c.Rows), h.m.focus)
		}
		// Who left for the chooser meanwhile stays there.
		read := h.press("R")
		h.press("esc")
		if h.drive(read); h.m.focus != view.Navigation {
			t.Fatalf("%s: the answer took the focus to %d", name, h.m.focus)
		}
	}
}

// What the server leaves out has words of its own: no last message, one of a
// single file, one of blank lines, a person without a name.
func TestAConversationWithoutWordsOrNames(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	rows, blank, late := conversationRows(t, orgA)[:4], " \n\u200b\n", "\n \nlate word\nmore"
	anna := rows[2].People[0]
	for i, l := range []*api.LastMessage{nil, {FilesCount: 1}, {Text: &blank}, {Text: &late}} {
		rows[i].Title, rows[i].LastMessage = nil, l
		rows[i].People = []api.Ref{{ID: idOf(66)}, anna}
	}
	h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
	h.openMessages(orgA)
	c := h.m.listColumn()
	for i, want := range []string{"2 Jan 09:03", "1 Jan 09:02 · Unknown user: 1 file", "31 Dec 2025 09:00 · Unknown user: No message", "30 Dec 2025 09:02 · Unknown user: late word"} {
		if got := c.Rows[i]; got.Primary.String() != "Unknown user" || got.Secondary.String() != want {
			t.Errorf("row %d: %q | %q, want %q", i, got.Primary.String(), got.Secondary.String(), want)
		}
	}
	if pane := h.m.objectColumn().Text.String(); pane != "Unknown user\nNordlicht GmbH\nUnknown user, Anna Albers (you)\n" {
		t.Errorf("the pane:\n%s", pane)
	}
}

// One read of the list is out at a time: R, ] and opening the same list again
// add none, and another list in its place takes it back.
func TestAListOfConversationsIsReadOnceAndTakenBack(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA)
	gate := make(chan struct{})
	defer close(gate)
	h.f.gate, h.f.gateConversations = gate, true
	result := h.background(h.press("R"))
	h.waitFor("the read on the wire", func() bool { return len(h.f.conversationReads()) == 2 })
	if h.offers(NextPage) || h.offers(PrevPage) {
		t.Fatalf("the page keys are offered while the list is read: %q", h.actionsOf())
	}
	for _, key := range []string{"R", "]"} {
		if h.press(key) != nil || h.m.app.messages.page != 1 {
			t.Fatalf("%s while the list is read", key)
		}
	}
	if h.chooseMessages(orgA) != nil || len(h.m.app.messages.rows) != 25 || h.m.focus != view.List {
		t.Fatal("the open list was opened anew")
	}
	h.choose(orgA)
	r, ok := h.receive(result).(gateway.ConversationsResult)
	if !ok || r.Answer.Class != transport.Canceled {
		t.Fatalf("the read of the list left behind went on: %+v", r)
	}
}

// PgDn moves by a screen in the list and scrolls what the row says in the pane; the
// agents lead back to the pane they were opened from; a session that ended
// shows and keeps nothing.
func TestTheKeysOfTheMessagesReachTheirPane(t *testing.T) {
	t.Parallel()

	h := newFactsHarness(t)
	h.withWatcher(agentOn(6, agents.Working, h.now))
	h.openMessages(orgB)
	h.m.app.highlight = orgA
	if got := h.m.app.chosenOrg(); got != orgB {
		t.Fatalf("the person is in %s", got)
	}
	h.press("right")
	h.drive(h.press("A"))
	h.drive(h.press("esc"))
	if h.m.focus != view.Object {
		t.Fatalf("back at focus %d", h.m.focus)
	}
	h.feed(tea.WindowSizeMsg{Width: 60, Height: 12})
	h.press("down")
	if got := h.m.objectColumn().Offset; got != 1 {
		t.Fatalf("the pane stands at line %d", got)
	}
	// Another conversation starts at its first line.
	h.serveConversations(map[string][]api.ConversationRow{orgB: conversationRows(t, orgB)[1:]})
	h.drive(h.press("R"))
	if got := h.m.objectColumn(); got.Offset != 0 || h.m.app.messages.selected != talkFiles {
		t.Fatalf("scrolled to line %d of %s", got.Offset, h.m.app.messages.selected)
	}
	h.serveConversations(map[string][]api.ConversationRow{orgB: conversationRows(t, orgB)})
	h.drive(h.press("R"))
	h.press("left")
	h.press("up")
	h.press("pgdown")
	if got := h.m.app.messages.selected; got != talkFiles || h.m.objectColumn().Offset != 0 {
		t.Fatalf("PgDn chose %s", got)
	}
	h.f.setConversations(func(api.ConversationQuery) transport.Answer {
		return transport.Answer{Class: transport.Unauthenticated, Status: 401, Sent: true}
	})
	h.drive(h.press("R"))
	if a := h.m.app; !a.expired || a.messages != nil || len(a.messageCounts) != 0 || len(a.rememberedMessages) != 0 {
		t.Fatalf("expired %v, still there: %+v", a.expired, a.messages)
	}
}

// The list shrank below the page shown: the server answers with its last
// page, and the view goes there under its own number.
func TestAMessagePagePastTheEndGoesToTheLast(t *testing.T) {
	t.Parallel()

	h := newFactsHarness(t)
	h.openMessages(orgA)
	h.drive(h.press("]"))
	h.press("right")
	h.serveConversations(map[string][]api.ConversationRow{orgA: conversationRows(t, orgA)[:7]})
	h.drive(h.press("R"))
	v := h.m.app.messages
	if h.m.focus != view.List || v.page != 1 || v.key.Page != 1 || len(v.rows) != 7 || !v.known || v.err.String() != "" {
		t.Fatalf("%+v", v)
	}
	if _, ok := h.m.app.store.Get(h.m.app.messagesKey(orgA, 2)); ok {
		t.Fatal("the page past the end stayed in memory")
	}
	// Emptied while its second page was shown, from the pane: page 1, the
	// focus on the list.
	h.serveConversations(map[string][]api.ConversationRow{orgA: conversationRows(t, orgA)})
	h.drive(h.press("R"))
	h.drive(h.press("]"))
	h.press("right")
	h.serveConversations(map[string][]api.ConversationRow{orgA: {}})
	reads := len(h.f.conversationReads())
	h.drive(h.press("R"))
	if got := h.m.listColumn().Notice.String(); got != "No conversations." || messageCountShown(h.m, orgA) != "0" {
		t.Fatalf("notice %q", got)
	}
	if got := h.m.context().String(); h.m.focus != view.List || !strings.HasSuffix(got, "page 1 of 1") {
		t.Fatalf("focus %d at %q", h.m.focus, got)
	}
	// At once: no read of a page that cannot hold anything, and page 1 is
	// the one remembered.
	if n := len(h.f.conversationReads()) - reads; n != 1 || h.m.app.rememberedMessages[orgA].page != 1 {
		t.Fatalf("%d reads, remembered %+v", n, h.m.app.rememberedMessages[orgA])
	}
}

// A list that shrinks again while the view follows it stops there, and R
// goes on; a page from memory that answers another question is not shown.
func TestAMessagePageIsCorrectedOnceAndCheckedFromMemory(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.start()
	a := h.m.app
	a.rememberedMessages[orgA] = position{page: 3}
	rows := conversationRows(t, orgA)
	h.f.setConversations(shrinking(rows, 26, 22)) // page 3, then page 2 is past the end
	before := len(h.f.conversationReads())
	h.drive(h.chooseMessages(orgA))
	if v := a.messages; len(h.f.conversationReads())-before != 2 || v.page != 2 || len(v.rows) != 0 || h.m.listColumn().Notice.String() != "The list shrank again. R refresh." {
		t.Fatalf("%d reads, %+v", len(h.f.conversationReads()), v)
	}
	// R goes on after such a stop, with a correction of its own; while the last
	// page is read nothing is said to be known.
	h.f.setConversations(answerConversations(map[string][]api.ConversationRow{orgA: rows[:3]}))
	follow := h.feed(h.press("R")())
	if v := a.messages; v.page != 1 || v.known || !v.loading || h.m.listColumn().Notice.String() != "Loading…" {
		t.Fatalf("while following: %q, %+v", h.m.listColumn().Notice.String(), v)
	}
	h.drive(follow...)
	if v := a.messages; len(v.rows) != 3 || v.err.String() != "" {
		t.Fatalf("R stopped at once: %+v", v)
	}
	h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
	h.drive(h.press("R"))
	h.drive(h.press("]"))
	second, ok := a.store.Get(a.messagesKey(orgA, 2))
	if !ok || len(a.messages.rows) != 5 {
		t.Fatalf("%+v", a.messages)
	}
	a.store.Apply(a.messagesKey(orgA, 1), cache.Replace, second.Payload, h.now)
	h.press("[")
	if v := a.messages; v.page != 1 || len(v.rows) != 0 || v.known {
		t.Fatalf("page 2 is shown as page 1 from memory: %+v", v)
	}
}

// A page turn frees the correction too: the list followed to page 3 and
// stopped there is followed again from the page turned to.
func TestAMessagePageTurnFreesTheCorrection(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.start()
	a := h.m.app
	a.rememberedMessages[orgA] = position{page: 4}
	rows := conversationRows(t, orgA)
	for n := 31; n <= 70; n++ {
		r := rows[4]
		r.ID, r.LastPostAt = idOf(740000+n), time.Date(2025, 10, 1, 0, 0, 0, 0, time.UTC).Add(-time.Duration(n)*time.Hour).Format(time.RFC3339)
		rows = append(rows, r)
	}
	// Page 4 past 3, page 3 past 2: stopped; then page 2 past 1.
	h.f.setConversations(shrinking(rows, 70, 45, 20, 20))
	before := len(h.f.conversationReads())
	h.drive(h.chooseMessages(orgA))
	if v := a.messages; v.page != 3 || v.err.String() == "" {
		t.Fatalf("not stopped on page 3: %+v", v)
	}
	h.drive(h.press("["))
	if v := a.messages; v.page != 1 || len(v.rows) != 20 || v.err.String() != "" || len(h.f.conversationReads())-before != 4 {
		t.Fatalf("the turn did not follow the list: %d reads, %+v", len(h.f.conversationReads())-before, v)
	}
}

// A page the server answers empty while the list holds more says so, not
// that there is no conversation at all.
func TestAnEmptyMessagePageOfAFullList(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.f.setConversations(func(q api.ConversationQuery) transport.Answer {
		var page api.ConversationPage
		page.Data, page.Meta.ByOrganisation = []api.ConversationRow{}, []api.ConversationCount{}
		page.Meta.Page, page.Meta.PerPage, page.Meta.Total = q.Page, q.PerPage, 30
		return objectAnswer(page)
	})
	h.openMessages(orgA)
	if got := h.m.listColumn().Notice.String(); got != "No conversations on this page." {
		t.Fatalf("notice %q", got)
	}
}

// A token that reaches some projects of an organisation alone reads no
// conversation there: the empty list says why, of all organisations (the
// server lists none) and of the one (the server says not found).
func TestAnEmptyListNamesTheReachOfTheToken(t *testing.T) {
	t.Parallel()

	const why = "No conversations. Where the token reaches only some projects, it reads none."
	h := newMessagesHarness(t)
	some := false
	limited := h.f.me
	h.f.me = func() (api.Me, transport.Answer) {
		me, ans := limited()
		me.ScopedOrganisations = []api.Reach{{Ref: api.Ref{ID: orgA, Name: "Nordlicht GmbH"}, AllProjects: &some}, {Ref: api.Ref{ID: orgB, Name: "Südwind AG"}}}
		return me, ans
	}
	h.serveConversations(map[string][]api.ConversationRow{})
	h.openMessages("")
	if got := h.m.listColumn().Notice.String(); got != why {
		t.Fatalf("of all: %q", got)
	}
	h.drive(h.chooseMessages(orgA))
	if got := h.m.listColumn().Notice.String(); got != why {
		t.Fatalf("of the one: %q", got)
	}
	// An organisation the server does not say it of is gone, no more.
	h.drive(h.chooseMessages(orgB))
	if got := h.m.listColumn().Notice.String(); got != "Not found or no longer accessible." {
		t.Fatalf("of the other: %q", got)
	}
}

// Only an organisation /me names with some projects counts as partly
// reached: one with every project or one the server says nothing of does
// not, and the list of all is partly reached when one of them is.
func TestOnlySomeProjectsMakeAnOrganisationPartlyReached(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	a := h.m.app
	some, every := false, true
	for _, c := range []struct {
		name  string
		reach []api.Reach
		want  map[string]bool
	}{
		{"none named", nil, map[string]bool{"": false, orgA: false}},
		{"some projects", []api.Reach{{Ref: api.Ref{ID: orgA}, AllProjects: &some}}, map[string]bool{"": true, orgA: true, orgB: false}},
		{"every project", []api.Reach{{Ref: api.Ref{ID: orgA}, AllProjects: &every}}, map[string]bool{"": false, orgA: false}},
		{"not said", []api.Reach{{Ref: api.Ref{ID: orgA}}}, map[string]bool{"": false, orgA: false}},
	} {
		a.me.ScopedOrganisations = c.reach
		for org, want := range c.want {
			if got := a.partlyReached(org); got != want {
				t.Errorf("%s, %q: %v, want %v", c.name, org, got, want)
			}
		}
	}
}

// The counts follow the newest answer that names them, whichever list
// brought it, and go when the server takes the list away.
func TestTheMessageCountsFollowTheNewestAnswer(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages("")
	rows := conversationRows(t, orgA)
	rows[0].Unread = 0
	h.serveConversations(map[string][]api.ConversationRow{orgA: rows})
	h.drive(h.chooseMessages(orgA))
	count := func(org string) string { return messageCountShown(h.m, org) }
	if count(orgA) != "2" || count(orgB) != "1" || count("") != "4" {
		t.Fatalf("A %s, B %s, all %s", count(orgA), count(orgB), count(""))
	}
	// An answer to an earlier request changes nothing.
	var older api.ConversationPage
	older.Meta.Unread = 9
	h.m.app.countMessages(1, h.m.app.messagesKey(orgA, 1), older)
	if count(orgA) != "2" {
		t.Fatalf("an older answer counted: %s", count(orgA))
	}
	// B left the list of all: nothing is known of it.
	h.drive(h.chooseMessages(""))
	if count(orgA) != "2" || count(orgB) != "?" || count("") != "2" {
		t.Fatalf("A %s, B %s, all %s", count(orgA), count(orgB), count(""))
	}
	h.serveConversations(map[string][]api.ConversationRow{})
	h.drive(h.chooseMessages(orgA))
	if v := h.m.app.messages; count(orgA) != "?" || len(v.rows) != 0 || v.selected != "" || h.m.objectColumn().Text.String() != "No item opened" {
		t.Fatalf("A %s, %+v", count(orgA), v)
	}
}

// The start reads the counts of the messages with the inbox's (N9): one list of
// all organisations, whose answer names every one of them. No list opens by it.
func TestTheStartReadsTheMessageCounts(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.start()
	if got := h.f.conversationReads(); !slices.Equal(got, []api.ConversationQuery{{Page: 1, PerPage: 25}}) {
		t.Fatalf("reads %+v", got)
	}
	for org, want := range map[string]string{"": "4", orgA: "3", orgB: "1"} {
		if got := messageCountShown(h.m, org); got != want {
			t.Errorf("%q: %s, want %s", org, got, want)
		}
	}
	if a := h.m.app; a.messages != nil || a.active != nil {
		t.Fatal("a list opened by itself")
	}
}

// A server with the conversations and without the notifications still
// gives the start its counts of messages: the read does not hang on the inbox.
func TestTheStartReadsTheMessageCountsWithoutTheInbox(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	tools := withoutTool(h.d.tools, "list_notifications")
	h.f.tools = func() ([]transport.Tool, transport.Answer) {
		return tools, transport.Answer{Class: transport.Object, Status: 200, Sent: true}
	}
	h.start()
	if a := h.m.app; a.inboxOn() || a.steps[stepCounters].state != unsupported {
		t.Fatalf("inbox %v, counters %d", a.inboxOn(), a.steps[stepCounters].state)
	}
	if got := h.f.conversationReads(); !slices.Equal(got, []api.ConversationQuery{{Page: 1, PerPage: 25}}) {
		t.Fatalf("reads %+v", got)
	}
	if got := messageCountShown(h.m, orgA); got != "3" {
		t.Errorf("messages %s", got)
	}
}

// A start whose list of conversations failed says "?", and R in the chooser
// asks again; the inbox's counts stand whatever became of it.
func TestAStartWithoutTheMessageCountsAsksAgain(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.f.setConversations(func(api.ConversationQuery) transport.Answer { return failing(transport.Temporary, 503) })
	h.start()
	if got := messageCountShown(h.m, orgA); got != "?" || countShown(h.m, orgA) != "30" {
		t.Fatalf("messages %s, inbox %s", got, countShown(h.m, orgA))
	}
	h.serveConversations(map[string][]api.ConversationRow{orgA: conversationRows(t, orgA), orgB: conversationRows(t, orgB)})
	h.drive(h.press("R"))
	if got := messageCountShown(h.m, orgA); got != "3" {
		t.Fatalf("after R: %s", got)
	}
}

// Where the token reaches only some projects of an organisation there is no
// conversation it could count: the entry is faint and has no "?", which would
// say that the number is still to come.
func TestAnOrganisationPartlyReachedHasNoMessageCount(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	some := false
	whole := h.f.me
	h.f.me = func() (api.Me, transport.Answer) {
		me, ans := whole()
		me.ScopedOrganisations = []api.Reach{{Ref: api.Ref{ID: orgA}}, {Ref: api.Ref{ID: orgB}, AllProjects: &some}}
		return me, ans
	}
	h.serveConversations(map[string][]api.ConversationRow{orgA: conversationRows(t, orgA)})
	h.start()
	if row := chooserRow(h.m, orgB, sectionMessages); row.Trailing.String() != "" || !row.Quiet {
		t.Errorf("partly reached: %+v", row)
	}
	if row := chooserRow(h.m, orgA, sectionMessages); row.Trailing.String() != "3" || row.Quiet {
		t.Errorf("reached: %+v", row)
	}
	if row := chooserRow(h.m, "", sectionMessages); row.Trailing.String() != "3" {
		t.Errorf("all: %+v", row)
	}
}

// R in the chooser reads the counts of the messages again as it reads the
// inbox's, from a list of all organisations, whatever is open.
func TestRInTheChooserReadsTheMessageCountsAgain(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.start()
	h.m.focus = view.Navigation
	h.drive(h.chooseMessages(orgA))
	rows := conversationRows(t, orgA)
	for i := range rows {
		rows[i].Unread = 0
	}
	h.serveConversations(map[string][]api.ConversationRow{orgA: rows, orgB: conversationRows(t, orgB)})
	h.press("esc")
	h.drive(h.press("R"))
	got := h.f.conversationReads()
	if len(got) != 3 || got[2] != (api.ConversationQuery{Page: 1, PerPage: 25}) {
		t.Fatalf("reads %+v", got)
	}
	for org, want := range map[string]string{"": "1", orgA: "0", orgB: "1"} {
		if got := messageCountShown(h.m, org); got != want {
			t.Errorf("%q: %s, want %s", org, got, want)
		}
	}
	if v := h.m.app.messages; v.org != orgA || len(v.rows) != 25 || v.rows[0].Unread != 2 || v.loading {
		t.Fatalf("the open list took the answer: %+v", v)
	}
	// Of an open list of all it is page 1: that page is shown anew, its second
	// page stays what it is.
	h.drive(h.chooseMessages(""))
	h.press("esc")
	rows[0].Unread = 5
	h.serveConversations(map[string][]api.ConversationRow{orgA: rows, orgB: conversationRows(t, orgB)})
	h.drive(h.press("R"))
	if v := h.m.app.messages; v.rows[v.index(talkOffer)].Unread != 5 || messageCountShown(h.m, orgA) != "1" {
		t.Fatalf("page 1 of all kept its rows: %+v", v.rows[0])
	}
	h.press("esc")
	h.drive(h.press("]"))
	h.press("esc")
	h.drive(h.press("R"))
	if v := h.m.app.messages; v.page != 2 || v.index(talkOffer) >= 0 || len(v.rows) != 7 {
		t.Fatalf("page 2 took page 1's rows: page %d, %d rows", v.page, len(v.rows))
	}
	// After an outage the first R that succeeds brings them too.
	orgs := h.f.orgs
	h.f.orgs = func() ([]api.Ref, transport.Answer) { return nil, failing(transport.Temporary, 503) }
	h.f.setConversations(func(api.ConversationQuery) transport.Answer { return failing(transport.Temporary, 503) })
	h.drive(h.press("R"))
	h.f.orgs = orgs
	h.serveConversations(map[string][]api.ConversationRow{orgA: conversationRows(t, orgA), orgB: conversationRows(t, orgB)})
	h.drive(h.press("R"))
	if got := messageCountShown(h.m, orgA); got != "3" {
		t.Fatalf("after an outage: %s", got)
	}
	h.drive(h.chooseMessages(orgA))
	h.press("esc")
	// Leaving the messages does not take that read back.
	h.serveConversations(map[string][]api.ConversationRow{orgA: conversationRows(t, orgA)})
	reads := len(h.f.conversationReads())
	again, twice := h.press("R"), h.press("R")
	waiting := 0
	for _, w := range h.m.app.waiters {
		if w.ticket.Key == h.m.app.messagesKey("", 1) {
			waiting++
		}
	}
	h.choose(orgA)
	h.drive(again, twice)
	if got := h.f.conversationReads(); waiting != 1 || len(got) != reads+1 {
		t.Fatalf("R twice: %d waiters, %d reads", waiting, len(got)-reads)
	}
	if got := messageCountShown(h.m, ""); got != "3" {
		t.Fatalf("after leaving: %s", got)
	}
}

// A page no waiter of the view asked for is not shown, not counted and not
// filed.
func TestAMessagePageIsShownOnlyAfterTheScopeAcceptedIt(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA)
	v := h.m.app.messages
	forged := gateway.ConversationsResult{Ticket: h.m.app.scope.Begin(gateway.Conversations, v.key, queue.User), Flight: 1 << 40}
	forged.Page.Data = []api.ConversationRow{{ID: "forged"}}
	forged.Page.Meta.Page, forged.Page.Meta.PerPage, forged.Page.Meta.Total, forged.Page.Meta.Unread = 1, 25, 1, 99
	forged.Answer = objectAnswer(forged.Page)
	h.feed(forged)
	if len(v.rows) != 25 || messageCountShown(h.m, orgA) != "3" {
		t.Fatal("a page no waiter asked for was shown or counted")
	}
}

// Messages between people stay off the disk: a session that showed two
// pages leaves none there, while the tickets beside them are written; the
// next session shows none before the server answers. (The files themselves are
// read in cmd/lalabase, TestPTYMessagesFlow.)
func TestNoConversationReachesTheDisk(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	h := newDiskHarness(t, root, restFakes(recorded(t)))
	h.serveConversations(map[string][]api.ConversationRow{orgA: conversationRows(t, orgA), orgB: conversationRows(t, orgB)})
	h.openMessages("")
	h.drive(h.chooseMessages(orgA))
	h.drive(h.press("]"))
	shown := []cache.Key{h.m.app.messagesKey("", 1), h.m.app.messagesKey(orgA, 1), h.m.app.messagesKey(orgA, 2)}
	h.drive(h.chooseTickets(orgA))
	h.drive(h.openProject(website))
	tickets := h.m.app.tickets.key
	h.drive(h.m.app.flushDisk())
	// The start's own list, for the counts (N9), must not bring them.
	next := h.restart(root)
	next.f.setConversations(func(api.ConversationQuery) transport.Answer { return failing(transport.Temporary, 503) })
	next.start()
	next.chooseMessages("")
	if v := next.m.app.messages; v == nil || v.known || len(v.rows) != 0 {
		t.Fatalf("a new session showed conversations before reading them: %+v", v)
	}
	next.press("q")
	c := diskOf(t, root, h.now)
	if !onDisk(t, c, tickets, h.now) {
		t.Fatal("the tickets were not written: this test proves nothing then")
	}
	for _, k := range shown {
		if onDisk(t, c, k, h.now) {
			t.Errorf("a page of conversations is on disk: %+v", k)
		}
	}
}

// A read again keeps the selected conversation and the scroll of its facts
// while it is there, wherever it moved; once it is gone the first is
// selected, from the top. Up at the top stays there.
func TestTheSelectedConversationOutlivesARead(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA)
	v := h.m.app.messages
	v.selected, v.offset = talkUntitled, 2
	rows := conversationRows(t, orgA)
	h.serveConversations(map[string][]api.ConversationRow{orgA: rows[1:]})
	h.drive(h.press("R"))
	if v.selected != talkUntitled || v.offset != 2 || v.rows[0].ID != talkAlone {
		t.Fatalf("after a read: %s at line %d", v.selected, v.offset)
	}
	h.serveConversations(map[string][]api.ConversationRow{orgA: slices.Delete(slices.Clone(rows), 2, 3)})
	h.drive(h.press("R"))
	if v.selected != talkOffer || v.offset != 0 {
		t.Fatalf("after it went: %s at line %d", v.selected, v.offset)
	}
	h.press("up")
	if v.selected != talkOffer {
		t.Fatalf("up from the top chose %s", v.selected)
	}
}

// Moving through the rows is offered when there is somewhere to move.
func TestOneConversationOffersNoMove(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.serveConversations(map[string][]api.ConversationRow{orgA: conversationRows(t, orgA)[:1], orgB: conversationRows(t, orgB)})
	h.openMessages(orgA)
	if h.offers(Up) {
		t.Fatalf("one row offers %q", h.actionsOf())
	}
	h.drive(h.chooseMessages(orgB))
	if !h.offers(Up) {
		t.Fatalf("two rows offer %q", h.actionsOf())
	}
}

// What memory holds for the list is shown at once only while it still is
// the answer to the question; anything else is forgotten, not shown.
func TestAPageInMemoryThatNoLongerChecksIsForgotten(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.start()
	key := h.m.app.messagesKey(orgA, 1)
	var page api.ConversationPage
	page.Data = conversationRows(t, orgB)
	page.Meta.Page, page.Meta.PerPage, page.Meta.Total = 1, gateway.ConversationPageSize, len(page.Data)
	page.Meta.ByOrganisation = []api.ConversationCount{{Ref: api.Ref{ID: orgB, Name: "Südwind AG"}}}
	if _, ans := api.DecodeConversationsREST(objectAnswer(page)); !ans.OK() {
		t.Fatalf("the page does not read: %q", ans.Message)
	}
	h.m.app.store.Apply(key, cache.Replace, objectAnswer(page).Payload, h.now)
	if _, ok := h.m.app.store.Get(key); !ok {
		t.Fatal("nothing in memory: this test proves nothing then")
	}
	reload := h.chooseMessages(orgA)
	if v := h.m.app.messages; len(v.rows) != 0 || v.cached {
		t.Fatalf("another organisation's page was shown: %+v", v.rows)
	}
	if _, ok := h.m.app.store.Get(key); ok {
		t.Fatal("the page that no longer checks stayed in memory")
	}
	h.drive(reload)
	if v := h.m.app.messages; len(v.rows) != gateway.ConversationPageSize || v.selected != talkOffer {
		t.Fatalf("the read: %d rows, %s", len(v.rows), v.selected)
	}
}
