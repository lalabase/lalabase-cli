package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/cache"
	"github.com/gboyke/lalabase-cli/internal/gateway"
	"github.com/gboyke/lalabase-cli/internal/present"
	"github.com/gboyke/lalabase-cli/internal/queue"
	"github.com/gboyke/lalabase-cli/internal/transport"
	"github.com/gboyke/lalabase-cli/internal/ui/view"
	"github.com/gboyke/lalabase-cli/internal/uitext"
)

// The messages section (N1): the person's conversations, of all
// organisations or of one, the newest post first, 25 of them; the object
// pane shows the selected row's facts. The memory keeps the pages for this
// session alone (api.Spec.MemoryOnly), and nothing here asks the disk:
// messages between people stay off it.
//
// It has the inbox's shape (one organisation or all, rows of a page) and
// stands beside it on purpose instead of sharing an abstraction with it (the
// plan's decision 2).

// messagesView is the first page of the person's conversations.
type messagesView struct {
	org string // "" for all organisations
	// name is the organisation's name when the list was opened, as the
	// inbox keeps it.
	name string
	key  cache.Key
	rows []api.ConversationRow
	status
	selected string
	// offset is the scroll of the selected row's facts in the pane.
	offset int
}

func (v *messagesView) index(id string) int {
	if id == "" {
		return -1
	}
	for i, r := range v.rows {
		if r.ID == id {
			return i
		}
	}
	return -1
}

func (v *messagesView) reselect() {
	if v.index(v.selected) < 0 {
		v.selected, v.offset = "", 0
		if len(v.rows) > 0 {
			v.selected = v.rows[0].ID
		}
	}
}

func (v *messagesView) moveSelection(delta int) {
	if len(v.rows) == 0 {
		return
	}
	at := max(0, v.index(v.selected))
	v.selected, v.offset = v.rows[max(0, min(len(v.rows)-1, at+delta))].ID, 0
}

func (a *app) messagesOn() bool { return a.on("conversations") }

// messagesKey is the read of the newest conversations of org, "" for all.
func (a *app) messagesKey(org string) cache.Key {
	k := a.ns.Key(api.ConversationsRESTSpec.Name)
	k.Global, k.Organisation, k.Page, k.PerPage = org == "", org, 1, gateway.ConversationPageSize
	return k
}

// --- entering and leaving ----------------------------------------------------

// openMessages opens the newest conversations of org ("" for all): from
// memory at once when the page is there, then one reload.
func (m Model) openMessages(org string) (Model, tea.Cmd) {
	a := m.app
	if !a.canOpen(org, sectionMessages) {
		return m, nil
	}
	m.focus = view.List
	if a.messages != nil && a.messages.org == org {
		return m, nil
	}
	a.leaveInbox()
	a.leaveTickets()
	a.leaveMessages()
	v := &messagesView{org: org, key: a.messagesKey(org)}
	if o := a.organisation(org); o != nil {
		v.name = o.Name
	}
	a.messages = v
	return m, a.loadMessages()
}

// leaveMessages closes the list and cancels its reads.
func (a *app) leaveMessages() {
	if a.messages != nil {
		a.cancelArea(gateway.Conversations)
		a.messages = nil
	}
}

// loadMessages shows the page from memory, if it is there and still reads,
// and starts exactly one reload of the person's priority.
func (a *app) loadMessages() tea.Cmd {
	v := a.messages
	if e, ok := a.store.Get(v.key); ok {
		page, ans := api.DecodeConversationsREST(transport.Answer{Class: transport.Object, Payload: e.Payload, Status: 200, Sent: true})
		if ans.OK() && gateway.CheckConversationsPage(v.key, page) == nil {
			v.rows = page.Data
			v.fromCache(e)
			v.reselect()
		} else {
			a.forget(v.key)
		}
	}
	v.loading = true
	return a.issue(gateway.Conversations, v.key, forMessages, queue.User)
}

// refreshMessages is R in the messages section: the page, not again while a
// read of it is out.
func (a *app) refreshMessages() tea.Cmd {
	v := a.messages
	v.loading = true
	if a.pending(v.key) {
		return nil
	}
	return a.issue(gateway.Conversations, v.key, forMessages, queue.User)
}

// --- results -----------------------------------------------------------------

// receiveMessages applies a page through the one way any result takes
// (receive: the waiter, the scope, the filing).
func (m Model) receiveMessages(r gateway.ConversationsResult) (Model, tea.Cmd) {
	a := m.app
	d, ok := m.receive(r)
	if !ok {
		return m, nil
	}
	v := a.messages
	if v == nil || v.key != r.Key {
		return m, nil
	}
	switch d {
	case cache.Replace:
		v.rows = r.Page.Data
		v.fresh(a.now())
		v.reselect()
	case cache.Remove:
		v.rows, v.selected = nil, ""
		v.removed()
		if m.focus == view.Object {
			m.focus = view.List
		}
	default:
		v.failed(d, r.Answer)
	}
	return m, nil
}

// --- the view ----------------------------------------------------------------

// messagesColumn is the list of conversations: the title, or the people's
// names, and how many messages are unread; below, the time and the first line
// of the last message. Every text is foreign and cleaned here (present).
func (m Model) messagesColumn() present.Column {
	a := m.app
	v := a.messages
	c := present.Column{Title: uitext.Inline(uitext.Messages), Cursor: -1}
	c.Notice = v.notice(uitext.NoConversations, len(v.rows) == 0)
	c.Rows = make([]present.Row, 0, len(v.rows))
	for i, r := range v.rows {
		if r.ID == v.selected {
			c.Cursor = i
		}
		secondary := a.when(r.LastPostAt)
		if l := r.LastMessage; l != nil {
			secondary += " · " + writerOf(l) + ": " + firstWords(l)
		}
		row := present.Row{Primary: present.NewInline(a.conversationName(r)), Secondary: present.NewInline(secondary)}
		if r.Unread > 0 {
			row.Trailing, row.TrailingStyle = uitext.Fill(uitext.CountValue, r.Unread), present.Strong
		}
		c.Rows = append(c.Rows, row)
	}
	return c
}

// conversationColumn is the object pane in the messages section: the facts of
// the selected row, from the row alone.
func (m Model) conversationColumn() present.Column {
	a := m.app
	v := a.messages
	c := present.Column{Title: uitext.Inline(uitext.Conversation), Cursor: -1}
	i := v.index(v.selected)
	if i < 0 {
		c.Text = uitext.Body(uitext.NoItem)
		return c
	}
	r := v.rows[i]
	label := func(id uitext.ID, value string) string { return uitext.Inline(id).String() + ": " + value }
	lines := []string{
		label(uitext.LabelTitle, titleOf(r)),
		label(uitext.LabelPeople, a.peopleOf(r)),
		label(uitext.LabelOrganisation, textOr(r.Organisation.Name, uitext.UnnamedOrganisation)),
		label(uitext.LabelUnreadMessages, uitext.Fill(uitext.CountValue, r.Unread).String()),
		label(uitext.LabelLastMessage, a.when(r.LastPostAt)),
	}
	if l := r.LastMessage; l != nil {
		words := firstWords(l)
		if l.Text != nil {
			if whole := present.NewBody(*l.Text).String(); strings.TrimSpace(whole) != "" {
				words = whole
			}
		}
		lines = append(lines, "", writerOf(l)+": "+words)
	}
	c.Text, c.Offset = present.NewBody(strings.Join(lines, "\n")), v.offset
	return c
}

// titleOf is the title of a conversation, cleaned; many have none.
func titleOf(r api.ConversationRow) string {
	if r.Title == nil {
		return uitext.Inline(uitext.UntitledConversation).String()
	}
	return textOr(*r.Title, uitext.UntitledConversation)
}

// conversationName is the one line that names a conversation: its title, else
// the names of the other people in it, else that it has no title.
func (a *app) conversationName(r api.ConversationRow) string {
	if r.Title != nil && strings.TrimSpace(present.NewInline(*r.Title).String()) != "" {
		return titleOf(r)
	}
	var names []string
	for _, p := range r.People {
		if p.ID != a.me.User.ID {
			names = append(names, personName(&p))
		}
	}
	if len(names) == 0 {
		return titleOf(r)
	}
	return strings.Join(names, ", ")
}

// peopleOf names everybody in a conversation, the person as "Name (you)".
func (a *app) peopleOf(r api.ConversationRow) string {
	names := make([]string, 0, len(r.People))
	for _, p := range r.People {
		name := personName(&p)
		if p.ID == a.me.User.ID {
			name += " " + uitext.Inline(uitext.You).String()
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

// personName is a person's name, cleaned; an erased account (nil) and one
// without a name have none.
func personName(p *api.Person) string {
	if p == nil || p.Name == nil {
		return uitext.Inline(uitext.UnknownUser).String()
	}
	return textOr(*p.Name, uitext.UnknownUser)
}

// writerOf names who wrote the last message: "You" for one's own.
func writerOf(l *api.LastMessage) string {
	if l.Own {
		return uitext.Inline(uitext.OwnMessage).String()
	}
	return personName(l.Author)
}

// firstWords is the first line of the last message that says something, else
// how many files it holds.
func firstWords(l *api.LastMessage) string {
	if l.Text != nil {
		for line := range strings.Lines(*l.Text) {
			if text := present.NewInline(line).String(); strings.TrimSpace(text) != "" {
				return text
			}
		}
	}
	switch {
	case l.FilesCount == 1:
		return uitext.Inline(uitext.OneFile).String()
	case l.FilesCount > 1:
		return uitext.Fill(uitext.FileCount, l.FilesCount).String()
	}
	return uitext.Inline(uitext.NoMessage).String()
}
