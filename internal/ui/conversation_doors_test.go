package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/agents"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/gateway"
	"github.com/lalabase/lalabase-cli/internal/transport"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
)

// N5: the ways into a conversation from elsewhere.

// aboutTalks makes the first rows of A's inbox rows about the conversations
// given, as the core sends them: named by the type and the id alone.
func (h *harness) aboutTalks(ids ...string) {
	h.t.Helper()
	inbox := h.f.inbox
	h.f.inbox = func(q api.NotificationQuery) transport.Answer {
		page, ans := api.DecodeNotifications(inbox(q))
		if !ans.OK() || q.OrganisationID == orgB {
			return inbox(q)
		}
		for i, id := range ids {
			n := &page.Data[i]
			n.Notifiable, n.Ticket, n.Project = &api.Subject{Type: api.SubjectConversation, ID: id}, nil, nil
			n.EventType, n.Message = "conversation_posted", "2 new messages, the last from Ben Berger"
		}
		return objectAnswer(page)
	}
}

// throughTheDoor opens the inbox of org and presses Enter on its row n.
func (h *harness) throughTheDoor(org string, n int) tea.Cmd {
	h.t.Helper()
	h.start()
	h.drive(h.choose(org))
	h.m.app.active.selected = h.m.app.active.rows[n].ID
	return h.press("enter")
}

// Enter on an inbox row about a conversation opens that conversation in the
// messages of the same choice of organisation, and Esc goes back to the row.
func TestEnterOnAnInboxRowOpensItsConversation(t *testing.T) {
	t.Parallel()

	for _, org := range []string{"", orgA} {
		h := newMessagesHarness(t)
		h.narrow()
		h.aboutTalks(talkOffer, talkAlone)
		h.start()
		h.drive(h.choose(org))
		h.drive(h.press("down"))
		row := h.m.app.active.selected
		if help := h.helpText(); !strings.Contains(help, "enter open |") {
			t.Fatalf("help %q", help)
		}
		lists, inboxes := len(h.f.conversationReads()), len(h.f.inboxCalls())
		open := h.press("enter")
		a := h.m.app
		if a.active != nil || a.messages == nil || a.messages.org != org || h.m.focus != view.Object || a.conversation == nil || a.conversation.id != talkAlone {
			t.Fatalf("org %q: focus %d, messages %+v, conversation %+v", org, h.m.focus, a.messages, a.conversation)
		}
		// The list of all is in the memory since the start (N9), so its row
		// already says what the conversation is; of one organisation none is.
		title, text := "Conversation", ""
		if org == "" {
			title, text = "Übergabe", "Übergabe\nNordlicht GmbH\nAnna Albers (you)\n\nBen Berger\nDanke, dann bin ich raus."
		}
		if c := h.m.objectColumn(); c.Notice.String() != "Loading…" || c.Text.String() != text || c.Title.String() != title {
			t.Errorf("while it is read: %q, %q, %q", c.Title.String(), c.Notice.String(), c.Text.String())
		}
		h.drive(open)
		if got := h.f.talkReads(); !slices.Equal(got, opened(talkAlone)) {
			t.Fatalf("read %q", got)
		}
		if got := h.f.conversationReads()[lists:]; len(got) != 1 || got[0].OrganisationID != org || got[0].Page != 1 {
			t.Errorf("lists read %+v", got)
		}
		if got := h.talkText(); !strings.HasPrefix(got, "Übergabe\n") || a.messages.selected != talkAlone || h.m.focus != view.Object {
			t.Errorf("focus %d, the cursor on %s\n%s", h.m.focus, a.messages.selected, got)
		}
		if help := h.helpText(); !strings.Contains(help, "esc notifications") {
			t.Errorf("help %q", help)
		}
		h.drive(h.press("esc"))
		if a.active == nil || a.active.org != org || a.active.selected != row || a.messages != nil || a.conversation != nil || h.m.focus != view.List {
			t.Fatalf("org %q, after Esc: focus %d, inbox %+v, messages %+v", org, h.m.focus, a.active, a.messages)
		}
		if n := len(h.f.inboxCalls()) - inboxes; n != 1 {
			t.Errorf("%d reads of the inbox on the way back", n)
		}
	}
}

// What is no door shows its details, as before: a row about something else, one
// that names nothing, and any row where the server reads no conversation.
func TestAnInboxRowThatOpensNoConversation(t *testing.T) {
	t.Parallel()

	details := func(name string, h *harness) {
		h.drive(h.throughTheDoor(orgA, 0))
		if a := h.m.app; a.messages != nil || a.active == nil || a.active.opened == "" || h.m.focus != view.Object || len(h.f.talkReads()) != 0 {
			t.Errorf("%s: focus %d, messages %+v, inbox %+v", name, h.m.focus, a.messages, a.active)
		}
		h.drive(h.press("esc"))
		if help := h.helpText(); !strings.Contains(help, "enter details") {
			t.Errorf("%s: help %q", name, help)
		}
	}
	for name, subject := range map[string]*api.Subject{
		"a ticket": {Type: "Ticket", ID: talkOffer}, "an unknown type": {Type: "conversation", ID: talkOffer},
		"no id": {Type: api.SubjectConversation}, "nothing": nil,
	} {
		h := newMessagesHarness(t)
		inbox := h.f.inbox
		h.f.inbox = func(q api.NotificationQuery) transport.Answer {
			page, _ := api.DecodeNotifications(inbox(q))
			page.Data[0].Notifiable = subject
			return objectAnswer(page)
		}
		details(name, h)
	}
	for _, missing := range []string{"conversations.show", "conversations.list"} {
		h := newMessagesHarness(t)
		h.aboutTalks(talkOffer)
		h.setToken(h.d.me.Token.ReadOnly, "conversations.read", missing)
		details("without "+missing, h)
	}
	// A token that reaches some projects of the organisation alone reads no
	// conversation there: the door would lead to a list that is not there.
	h := newMessagesHarness(t)
	h.aboutTalks(talkOffer)
	some, limited := false, h.f.me
	h.f.me = func() (api.Me, transport.Answer) {
		me, ans := limited()
		me.ScopedOrganisations = []api.Reach{{Ref: api.Ref{ID: orgA, Name: "Nordlicht GmbH"}, AllProjects: &some}}
		return me, ans
	}
	details("some projects", h)
}

// In the inbox of all organisations, the reach that counts is that of the row's
// own organisation: one reached in part closes its rows, not the others'.
func TestTheDoorFollowsTheReachOfTheRowsOrganisation(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	inbox := h.f.inbox
	h.f.inbox = func(q api.NotificationQuery) transport.Answer {
		page, ans := api.DecodeNotifications(inbox(q))
		if !ans.OK() {
			return inbox(q)
		}
		for i := range page.Data {
			n := &page.Data[i]
			n.Notifiable, n.Ticket, n.Project = &api.Subject{Type: api.SubjectConversation, ID: talkOffer}, nil, nil
		}
		if q.OrganisationID == "" && len(page.Data) > 1 {
			page.Data[1].Organisation = api.Ref{ID: orgB, Name: "Südwind AG"}
		}
		return objectAnswer(page)
	}
	some, limited := false, h.f.me
	h.f.me = func() (api.Me, transport.Answer) {
		me, ans := limited()
		me.ScopedOrganisations = []api.Reach{{Ref: api.Ref{ID: orgA, Name: "Nordlicht GmbH"}}, {Ref: api.Ref{ID: orgB, Name: "Südwind AG"}, AllProjects: &some}}
		return me, ans
	}
	h.start()
	h.drive(h.choose(""))
	rowOf := func(org string) string {
		for _, n := range h.m.app.active.rows {
			if n.Organisation.ID == org {
				return n.ID
			}
		}
		t.Fatalf("no row of %s on the page", org)
		return ""
	}
	h.m.app.active.selected = rowOf(orgB)
	if _, ok := h.m.app.linkedConversation(); ok || !strings.Contains(h.helpText(), "enter details") {
		t.Errorf("a row of the organisation reached in part is a door: %q", h.helpText())
	}
	h.m.app.active.selected = rowOf(orgA)
	h.drive(h.press("enter"))
	if a := h.m.app; a.messages == nil || a.messages.org != "" || a.conversation == nil || a.conversation.id != talkOffer {
		t.Errorf("the row of the organisation reached whole opened %+v", a.conversation)
	}
}

// The way back is the pane's alone: who went to the list is in the messages,
// and Esc goes where it goes there.
func TestTheWayBackToTheInboxEndsWithThePane(t *testing.T) {
	t.Parallel()

	for name, back := range map[string]string{"Enter": "enter", "the arrow": "right"} {
		h := newMessagesHarness(t)
		h.aboutTalks(talkOffer)
		h.drive(h.throughTheDoor(orgA, 0))
		h.drive(h.press("left"))
		if h.m.focus != view.List || h.m.app.messages == nil {
			t.Fatalf("%s: focus %d", name, h.m.focus)
		}
		h.drive(h.press(back))
		if help := h.helpText(); !strings.Contains(help, "esc list") {
			t.Errorf("%s: help %q", name, help)
		}
		h.drive(h.press("esc"))
		if h.m.app.messages == nil || h.m.focus != view.List {
			t.Errorf("%s: focus %d, inbox %+v", name, h.m.focus, h.m.app.active)
		}
	}
}

// A conversation that is on no page of the list shown stays in the pane while
// the focus is there, a look at the agents included, and goes with it.
func TestTheDoorToAConversationBesideItsPage(t *testing.T) {
	t.Parallel()

	far := idOf(720030)
	h := newMessagesHarness(t)
	h.withWatcher(agentIn(1, orgA, 6, agents.Working, h.now))
	h.setToken(boolPtr(true)) // beside a field A is a letter
	h.aboutTalks(far)
	h.drive(h.throughTheDoor(orgA, 0))
	a := h.m.app
	inPane := func(when string) {
		t.Helper()
		if a.conversation == nil || a.conversation.id != far || h.m.shownConversation() == nil || a.messages.index(far) >= 0 {
			t.Fatalf("%s: %+v", when, a.conversation)
		}
	}
	inPane("opened")
	h.drive(h.press("A"))
	if h.m.focus != view.Agents {
		t.Fatalf("focus %d", h.m.focus)
	}
	inPane("beside the agents")
	h.drive(h.press("esc"))
	if h.m.focus != view.Object {
		t.Fatalf("back from the agents: focus %d", h.m.focus)
	}
	inPane("back from the agents")
	if got := h.f.talkReads(); !slices.Equal(got, opened(far)) || !strings.Contains(h.helpText(), "esc notifications") {
		t.Errorf("read %q, help %q", got, h.helpText())
	}
	h.drive(h.press("left"))
	if a.conversation.id != a.messages.selected || h.m.shownConversation() != nil || h.m.focus != view.List {
		t.Errorf("beside the list: %+v", a.conversation)
	}

	// The same with no list at all, as its read failed.
	h = newMessagesHarness(t)
	h.withWatcher(agentIn(1, orgA, 6, agents.Working, h.now))
	h.setToken(boolPtr(true)) // beside a field A is a letter
	h.aboutTalks(far)
	h.f.setConversations(func(api.ConversationQuery) transport.Answer { return failing(transport.Temporary, 503) })
	h.drive(h.throughTheDoor(orgA, 0))
	h.drive(h.press("A"))
	h.drive(h.press("esc"))
	if h.m.focus != view.Object || h.m.shownConversation() == nil {
		t.Errorf("back from the agents without a list: focus %d", h.m.focus)
	}
}

// The agents looked at from the list keep nothing in the pane: it follows the
// list's row, as without them.
func TestTheAgentsBesideTheListHoldNoConversation(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.withWatcher(agentIn(1, orgA, 6, agents.Working, h.now))
	h.openTalk(orgA, talkOffer)
	h.drive(h.press("left"))
	h.drive(h.press("A"))
	if h.m.app.conversation == nil {
		t.Fatal("the selected row's conversation went")
	}
	h.serveConversations(map[string][]api.ConversationRow{orgA: conversationRows(t, orgA)[1:4]})
	h.drive(h.m.app.refreshMessages())
	if h.m.focus != view.Agents || h.m.app.conversation != nil {
		t.Errorf("focus %d, still there: %+v", h.m.focus, h.m.app.conversation)
	}
}

// The two parts and the list beside them land in any order, and each part is
// read once: the posts say themselves how far they reach, so a list that names
// their last entry is no news.
func TestTheDoorReadsEachPartOnceInAnyOrder(t *testing.T) {
	t.Parallel()

	kind := func(m tea.Msg) int {
		switch m.(type) {
		case gateway.ConversationResult:
			return 0
		case gateway.ConversationPostsResult:
			return 1
		case gateway.ConversationsResult:
			return 2
		}
		return 3
	}
	for _, order := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		h := newMessagesHarness(t)
		h.aboutTalks(talkAlone)
		landing := messages(t, h.throughTheDoor(orgA, 0))
		rank := func(m tea.Msg) int {
			if k := kind(m); k < 3 {
				return slices.Index(order[:], k)
			}
			return 3
		}
		slices.SortStableFunc(landing, func(a, b tea.Msg) int { return rank(a) - rank(b) })
		h.drive(h.feed(landing...)...)
		if got := h.f.talkReads(); !slices.Equal(got, opened(talkAlone)) || !strings.HasPrefix(h.talkText(), "Übergabe\n") {
			t.Errorf("order %v: read %q\n%s", order, got, h.talkText())
		}
	}
}

// A row says that something was written: what the memory holds of the
// conversation is read again.
func TestTheDoorReadsWhatTheMemoryHolds(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.aboutTalks(talkOffer)
	h.f.setTalk(nil, longTalk(60))
	h.openTalk(orgA, talkOffer)
	h.drive(h.choose(orgA))
	open := h.press("enter")
	if h.m.shownConversation() == nil || h.paneNotice() == "" {
		t.Errorf("the memory shows nothing: %q", h.paneNotice())
	}
	h.drive(open)
	if got := h.sight(); strings.TrimSpace(got[len(got)-1]) != "message 60" {
		t.Errorf("it opened at %q", got[len(got)-1])
	}
	if got := h.f.talkReads(); !slices.Equal(got, slices.Sorted(slices.Values(slices.Repeat(opened(talkOffer), 2)))) {
		t.Errorf("read %q", got)
	}
}

// The list in the memory is where the person left it. The door reads its first
// page, puts the cursor on the conversation, also on one it did not have yet,
// and takes the name a row gives.
func TestTheDoorAndTheListInTheMemory(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.aboutTalks(talkOffer, talkAlone)
	all := conversationRows(t, orgA)
	h.serveConversations(map[string][]api.ConversationRow{orgA: all[1:]})
	h.openMessages(orgA)
	h.drive(h.press("]"))
	h.serveConversations(map[string][]api.ConversationRow{orgA: all})
	h.drive(h.choose(orgA))
	open := h.press("enter")
	v := h.m.app.messages
	if v.page != 1 || len(v.rows) != 25 || v.index(talkOffer) >= 0 {
		t.Fatalf("page %d with %d rows", v.page, len(v.rows))
	}
	h.drive(open)
	if v := h.m.app.messages; v.selected != talkOffer || v.index(talkOffer) != 0 {
		t.Errorf("the cursor is on %s", v.selected)
	}
	h.drive(h.press("esc"))
	h.drive(h.press("down"))
	h.f.setTalk(func(string) transport.Answer { return failing(transport.Temporary, 503) }, nil)
	h.drive(h.press("enter"))
	if c := h.m.objectColumn(); c.Title.String() != "Übergabe" || !strings.Contains(h.talkText(), "Ich übernehme ab Montag.") {
		t.Errorf("without its head: %q\n%s", c.Title.String(), h.talkText())
	}
}

// A conversation the person no longer reads, or one half of it that fails,
// says so under a name that claims nothing.
func TestTheDoorToAConversationThatFails(t *testing.T) {
	t.Parallel()

	h := newMessagesHarness(t)
	h.aboutTalks(idOf(4711))
	h.drive(h.throughTheDoor(orgA, 0))
	if c := h.m.objectColumn(); c.Notice.String() != "Not found or no longer accessible." || c.Text.String() != "" || c.Title.String() != "Conversation" {
		t.Errorf("gone: %q, %q, %q", c.Title.String(), c.Notice.String(), c.Text.String())
	}
	h.drive(h.press("esc"))
	if h.m.app.active == nil || h.m.focus != view.List {
		t.Errorf("no way back: focus %d", h.m.focus)
	}

	far := idOf(720030)
	h = newMessagesHarness(t)
	h.aboutTalks(far)
	h.f.setTalk(func(string) transport.Answer { return failing(transport.Temporary, 503) }, nil)
	h.drive(h.throughTheDoor(orgA, 0))
	h.narrow()
	if c := h.m.objectColumn(); c.Title.String() != "Conversation" || !strings.HasPrefix(h.talkText(), "Conversation\nOrg 1\n") || !strings.Contains(h.talkText(), "The one message of") {
		t.Errorf("without its head: %q\n%s", c.Title.String(), h.talkText())
	}
}

// The messages are marked as read as anywhere, and the inbox that shows on the
// way back was read after the mark.
func TestTheDoorMarksTheConversation(t *testing.T) {
	t.Parallel()

	h := newReadingHarness(t)
	h.aboutTalks(talkOffer)
	h.drive(h.throughTheDoor(orgA, 0))
	if got := h.f.readMarks(); len(got) != 1 || got[0].id != talkOffer {
		t.Fatalf("marks %v", got)
	}
	inboxes := len(h.f.inboxCalls())
	h.drive(h.press("esc"))
	if n := len(h.f.inboxCalls()) - inboxes; n != 1 || h.m.app.active == nil || h.m.app.active.stale {
		t.Errorf("%d reads of the inbox, %+v", n, h.m.app.active)
	}

	// The server read the row with the messages, so it has left; the cursor is on
	// the one that followed, not at the top.
	h = newReadingHarness(t)
	h.aboutTalks(talkAlone, talkAlone, talkOffer)
	h.start()
	h.drive(h.choose(orgA))
	h.press("down")
	h.press("down")
	row, next := h.m.app.active.rows[2].ID, h.m.app.active.rows[3].ID
	h.drive(h.press("enter"))
	h.f.execute(row)
	h.drive(h.press("esc"))
	if v := h.m.app.active; v == nil || v.index(row) >= 0 || v.selected != next {
		t.Errorf("back in the inbox: %+v", v)
	}

	// Going through the door again sends a mark that did not go through once more.
	h = newReadingHarness(t)
	h.aboutTalks(talkOffer)
	h.f.answerReads(func() transport.Answer { return failing(transport.Refused, 422) }, false)
	h.drive(h.throughTheDoor(orgA, 0))
	h.f.answerReads(nil, false)
	h.drive(h.press("esc"))
	h.drive(h.press("enter"))
	if got := h.f.readMarks(); len(got) != 2 || got[0] != got[1] || h.f.readTo(talkOffer) != 4 {
		t.Errorf("marks %v", got)
	}
}
