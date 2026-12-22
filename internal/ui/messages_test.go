package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/gboyke/lalabase-cli/internal/agents"
	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/cache"
	"github.com/gboyke/lalabase-cli/internal/gateway"
	"github.com/gboyke/lalabase-cli/internal/present"
	"github.com/gboyke/lalabase-cli/internal/queue"
	"github.com/gboyke/lalabase-cli/internal/transport"
	"github.com/gboyke/lalabase-cli/internal/ui/view"
)

// N1: the person's conversations, under all organisations and under each;
// read only, in memory only.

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
	if want := slices.Concat([]section{sectionInbox, sectionMessages}, each, each); !slices.Equal(got, want) {
		t.Fatalf("sections %v, want %v", got, want)
	}
	// Nothing is read before the entry is opened.
	if len(h.f.conversationReads()) != 0 {
		t.Fatalf("the start read %+v", h.f.conversationReads())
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
	if reads := h.f.conversationReads(); !slices.Equal(reads, []api.ConversationQuery{{Page: 1, PerPage: gateway.ConversationPageSize}}) {
		t.Fatalf("reads %+v", reads)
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
	if got := h.m.context().String(); got != "All organisations › Messages" {
		t.Fatalf("path %q", got)
	}
	for _, org := range []string{"", orgA} {
		if row := chooserRow(h.m, org, sectionMessages); row.Active != (org == "") {
			t.Errorf("%q: %+v", org, row)
		}
	}
}

// The pane follows the cursor with the facts of the row, without a request.
func TestThePaneShowsTheFactsOfTheSelectedConversation(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.openMessages(orgA)
	for id, want := range map[string]string{
		talkOffer: "Title: Angebot Relaunch\nPeople: Ben Berger, Anna Albers (you)\nOrganisation: Nordlicht GmbH\n" +
			"Unread messages: 2\nLast activity: 2 Jan 09:03\n\nBen Berger: Passt dir Donnerstag für die Durchsicht?",
		talkUntitled: "Title: Untitled conversation\nPeople: Anna Albers (you), Ben Berger\nOrganisation: Nordlicht GmbH\n" +
			"Unread messages: 0\nLast activity: 31 Dec 2025 09:00\n\nYou: Wann passt dir der Termin?",
	} {
		h.m.app.messages.selected = id
		if c := h.m.objectColumn(); c.Title.String() != "Conversation" || c.Text.String() != want {
			t.Errorf("%s:\n%s\nwant\n%s", c.Title.String(), c.Text.String(), want)
		}
	}
	h.m.app.messages.selected = talkOffer
	h.press("down")
	if h.m.app.messages.selected != talkAlone || len(h.f.conversationReads()) != 1 {
		t.Fatalf("selected %q, %d reads", h.m.app.messages.selected, len(h.f.conversationReads()))
	}
	// Of files alone with nobody else in it: what there is to say.
	h.drive(h.chooseMessages(orgB))
	h.press("down")
	row, pane := h.m.listColumn().Rows[1], h.m.objectColumn().Text.String()
	if row.Primary.String() != "Untitled conversation" || !strings.HasSuffix(row.Secondary.String(), "· You: 2 files") || !strings.HasSuffix(pane, "You: 2 files") {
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

// R, Esc and the way back behave as the inbox's: a list shown before stands
// from memory at once, read again once; the inbox, the tickets and the
// messages take each other's place.
func TestTheMessagesShareTheListPaneWithTheOtherSections(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	// The inbox is left as it always is: its page and row are remembered. R in the
	// chooser stays the directory's.
	h.start()
	h.drive(h.choose(orgA))
	h.drive(h.press("]"))
	h.press("down")
	row := h.m.app.active.selected
	h.drive(h.chooseMessages(orgA))
	h.m.focus = view.Navigation
	h.drive(h.press("R"))
	if len(h.f.conversationReads()) != 1 {
		t.Fatal("R in the chooser read the messages")
	}
	h.drive(h.choose(orgA))
	if v := h.m.app.active; v == nil || v.page != 2 || v.selected != row {
		t.Fatalf("the inbox forgot its place: %+v", v)
	}
	h.drive(h.chooseMessages(orgA))
	if !h.offers(Refresh) || h.offers(NextPage) || h.offers(OpenList) || h.offers(Search) {
		t.Fatalf("the list offers %q", h.actionsOf())
	}
	h.press("esc")
	if h.m.focus != view.Navigation || h.m.app.messages == nil {
		t.Fatal("esc did not lead to the chooser, the list kept")
	}
	h.press("esc")
	if h.m.focus != view.List {
		t.Fatal("esc did not lead back to the list")
	}
	h.drive(h.chooseMessages(orgB))
	if v := h.m.app.messages; v.org != orgB || v.selected != talkHostile {
		t.Fatalf("B's: %+v", v)
	}
	reads := len(h.f.conversationReads())
	reload := h.chooseMessages(orgA)
	if v := h.m.app.messages; !v.cached || len(v.rows) != 25 || v.selected != talkOffer {
		t.Fatalf("not shown from memory: %+v", v)
	}
	h.drive(reload)
	h.drive(h.press("R"))
	got := h.f.conversationReads()[reads:]
	if want := (api.ConversationQuery{OrganisationID: orgA, Page: 1, PerPage: 25}); !slices.Equal(got, []api.ConversationQuery{want, want}) || h.m.app.messages.cached {
		t.Fatalf("the return and R read %+v", got)
	}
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
	if a := h.m.app; a.messages == nil || a.projects != nil {
		t.Fatal("the messages did not take the tickets' place")
	}
	// An empty list says so, and one out of reach that it is gone.
	h.serveConversations(map[string][]api.ConversationRow{orgA: {}})
	h.drive(h.press("R"))
	if got := h.m.listColumn().Notice.String(); got != "No conversations." || h.m.objectColumn().Text.String() != "No item opened" {
		t.Fatalf("notice %q", got)
	}
	h.serveConversations(map[string][]api.ConversationRow{})
	h.drive(h.press("R"))
	if got := h.m.listColumn().Notice.String(); got != "Not found or no longer accessible." {
		t.Fatalf("notice %q", got)
	}
}

// The line under the title says what the list is: loading, refreshing,
// possibly stale, or why it is not there; a list taken away or empty leaves
// no conversation behind and the focus on itself.
func TestTheListOfConversationsSaysWhatItIs(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.start()
	notice := func() string { return h.m.listColumn().Notice.String() }
	all := h.f.conversations
	h.f.setConversations(func(api.ConversationQuery) transport.Answer { return failing(transport.Temporary, 503) })
	open := h.chooseMessages(orgA)
	if notice() != "Loading…" {
		t.Fatalf("while loading: %q", notice())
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
	if pane := h.m.objectColumn().Text.String(); !strings.HasSuffix(pane, "Last activity: 2 Jan 09:03") || !strings.Contains(pane, "People: Unknown user, Anna Albers (you)") {
		t.Errorf("the pane:\n%s", pane)
	}
}

// One read of the list is out at a time: R and opening the same list again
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
	if h.press("R") != nil {
		t.Fatal("R while the list is read")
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

// PgDn moves by a screen in the list and scrolls the facts in the pane; the
// agents lead back to the pane they were opened from; a session that ended
// shows and keeps nothing.
func TestTheKeysOfTheMessagesReachTheirPane(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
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
	h.feed(tea.WindowSizeMsg{Width: 120, Height: 12})
	h.press("down")
	if got := h.m.objectColumn().Offset; got != 1 {
		t.Fatalf("the facts stand at line %d", got)
	}
	// The facts of another conversation start at their first line.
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
	if a := h.m.app; !a.expired || a.messages != nil {
		t.Fatalf("expired %v, still there: %+v", a.expired, a.messages)
	}
}

// A page no waiter of the view asked for is not shown and not filed.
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
	if len(v.rows) != 25 {
		t.Fatal("a page no waiter asked for was shown")
	}
}

// Messages between people stay off the disk: a session that showed two
// lists leaves none there, while the tickets beside them are written; the
// next session shows none before the server answers. (The files themselves are
// read in cmd/lalabase, TestPTYMessagesFlow.)
func TestNoConversationReachesTheDisk(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	h := newDiskHarness(t, root, restFakes(recorded(t)))
	h.serveConversations(map[string][]api.ConversationRow{orgA: conversationRows(t, orgA), orgB: conversationRows(t, orgB)})
	h.openMessages("")
	h.drive(h.chooseMessages(orgA))
	shown := []cache.Key{h.m.app.messagesKey(""), h.m.app.messagesKey(orgA)}
	h.drive(h.chooseTickets(orgA))
	h.drive(h.openProject(website))
	tickets := h.m.app.tickets.key
	h.drive(h.m.app.flushDisk())
	next := h.restart(root)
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
	key := h.m.app.messagesKey(orgA)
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
