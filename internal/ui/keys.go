package ui

import (
	"slices"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/gboyke/lalabase-cli/internal/present"
	"github.com/gboyke/lalabase-cli/internal/ui/view"
	"github.com/gboyke/lalabase-cli/internal/uitext"
)

type Mode uint8

const (
	Navigate Mode = iota
	TextEntry
	// Dialog is a dialog of one-line fields (M1): every printable key is
	// text, Enter sends. DialogLines is a dialog with a field of several
	// lines: Enter is a line break, Ctrl-S sends.
	Dialog
	DialogLines
	// FindEntry is the find line of the object pane (F1), a mode of its
	// own: TextEntry stays the list's search line wherever it is read.
	// Its keys are routed as the search line's.
	FindEntry
	// Compose is the field of the next message in a conversation (N10): every
	// printable key is text, Enter sends, and what a letter does elsewhere has
	// a key with Ctrl. A model is never in it: keyMode finds it in Navigate.
	Compose
)

type Action uint8

const (
	Ignore Action = iota
	Quit
	Interrupt
	Left
	Right
	OpenList
	Back
	InsertText
	Submit
	Cancel
	Up
	Down
	PageUp
	PageDown
	PrevPage
	NextPage
	Refresh
	Search
	DeleteBack
	// C1d: the ticket's sections, order and expansion.
	NextArea
	Order
	Expand
	// C1f: mark a notification as read.
	MarkRead
	// C7: Claude Code beside the ticket.
	Launch
	// C9b: the agents, and back from them.
	OpenAgents
	// C9c: remove an ended or lost agent.
	RemoveAgent
	// M1: the keys of a dialog that no other mode has; it shares the
	// caret's with the cursor's.
	NextField
	DeleteForward
	LineStart
	LineEnd
	// K6: book time on the ticket in the pane.
	BookTime
	// C11: the ticket list chronological or grouped by status.
	ToggleGroups
	// K3a: a comment on the ticket in the pane.
	AddComment
	// w: the ticket, the meeting or the conversation in the pane, in the
	// browser.
	OpenPage
	// F1: the next and the previous hit of the find in the pane.
	NextHit
	PrevHit
)

type keyAction struct {
	Kind Action
	Text string
}

// routeKey names what a key does in a mode. In navigation every key is one
// action or nothing; in text entry (the list's search line, the pane's
// find line) every printable key is text, Enter sends, Esc cancels,
// Backspace deletes, and Ctrl-C interrupts as everywhere; a dialog has the
// keys of its fields (routeDialog). A key never does both.
func routeKey(mode Mode, key tea.KeyPressMsg) keyAction {
	name := key.String()
	if name == "ctrl+c" {
		return keyAction{Kind: Interrupt}
	}
	if mode == Dialog || mode == DialogLines {
		return routeDialog(mode, key)
	}
	if mode == Compose {
		return routeCompose(key)
	}
	if mode == TextEntry || mode == FindEntry {
		switch name {
		case "enter":
			return keyAction{Kind: Submit}
		case "esc":
			return keyAction{Kind: Cancel}
		case "backspace":
			return keyAction{Kind: DeleteBack}
		}
		text := typed(key)
		for _, r := range text {
			if !unicode.IsPrint(r) {
				return keyAction{}
			}
		}
		if text != "" {
			return keyAction{Kind: InsertText, Text: text}
		}
		return keyAction{}
	}
	switch name {
	case "q":
		return keyAction{Kind: Quit}
	case "left":
		return keyAction{Kind: Left}
	case "right":
		return keyAction{Kind: Right}
	case "enter":
		return keyAction{Kind: OpenList}
	case "esc":
		return keyAction{Kind: Back}
	case "up":
		return keyAction{Kind: Up}
	case "down":
		return keyAction{Kind: Down}
	case "pgup", "u":
		// u and space: a Mac keyboard has no PgUp or PgDn, and b books time.
		return keyAction{Kind: PageUp}
	case "pgdown", "space":
		return keyAction{Kind: PageDown}
	case "[":
		return keyAction{Kind: PrevPage}
	case "]":
		return keyAction{Kind: NextPage}
	case "R":
		return keyAction{Kind: Refresh}
	case "/":
		return keyAction{Kind: Search}
	case "tab":
		return keyAction{Kind: NextArea}
	case "g":
		return keyAction{Kind: ToggleGroups}
	case "o":
		return keyAction{Kind: Order}
	case "e":
		return keyAction{Kind: Expand}
	case "r":
		return keyAction{Kind: MarkRead}
	case "x":
		return keyAction{Kind: Launch}
	case "A":
		return keyAction{Kind: OpenAgents}
	case "d":
		return keyAction{Kind: RemoveAgent}
	case "b":
		return keyAction{Kind: BookTime}
	case "k":
		return keyAction{Kind: AddComment}
	case "w":
		return keyAction{Kind: OpenPage}
	case "n":
		return keyAction{Kind: NextHit}
	case "N":
		return keyAction{Kind: PrevHit}
	}
	return keyAction{}
}

// typed is the text a key writes: none with a modifier but Shift. A lock is
// no modifier: with the Kitty protocol a terminal may report Caps or Num Lock
// beside any key, and the digit of the keypad is a digit.
func typed(key tea.KeyPressMsg) string {
	if key.Mod & ^(tea.ModShift|tea.ModCapsLock|tea.ModNumLock|tea.ModScrollLock) != 0 {
		return ""
	}
	if key.Text == "" && key.Code <= unicode.MaxRune && unicode.IsPrint(key.Code) {
		return string(key.Code)
	}
	return key.Text
}

// routeDialog names what a key does in a dialog. Enter sends or breaks the
// line, by the mode; what a key writes is text, whatever it says, and passes
// the field's one filter (clean.Draft) with the rest, so no second check
// stands here: a joined emoji arrives as one key and is kept.
func routeDialog(mode Mode, key tea.KeyPressMsg) keyAction {
	switch key.String() {
	case "enter":
		if mode == DialogLines {
			return keyAction{Kind: InsertText, Text: "\n"}
		}
		return keyAction{Kind: Submit}
	case "ctrl+s":
		if mode == DialogLines {
			return keyAction{Kind: Submit}
		}
		return keyAction{}
	case "esc":
		return keyAction{Kind: Cancel}
	case "tab":
		return keyAction{Kind: NextField}
	case "backspace":
		return keyAction{Kind: DeleteBack}
	case "delete":
		return keyAction{Kind: DeleteForward}
	case "left":
		return keyAction{Kind: Left}
	case "right":
		return keyAction{Kind: Right}
	case "home":
		return keyAction{Kind: LineStart}
	case "end":
		return keyAction{Kind: LineEnd}
	case "up":
		return keyAction{Kind: Up}
	case "down":
		return keyAction{Kind: Down}
	case "pgup":
		return keyAction{Kind: PageUp}
	case "pgdown":
		return keyAction{Kind: PageDown}
	}
	if text := typed(key); text != "" {
		return keyAction{Kind: InsertText, Text: text}
	}
	return keyAction{}
}

// routeCompose names what a key does in the field of a conversation (N10): the
// pane's keys, those of a dialog's text, and Enter, which sends. Ctrl-S sends
// too, as in a dialog; Ctrl-U and Ctrl-D are the pages of a keyboard without
// PgUp and PgDn.
func routeCompose(key tea.KeyPressMsg) keyAction {
	switch key.String() {
	case "enter", "ctrl+s":
		return keyAction{Kind: Submit}
	case "shift+enter", "alt+enter", "ctrl+j":
		return keyAction{Kind: InsertText, Text: "\n"}
	case "esc":
		return keyAction{Kind: Back}
	case "tab":
		return keyAction{Kind: NextArea}
	case "ctrl+u":
		return keyAction{Kind: PageUp}
	case "ctrl+d":
		return keyAction{Kind: PageDown}
	case "ctrl+r":
		return keyAction{Kind: Refresh}
	case "ctrl+o":
		return keyAction{Kind: OpenPage}
	}
	return routeDialog(DialogLines, key)
}

// binding is one action that is active right now: what the key does, and
// how the help names it. The dispatch and the help read the same list.
type binding struct {
	kind      Action
	key, help uitext.ID
}

// pairs says which second key a binding's help covers: "up/down" is one
// entry of the help, two keys of the dispatch. A pair is offered when there
// is somewhere to go in at least one direction; at an end, the other key
// does nothing, which is what a cursor key means there (a decision, not a
// gap: keys offered one by one would change the help on every move).
var pairs = map[Action]Action{Up: Down, PageUp: PageDown, Left: Right, NextHit: PrevHit}

// tooSmall is the terminal below the size anything can be shown in.
func (m Model) tooSmall() bool { return m.width < 24 || m.height < 8 }

// small is the terminal too small for anything but leaving: by its size,
// or because the help of the state would leave the focused column no room
// for one row (its title and a notice come first).
func (m Model) small() bool {
	if m.tooSmall() {
		return true
	}
	if m.dialog != nil {
		// The box stands over the panes and asks nothing of them.
		return false
	}
	g := layoutWith(m.width, m.height, len(view.HelpLines(toHelp(m.bindings(false)), m.width, m.widthMethod)), m.focus)
	return m.focusedCapacity(g) < 1
}

// focusedCapacity is the number of rows (or lines) the focused column
// shows at once in g (view.FocusedCapacity, which splits the navigation
// pane as it is drawn). Beside the focused column it hands over the one
// that may share the pane with it: the agents for the chooser, the
// chooser for the agents. The shell has no agents.
func (m Model) focusedCapacity(g view.Geometry) int {
	var chooser, agents present.Column
	if m.app != nil {
		switch m.focus {
		case view.Navigation:
			agents = m.agentsColumn()
		case view.Agents:
			chooser = m.chooserColumn()
		}
	}
	return view.FocusedCapacity(m.focusedColumn(), chooser, agents, g, m.focus)
}

// focusedColumn is the column the focus is on, of the session or of the
// shell.
func (m Model) focusedColumn() present.Column {
	if m.app == nil {
		s := presentation(m.shell[0], m.shell[1], m.shell[2])
		return [...]present.Column{view.Navigation: s.Chooser, view.List: s.List, view.Object: s.Object}[m.focus]
	}
	switch m.focus {
	case view.List:
		return m.listColumn()
	case view.Object:
		return m.objectColumn()
	case view.Agents:
		return m.agentsColumn()
	}
	return m.chooserColumn()
}

// actions are the bindings that act in the current state.
func (m Model) actions() []binding { return m.bindings(m.small()) }

// bindings are the actions of the state, with or without the room for
// them (small).
func (m Model) bindings(small bool) []binding {
	if m.dialog != nil {
		return m.dialogBindings(small)
	}
	if m.mode == TextEntry {
		// The search line: q is text here, so quitting is not offered;
		// deleting only while there is something to delete.
		out := []binding{{Cancel, uitext.EscapeKey, uitext.CancelHelp}, {Interrupt, uitext.InterruptKey, uitext.InterruptHelp}}
		if small {
			return out
		}
		out = append([]binding{{Submit, uitext.EnterKey, uitext.SearchHelp}}, out...)
		if a := m.app; a != nil && ((a.tickets != nil && a.tickets.entry != "") || (a.meetings != nil && a.meetings.entry != "") || (a.people != nil && a.people.entry != "")) {
			out = append(out[:2:2], binding{DeleteBack, uitext.BackspaceKey, uitext.DeleteHelp}, out[2])
		}
		return out
	}
	if m.mode == FindEntry {
		// The find line of the pane (F1), as the search line: q is text,
		// Enter finds, deleting only while there is something to delete.
		out := []binding{{Cancel, uitext.EscapeKey, uitext.CancelHelp}, {Interrupt, uitext.InterruptKey, uitext.InterruptHelp}}
		if small {
			return out
		}
		out = append([]binding{{Submit, uitext.EnterKey, uitext.FindHelp}}, out...)
		if f := m.findTarget(); f != nil && f.entry != "" {
			out = append(out[:2:2], binding{DeleteBack, uitext.BackspaceKey, uitext.DeleteHelp}, out[2])
		}
		return out
	}
	if m.composing() {
		return m.composeBindings(small)
	}
	out := []binding{{Quit, uitext.QuitKey, uitext.QuitHelp}, {Interrupt, uitext.InterruptKey, uitext.InterruptHelp}}
	if small {
		if m.focus == view.Agents {
			// A resize left the agents no room: the way back stays (C9b).
			out = append(out, binding{Back, uitext.EscapeKey, uitext.BackHelp})
		}
		return out
	}
	a := m.app
	if a == nil {
		out = append(out, binding{Left, uitext.FocusKey, uitext.FocusHelp}, binding{Back, uitext.EscapeKey, uitext.EscapeHelp})
		if m.focus == view.Navigation {
			out = append(out, binding{OpenList, uitext.EnterKey, uitext.EnterHelp})
		}
		return out
	}
	if a.expired {
		return out
	}
	if a.steps[stepMe].state != ready {
		if a.steps[stepMe].state == failed {
			out = append(out, binding{Refresh, uitext.RefreshKey, uitext.RetryHelp})
		}
		return out
	}
	if m.focus == view.Agents {
		// The agents' list (C9b): its own keys; esc and a second A go
		// back to where it was opened. Returning here also ends the
		// recursion below: agentsFit asks small of the model with the
		// agents in focus, small asks bindings, and those, here, do not
		// ask agentsFit again.
		return append(out, m.agentsBindings()...)
	}
	switch m.focus {
	case view.Navigation:
		out = append(out, m.chooserBindings()...)
	case view.List:
		out = append(out, m.listBindings()...)
	case view.Object:
		out = append(out, m.objectBindings()...)
	}
	if len(a.agents.list) > 0 && m.agentsFit() {
		out = append(out, binding{OpenAgents, uitext.AgentsKey, uitext.AgentsHelp})
	}
	out = append(out, m.refreshBinding()...)
	return m.withoutIdleScroll(append(out, binding{Left, uitext.FocusKey, uitext.FocusHelp}))
}

// refreshBinding is R, or Ctrl-R beside a field, when it would read anything.
func (m Model) refreshBinding() []binding {
	if !m.canRefresh() {
		return nil
	}
	help := uitext.RefreshHelp
	if m.app.anyFailed() {
		help = uitext.RetryHelp
	}
	key := uitext.RefreshKey
	if m.composing() {
		key = uitext.CtrlRKey
	}
	return []binding{{Refresh, key, help}}
}

// shown: something is open in the list pane (an inbox, the messages, the people
// or the tickets section), so Esc from the chooser has somewhere to go.
func (a *app) shown() bool {
	return a.active != nil || a.messages != nil || a.people != nil || a.projects != nil
}

func (m Model) chooserBindings() []binding {
	a := m.app
	var out []binding
	if len(a.entries()) > 1 {
		out = append(out, binding{Up, uitext.UpDownKey, uitext.HighlightHelp})
	}
	if a.canOpen(a.highlight, a.highlightSection) {
		help := uitext.OpenHelp
		switch a.highlightSection {
		case sectionTickets:
			help = uitext.OpenTicketsHelp
		case sectionMeetings:
			help = uitext.OpenMeetingsHelp
		case sectionMessages:
			help = uitext.OpenMessagesHelp
		case sectionPeople:
			help = uitext.OpenPeopleHelp
		}
		out = append(out, binding{OpenList, uitext.EnterKey, help})
	}
	if a.shown() {
		help := uitext.InboxHelp
		switch {
		case a.messages != nil:
			help = uitext.MessagesHelp
		case a.people != nil:
			help = uitext.PeopleHelp
		case a.meetingsSection():
			help = uitext.MeetingsHelp
		case a.projects != nil:
			help = uitext.TicketsHelp
		}
		out = append(out, binding{Back, uitext.EscapeKey, help})
	}
	return out
}

func (m Model) listBindings() []binding {
	a := m.app
	var out []binding
	switch {
	case a.active != nil:
		v := a.active
		if len(v.rows) > 1 {
			// The page keys move the selection by a page, to the ends at
			// the latest: they act whenever there is a second row, however
			// many rows the pane shows (a pane's capacity is not monotone
			// in the help's height, so nothing here reads the geometry).
			out = append(out, binding{Up, uitext.UpDownKey, uitext.SelectHelp}, binding{PageUp, uitext.PageUpDownKey, uitext.MoveHelp})
		}
		if v.selected != "" {
			help := uitext.DetailsHelp
			if _, ok := a.linkedConversation(); ok {
				help = uitext.OpenTicketHelp
			}
			out = append(out, binding{OpenList, uitext.EnterKey, help})
		}
		if _, ok := m.markTarget(); ok {
			out = append(out, binding{MarkRead, uitext.MarkReadKey, uitext.MarkReadHelp})
		}
		// The page keys one by one: each only where its page exists.
		if a.pagingOn() && !v.loading {
			if v.page > 1 {
				out = append(out, binding{PrevPage, uitext.PrevPageKey, uitext.PrevPageHelp})
			}
			if v.known && v.page < lastPage(v.total, v.perPage) {
				out = append(out, binding{NextPage, uitext.NextPageKey, uitext.NextPageHelp})
			}
		}
		out = append(out, binding{Back, uitext.EscapeKey, uitext.OrganisationsHelp})
	case a.messages != nil:
		// N1, N2: the rows and the pages; the pane follows the row, Enter
		// reads its conversation there.
		v := a.messages
		if len(v.rows) > 1 {
			out = append(out, binding{Up, uitext.UpDownKey, uitext.SelectHelp}, binding{PageUp, uitext.PageUpDownKey, uitext.MoveHelp})
		}
		if v.index(v.selected) >= 0 && a.conversationOn() {
			out = append(out, binding{OpenList, uitext.EnterKey, uitext.OpenTicketHelp})
		}
		if !v.loading {
			if v.page > 1 {
				out = append(out, binding{PrevPage, uitext.PrevPageKey, uitext.PrevPageHelp})
			}
			if v.known && v.page < lastPage(v.total, v.perPage) {
				out = append(out, binding{NextPage, uitext.NextPageKey, uitext.NextPageHelp})
			}
		}
		out = append(out, binding{Back, uitext.EscapeKey, uitext.OrganisationsHelp})
	case a.people != nil:
		// P1, P2: the rows, the pages and the search; the pane follows the row,
		// Enter goes there.
		v := a.people
		if len(v.rows) > 1 {
			out = append(out, binding{Up, uitext.UpDownKey, uitext.SelectHelp}, binding{PageUp, uitext.PageUpDownKey, uitext.MoveHelp})
		}
		if v.index(v.selected) >= 0 && a.personOn() {
			out = append(out, binding{OpenList, uitext.EnterKey, uitext.OpenTicketHelp})
		}
		if !v.loading {
			if v.page > 1 {
				out = append(out, binding{PrevPage, uitext.PrevPageKey, uitext.PrevPageHelp})
			}
			if v.known && v.page < lastPage(v.total, v.perPage) {
				out = append(out, binding{NextPage, uitext.NextPageKey, uitext.NextPageHelp})
			}
		}
		out = append(out, binding{Search, uitext.SearchKey, uitext.SearchHelp}, binding{Back, uitext.EscapeKey, uitext.OrganisationsHelp})
	case a.tickets != nil:
		v := a.tickets
		if v.isGrouped() {
			out = append(out, m.groupBindings(v)...)
		} else {
			if len(v.rows) > 1 {
				out = append(out, binding{Up, uitext.UpDownKey, uitext.SelectHelp}, binding{PageUp, uitext.PageUpDownKey, uitext.MoveHelp})
			}
			if v.selected != "" && a.ticketOn() {
				out = append(out, binding{OpenList, uitext.EnterKey, uitext.OpenTicketHelp})
			}
			if !v.loading {
				if v.page > 1 {
					out = append(out, binding{PrevPage, uitext.PrevPageKey, uitext.PrevPageHelp})
				}
				if v.known && v.page < lastPage(v.total, v.perPage) {
					out = append(out, binding{NextPage, uitext.NextPageKey, uitext.NextPageHelp})
				}
			}
		}
		if v.groupable() || v.known {
			out = append(out, binding{ToggleGroups, uitext.GroupKey, uitext.GroupHelp})
		}
		if a.searchOn() {
			out = append(out, binding{Search, uitext.SearchKey, uitext.SearchHelp})
		}
		out = append(out, binding{Back, uitext.EscapeKey, uitext.ProjectsHelp})
	case a.meetings != nil:
		// K7a, K7b: read only; Enter reads the meeting into the pane, the
		// page keys each only where its page exists.
		v := a.meetings
		if len(v.rows) > 1 {
			out = append(out, binding{Up, uitext.UpDownKey, uitext.SelectHelp}, binding{PageUp, uitext.PageUpDownKey, uitext.MoveHelp})
		}
		if v.index(v.selected) >= 0 && a.meetingOn() {
			out = append(out, binding{OpenList, uitext.EnterKey, uitext.OpenTicketHelp})
		}
		if !v.loading {
			if v.page > 1 {
				out = append(out, binding{PrevPage, uitext.PrevPageKey, uitext.PrevPageHelp})
			}
			if v.known && v.page < lastPage(v.total, v.perPage) {
				out = append(out, binding{NextPage, uitext.NextPageKey, uitext.NextPageHelp})
			}
		}
		out = append(out, binding{Search, uitext.SearchKey, uitext.SearchHelp}, binding{Back, uitext.EscapeKey, uitext.ProjectsHelp})
	case a.projects != nil:
		v := a.projects
		if len(v.rows) > 1 {
			out = append(out, binding{Up, uitext.UpDownKey, uitext.SelectHelp}, binding{PageUp, uitext.PageUpDownKey, uitext.MoveHelp})
		}
		if v.selected != "" {
			help := uitext.OpenTicketsHelp
			if v.section == sectionMeetings {
				help = uitext.OpenMeetingsHelp
			}
			out = append(out, binding{OpenList, uitext.EnterKey, help})
		}
		out = append(out, binding{Back, uitext.EscapeKey, uitext.OrganisationsHelp})
	default:
		out = append(out, binding{Back, uitext.EscapeKey, uitext.OrganisationsHelp})
	}
	return out
}

func (m Model) objectBindings() []binding {
	a := m.app
	var out []binding
	switch {
	case a.origin != nil:
		// The ticket opened from a notification (C1f): the ticket's keys,
		// r for its notification, Esc back to the details.
		out = append(out, m.ticketBindings()...)
		if _, ok := m.markTarget(); ok {
			out = append(out, binding{MarkRead, uitext.MarkReadKey, uitext.MarkReadHelp})
		}
		out = append(out, binding{Back, uitext.EscapeKey, a.ticketBack(uitext.NotificationHelp)})
	case a.active != nil:
		if a.active.opened != "" {
			out = append(out, binding{Up, uitext.UpDownKey, uitext.ScrollHelp}, binding{PageUp, uitext.PageUpDownKey, uitext.PageScrollHelp})
		}
		if _, ok := a.linkedTicket(); ok {
			out = append(out, binding{Order, uitext.OrderKey, uitext.OpenLinkedTicketHelp})
		}
		if _, ok := m.markTarget(); ok {
			out = append(out, binding{MarkRead, uitext.MarkReadKey, uitext.MarkReadHelp})
		}
		out = append(out, binding{Back, uitext.EscapeKey, uitext.CloseHelp})
	case a.messages != nil:
		// The conversation (N2), or the facts of the selected one (N1), where no
		// field has the keys (composeBindings).
		d := m.shownConversation()
		if d != nil || a.messages.index(a.messages.selected) >= 0 {
			out = append(out, binding{Up, uitext.UpDownKey, uitext.ScrollHelp}, binding{PageUp, uitext.PageUpDownKey, uitext.PageScrollHelp})
		}
		if d != nil && a.deps.Launcher != nil && d.hasFiles() {
			out = append(out, binding{NextArea, uitext.TabKey, uitext.NextFileHelp})
		}
		if _, _, ok := m.fileTarget(); ok {
			out = append(out, binding{OpenList, uitext.EnterKey, uitext.OpenFileHelp})
		}
		out = append(out, m.pageBinding()...)
		help := uitext.ListHelp
		if a.openedFromInbox() {
			help = uitext.InboxHelp
		}
		out = append(out, binding{Back, uitext.EscapeKey, help})
	case a.people != nil:
		if a.people.index(a.people.selected) >= 0 {
			out = append(out, binding{Up, uitext.UpDownKey, uitext.ScrollHelp}, binding{PageUp, uitext.PageUpDownKey, uitext.PageScrollHelp})
		}
		out = append(out, binding{Back, uitext.EscapeKey, uitext.ListHelp})
	case a.tickets != nil:
		out = append(out, m.ticketBindings()...)
		help := uitext.ListHelp
		if a.tickets.opened != "" {
			help = uitext.BackHelp
		}
		out = append(out, binding{Back, uitext.EscapeKey, a.ticketBack(help)})
	case a.meetingsSection():
		// The meeting (K7b): its sections, its find (F1) and its hits while
		// there are any, the scroll and w, its page in the browser; Esc ends
		// the find, else goes to the list.
		help := uitext.ListHelp
		if a.meetingInPane() {
			if len(a.meeting.areas()) > 1 {
				out = append(out, binding{NextArea, uitext.TabKey, uitext.NextAreaHelp})
			}
			out = append(out, binding{Search, uitext.SearchKey, uitext.FindHelp})
			if m.meetingHits() > 0 {
				out = append(out, binding{NextHit, uitext.HitKey, uitext.HitHelp})
			}
			out = append(out, binding{Up, uitext.UpDownKey, uitext.ScrollHelp}, binding{PageUp, uitext.PageUpDownKey, uitext.PageScrollHelp})
			out = append(out, m.pageBinding()...)
			if a.meeting.find.query != "" {
				help = uitext.EndFindHelp
			}
		}
		out = append(out, binding{Back, uitext.EscapeKey, help})
	case a.agentTicket():
		// The ticket an agent opened (C9b): its keys, Esc to the projects.
		out = append(out, m.ticketBindings()...)
		out = append(out, binding{Back, uitext.EscapeKey, a.ticketBack(uitext.ListHelp)})
	default:
		out = append(out, binding{Back, uitext.EscapeKey, uitext.ListHelp})
	}
	return out
}

// ticketBack is what Esc does on the ticket, first things first: the find
// ends (F2), the expansion closes, else otherwise.
func (a *app) ticketBack(otherwise uitext.ID) uitext.ID {
	switch d := a.detail; {
	case d == nil:
	case d.find.query != "":
		return uitext.EndFindHelp
	case d.expansion != nil:
		return uitext.CollapseHelp
	}
	return otherwise
}

// ticketBindings are the keys of the ticket in the pane (C1d): the
// sections, the find and its hits while there are any (F2), the comment
// selection, the pages and the order of the active section, the
// expansion, the scroll. Each is offered only where it acts.
func (m Model) ticketBindings() []binding {
	d := m.app.detail
	if d == nil || !d.known {
		return nil
	}
	out := []binding{{NextArea, uitext.TabKey, uitext.NextAreaHelp}, {Search, uitext.SearchKey, uitext.FindHelp}}
	if m.ticketHits() > 0 {
		out = append(out, binding{NextHit, uitext.HitKey, uitext.HitHelp})
	}
	switch stops := len(d.stops()); {
	case !d.arrowsSelect():
		out = append(out, binding{Up, uitext.UpDownKey, uitext.ScrollHelp})
	case d.area == areaAttachments:
		out = append(out, binding{Up, uitext.UpDownKey, uitext.FileHelp})
	case stops > len(d.record.Posts):
		// This entry says what the page has, not where the cursor stands: it
		// stays the same on every move.
		out = append(out, binding{Up, uitext.UpDownKey, uitext.CommentOrFileHelp})
	default:
		out = append(out, binding{Up, uitext.UpDownKey, uitext.CommentHelp})
	}
	if _, _, ok := m.fileTarget(); ok {
		out = append(out, binding{OpenList, uitext.EnterKey, uitext.OpenFileHelp})
	}
	if m.canTurn(-1) {
		out = append(out, binding{PrevPage, uitext.PrevPageKey, uitext.PrevPageHelp})
	}
	if m.canTurn(1) {
		out = append(out, binding{NextPage, uitext.NextPageKey, uitext.NextPageHelp})
	}
	if m.canOrder() {
		help := uitext.OldestFirst
		if !d.key.Newest {
			help = uitext.NewestFirst
		}
		out = append(out, binding{Order, uitext.OrderKey, help})
	}
	if _, ok := m.expandTarget(); ok {
		out = append(out, binding{Expand, uitext.ExpandKey, uitext.ExpandHelp})
	}
	out = append(out, m.xBinding()...)
	out = append(out, m.pageBinding()...)
	out = append(out, m.writeBindings()...)
	out = append(out, m.dBinding()...)
	return append(out, binding{PageUp, uitext.PageUpDownKey, uitext.PageScrollHelp})
}

// pageBinding is w, or Ctrl-O beside a field, where it acts: the pane shows a
// ticket, a meeting or a conversation whose page can be opened (pageTarget).
func (m Model) pageBinding() []binding {
	if _, ok := m.pageTarget(); !ok {
		return nil
	}
	key := uitext.OpenPageKey
	if m.composing() {
		key = uitext.CtrlOKey
	}
	return []binding{{OpenPage, key, uitext.OpenPageHelp}}
}

// writeBindings are the keys that write on the ticket in the pane, each
// where it acts.
func (m Model) writeBindings() []binding {
	var out []binding
	if _, ok := m.bookTarget(); ok {
		out = append(out, binding{BookTime, uitext.BookKey, uitext.BookHelp})
	}
	if _, ok := m.commentTarget(); ok {
		out = append(out, binding{AddComment, uitext.AddCommentKey, uitext.AddCommentHelp})
	}
	return out
}

// withoutIdleScroll drops the scroll bindings of the details when their text
// fits the pane, but page up where it reads a conversation's older posts.
// The pane is measured in the geometry of the help without
// them: if the text overflows there, it overflows the smaller pane the
// bindings' own line leaves (a text's lines depend on the width alone),
// and if it fits there, that is the pane the person gets. Help and dispatch
// agree either way.
func (m Model) withoutIdleScroll(out []binding) []binding {
	if m.focus != view.Object {
		return out
	}
	d := m.shownConversation()
	older := d != nil && d.olderPosts()
	without := slices.DeleteFunc(slices.Clone(out), func(b binding) bool {
		return b.kind == PageUp && !older || b.help == uitext.ScrollHelp
	})
	if len(without) == len(out) {
		return out
	}
	g := m.withNotice(layoutWith(m.width, m.height, len(view.HelpLines(toHelp(without), m.width, m.widthMethod)), m.focus))
	c := m.objectColumn()
	if view.Extent(c, g, view.Object, m.widthMethod) > view.Capacity(c, g) {
		return out
	}
	return without
}

// allowed is the set of actions the bindings cover. While the search line,
// the find line or a dialog is open, and there is room for it, every
// printable key is text (InsertText), which no binding names; a dialog
// sending, or held on what became of a send, takes no text.
func (m Model) allowed() map[Action]bool {
	set := map[Action]bool{}
	for _, b := range m.actions() {
		set[b.kind] = true
		if second, ok := pairs[b.kind]; ok {
			set[second] = true
		}
	}
	if (m.mode == TextEntry || m.mode == FindEntry) && !m.small() {
		set[InsertText] = true
	}
	if m.dialog != nil && len(m.dialog.entries) > 0 && !m.dialog.locked() && !m.small() {
		set[InsertText] = true
	}
	if set[Back] && m.focus == view.Agents {
		// A second A closes the agents as esc does; the help names esc.
		set[OpenAgents] = true
	}
	return set
}

// toHelp is the help line's entries of the bindings: all but those whose
// help is uitext.Unlisted, which act without a promise in the help (x on
// an agent with no pane to select says so in the status line, C9c).
func toHelp(bindings []binding) []present.KeyHelp {
	out := make([]present.KeyHelp, 0, len(bindings))
	for _, b := range bindings {
		if b.help == uitext.Unlisted {
			continue
		}
		out = append(out, present.KeyHelp{Key: uitext.Inline(b.key), Help: uitext.Inline(b.help)})
	}
	return out
}

// help is the help line's content: the bindings, in order. A dialog's stand
// in its box, and only what they leave out stands below it.
func (m Model) help() []present.KeyHelp {
	if m.dialog != nil && !m.small() {
		return toHelp([]binding{dialogInterrupt})
	}
	return toHelp(m.actions())
}
