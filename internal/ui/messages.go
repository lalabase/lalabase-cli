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
// organisations or of one, page by page, the newest post first; the object
// pane shows the selected row's conversation (conversation.go). The memory keeps
// the pages for this
// session alone (api.Spec.MemoryOnly), and nothing here asks the disk:
// messages between people stay off it.
//
// It has the inbox's shape (one organisation or all, a page of rows) and
// stands beside it on purpose instead of sharing an abstraction with it (the
// plan's decision 2).

// messagesView is one page of the person's conversations.
type messagesView struct {
	org string // "" for all organisations
	// name is the organisation's name when the list was opened, as the
	// inbox keeps it.
	name           string
	page           int
	key            cache.Key
	rows           []api.ConversationRow
	total, perPage int
	status
	selected string
	// offset is the scroll of what the selected row says in the pane.
	offset    int
	corrected bool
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

// messagesKey is the read of a page of the conversations of org, "" for all.
func (a *app) messagesKey(org string, page int) cache.Key {
	k := a.ns.Key(api.ConversationsRESTSpec.Name)
	k.Global, k.Organisation, k.Page, k.PerPage = org == "", org, page, gateway.ConversationPageSize
	return k
}

// partlyReached: the token reaches org with some of its projects alone (""
// for any organisation), so it reads no conversation there: a conversation
// belongs to no project. A server that does not say is believed to reach
// all.
func (a *app) partlyReached(org string) bool {
	for _, o := range a.me.ScopedOrganisations {
		if (org == "" || o.ID == org) && o.AllProjects != nil && !*o.AllProjects {
			return true
		}
	}
	return false
}

// --- entering and leaving ----------------------------------------------------

// openMessages opens the conversations of org ("" for all): the remembered
// page and row, from memory at once when the page is there, then one reload.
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
	a.leavePeople()
	pos := a.rememberedMessages[org]
	v := &messagesView{org: org, page: max(1, pos.page), selected: pos.selected}
	if o := a.organisation(org); o != nil {
		v.name = o.Name
	}
	v.key = a.messagesKey(org, v.page)
	a.messages = v
	return m, tea.Batch(a.loadMessages(), m.selectionChanged())
}

// leaveMessages closes the list, remembering its position and canceling its
// reads.
func (a *app) leaveMessages() {
	if a.messages != nil {
		a.rememberMessages()
		a.cancelArea(gateway.Conversations)
		a.dropConversation()
		a.messages = nil
	}
}

func (a *app) rememberMessages() {
	if v := a.messages; v != nil {
		a.rememberedMessages[v.org] = position{page: v.page, selected: v.selected}
	}
}

// loadMessages shows the page from memory, if it is there and still reads,
// and starts exactly one reload of the person's priority.
func (a *app) loadMessages() tea.Cmd {
	v := a.messages
	if e, ok := a.store.Get(v.key); ok {
		page, ans := api.DecodeConversationsREST(transport.Answer{Class: transport.Object, Payload: e.Payload, Status: 200, Sent: true})
		if ans.OK() && gateway.CheckConversationsPage(v.key, page) == nil {
			v.rows, v.total, v.perPage = page.Data, page.Meta.Total, page.Meta.PerPage
			v.fromCache(e)
			v.reselect()
		} else {
			a.forget(v.key)
		}
	}
	v.loading = true
	return a.issue(gateway.Conversations, v.key, forMessages, queue.User)
}

// turnMessagesPage moves to the previous or next server page, when there is
// one and no load is pending.
func (m Model) turnMessagesPage(delta int) (Model, tea.Cmd) {
	a := m.app
	v := a.messages
	if v == nil || v.loading {
		return m, nil
	}
	target := v.page + delta
	if target < 1 || (delta > 0 && (!v.known || target > lastPage(v.total, v.perPage))) {
		return m, nil
	}
	a.cancelArea(gateway.Conversations)
	v.page, v.key.Page = target, target
	v.rows, v.status = nil, status{}
	v.selected, v.offset, v.corrected = "", 0, false
	a.rememberMessages()
	m.focus = view.List
	a.dropConversation()
	return m, tea.Batch(a.loadMessages(), m.selectionChanged())
}

// retryMessages is R on the list: the page, and the preview of a conversation
// that failed with it.
func (a *app) retryMessages() tea.Cmd {
	a.retryPreview()
	return a.refreshMessages()
}

// refreshMessages reads the page again, not again while a read of it is out:
// for R, and after a mark or a reply.
func (a *app) refreshMessages() tea.Cmd {
	v := a.messages
	v.corrected, v.loading = false, true
	if a.pending(v.key) {
		return nil
	}
	return a.issue(gateway.Conversations, v.key, forMessages, queue.User)
}

// --- results -----------------------------------------------------------------

// receiveMessages applies a page through the one way any result takes
// (receive: the waiter, the scope, the filing): the counts first, whatever is
// open meanwhile (issueMessageCounts), then the view of the key.
func (m Model) receiveMessages(r gateway.ConversationsResult) (Model, tea.Cmd) {
	a := m.app
	d, ok := m.receive(r)
	if !ok {
		return m, nil
	}
	switch d {
	case cache.Replace:
		a.countMessages(uint64(r.Flight), r.Key, r.Page)
		a.overtakeMarks(r.Key.Organisation, "")
	case cache.Remove:
		a.setMessageCount(r.Key.Organisation, count{seq: uint64(r.Flight)})
	}
	v := a.messages
	if v == nil {
		return m, nil
	}
	sameResource := d == cache.Remove && v.key.Resource() == r.Key.Resource()
	if v.key != r.Key && !sameResource {
		return m, nil
	}
	switch d {
	case cache.Replace:
		v.rows, v.total, v.perPage = r.Page.Data, r.Page.Meta.Total, r.Page.Meta.PerPage
		v.fresh(a.now())
		v.reselect()
		m.listedAgain()
		m, cmd := m.correctMessagesPage()
		if len(v.rows) == 0 && m.focus == view.Object && a.conversation == nil {
			m.focus = view.List
		}
		return m, tea.Batch(cmd, m.selectionChanged())
	case cache.Remove:
		v.rows, v.total, v.selected = nil, 0, ""
		v.removed()
		if a.partlyReached(v.org) {
			// The server answers an organisation it reads no conversation in
			// as one that is not there: the token's reach is the reason.
			v.err = uitext.Inline(uitext.NoConversationsReach)
		}
		a.dropConversation()
		if m.focus == view.Object {
			m.focus = view.List
		}
	default:
		v.failed(d, r.Answer)
	}
	return m, nil
}

// correctMessagesPage follows a page beyond the last one, as the other lists
// do: once to the last page, a second shrink stops and offers R, a total of
// zero shows an empty page 1. The server answered such a page with the last
// one's rows, which are not shown under the wrong number.
func (m Model) correctMessagesPage() (Model, tea.Cmd) {
	a := m.app
	v := a.messages
	last := lastPage(v.total, v.perPage)
	if v.page <= last {
		return m, nil
	}
	a.store.Apply(v.key, cache.Remove, nil, a.now())
	a.scope.Invalidate(v.key)
	v.rows, v.selected, v.offset = nil, "", 0
	if v.total == 0 {
		v.page, v.key.Page = 1, 1
		a.rememberMessages()
		return m, nil
	}
	if v.corrected {
		v.err = uitext.Inline(uitext.ListShrank)
		return m, nil
	}
	v.corrected = true
	a.cancelArea(gateway.Conversations)
	v.page, v.key.Page = last, last
	v.known, v.loading = false, true
	a.rememberMessages()
	return m, a.issue(gateway.Conversations, v.key, forMessages, queue.User)
}

// countMessages takes the counts a page of the list carries: of its
// organisation, or of all of them, each stamped with the request, so an older
// answer changes none a newer one set. An organisation a list of all does not
// name has no count: the token reads no conversation there.
func (a *app) countMessages(seq uint64, key cache.Key, p api.ConversationPage) {
	seen := map[string]count{key.Organisation: {known: true, value: p.Meta.Unread, seq: seq}}
	if key.Global {
		for id := range a.messageCounts {
			if id != "" {
				seen[id] = count{seq: seq}
			}
		}
		for _, c := range p.Meta.ByOrganisation {
			seen[c.ID] = count{known: true, value: c.Unread, seq: seq}
		}
	}
	for id, c := range seen {
		a.setMessageCount(id, c)
	}
}

// issueMessageCounts reads the list of all organisations for the counts it
// carries, in the counters' area, whatever list is open (refreshPlan). A read
// already out is not issued again.
func (a *app) issueMessageCounts() tea.Cmd {
	key := a.messagesKey("", 1)
	if a.pending(key) {
		return nil
	}
	return a.issue(gateway.Organisations, key, forMessages, queue.User)
}

// startMessageCounts is that read at the start (N9), where the server has the
// list.
func (a *app) startMessageCounts() tea.Cmd {
	if !a.messagesOn() {
		return nil
	}
	return a.issueMessageCounts()
}

func (a *app) setMessageCount(org string, c count) {
	if c.seq > a.messageCounts[org].seq {
		a.messageCounts[org] = c
	}
}

// --- the view ----------------------------------------------------------------

// messagesColumn is the page of conversations: the title, or the people's
// names, and how many messages are unread; below, the time of the last entry
// and the first line of the last message. The entry may be a later one than the
// message: somebody joined or left. The list is ordered by that time, and
// names none of the message. Every text is foreign and cleaned here (present).
func (m Model) messagesColumn() present.Column {
	a := m.app
	v := a.messages
	c := present.Column{Title: uitext.Inline(uitext.Messages), Cursor: -1}
	empty := uitext.NoneOnConversationPage
	if v.total == 0 {
		empty = uitext.NoConversations
		if a.partlyReached(v.org) {
			empty = uitext.NoConversationsReach
		}
	}
	c.Notice = v.notice(empty, len(v.rows) == 0)
	c.Rows = make([]present.Row, 0, len(v.rows))
	for i, r := range v.rows {
		if r.ID == v.selected {
			c.Cursor = i
		}
		secondary := a.when(r.LastPostAt)
		if l := r.LastMessage; l != nil {
			secondary += " · " + writerOf(l) + ": " + firstWords(l)
		}
		row := present.Row{Primary: present.NewInline(a.conversationName(r.ConversationHead)), Secondary: present.NewInline(secondary)}
		if r.Unread > 0 {
			row.Trailing, row.TrailingStyle = uitext.Fill(uitext.CountValue, r.Unread), present.Strong
		}
		c.Rows = append(c.Rows, row)
	}
	return c
}

// conversationRowColumn is the pane while it has no posts to show: what the row
// alone says of the conversation, laid out as the conversation will be, down to
// its last message, which the server cuts short.
func (m Model) conversationRowColumn(id string) present.Column {
	a := m.app
	v := a.messages
	c := present.Column{Title: uitext.Inline(uitext.Conversation), Cursor: -1}
	i := v.index(id)
	if i < 0 {
		c.Text = uitext.Body(uitext.NoItem)
		return c
	}
	r := v.rows[i]
	_, meta := m.objectLayout()
	record := api.Conversation{ConversationHead: r.ConversationHead}
	if meta {
		c.Meta = a.conversationBar(record)
	}
	t := a.conversationTop(record, meta)
	if l := r.LastMessage; l != nil {
		var words string
		if l.Text != nil {
			words = present.NewBody(*l.Text).String()
		}
		if strings.TrimSpace(words) == "" {
			words = firstWords(l)
		}
		tone := present.Author
		if l.Own {
			tone = present.Own
		}
		t.addLead(writerOf(l), tone, "", present.Faint)
		t.add(bodyLine, words)
	}
	c.Title = present.NewInline(a.conversationName(r.ConversationHead))
	c.Text, c.Styles, c.Offset = present.NewBody(strings.Join(t.lines, "\n")), t.styles, v.offset
	return c
}

// titleOf is the title of a conversation, cleaned, or "" when nothing
// readable is left of it; many have none.
func titleOf(r api.ConversationHead) string {
	if r.Title == nil {
		return ""
	}
	if text := present.NewInline(*r.Title).String(); strings.TrimSpace(text) != "" {
		return text
	}
	return ""
}

// conversationName is the one line that names a conversation: its title, else
// the names of the other people in it, else that it has no title. One of which
// neither is known yet (an inbox row names none) is a conversation: everybody in
// one is among its people, the person included.
func (a *app) conversationName(r api.ConversationHead) string {
	if title := titleOf(r); title != "" {
		return title
	}
	if len(r.People) == 0 {
		return uitext.Inline(uitext.Conversation).String()
	}
	me := a.ownID()
	var names []string
	for _, p := range r.People {
		if p.ID != me {
			names = append(names, personOf(&p))
		}
	}
	if len(names) == 0 {
		return uitext.Inline(uitext.UntitledConversation).String()
	}
	return strings.Join(names, ", ")
}

// peopleOf names everybody in a conversation, the person as "Name (you)".
func (a *app) peopleOf(r api.ConversationHead) []string {
	me := a.ownID()
	names := make([]string, 0, len(r.People))
	for _, p := range r.People {
		name := personOf(&p)
		if p.ID == me {
			name += " " + uitext.Inline(uitext.You).String()
		}
		names = append(names, name)
	}
	return names
}

// writerOf names who wrote the last message: "You" for one's own; an erased
// account (nil) and one without a name are unknown (personOf).
func writerOf(l *api.LastMessage) string {
	if l.Own {
		return uitext.Inline(uitext.OwnMessage).String()
	}
	return personOf(l.Author)
}

// firstWords is the first line of the last message that says something, else
// how many files it holds.
func firstWords(l *api.LastMessage) string {
	if l.Text != nil {
		for line := range strings.Lines(*l.Text) {
			if text := strings.TrimSpace(present.NewInline(line).String()); text != "" {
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
