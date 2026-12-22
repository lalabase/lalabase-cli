package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/cache"
	"github.com/gboyke/lalabase-cli/internal/gateway"
	"github.com/gboyke/lalabase-cli/internal/present"
	"github.com/gboyke/lalabase-cli/internal/queue"
	"github.com/gboyke/lalabase-cli/internal/transport"
	"github.com/gboyke/lalabase-cli/internal/ui/view"
	"github.com/gboyke/lalabase-cli/internal/uitext"
)

// The conversation in the object pane (N2a): read when Enter or the arrow
// brings the focus to it, two reads (what it is, its newest posts), never for
// a row the cursor only rests on: the pane shows that row's facts. Messages
// stand oldest first and the pane opens at its end, at the newest. Read only.
// Like the list it stays in memory alone, and the disk is never asked.
//
// It stays in the pane while the focus is there, whatever a new list brings:
// somebody writes elsewhere, the rows move, and the text a person reads must
// not change into another conversation's.

// conversationDetail is the conversation in the pane. Its two parts are read
// and fail apart.
type conversationDetail struct {
	id string
	// asOf is the time of the last entry the list's row named when both parts
	// were read: a row that names another one has news the pane lacks.
	asOf string
	// head.record is the row's facts until the head was read, with no project.
	head struct {
		status
		key    cache.Key
		record api.Conversation
	}
	posts struct {
		status
		key  cache.Key
		page api.ConversationPosts
	}
	// gen counts the pages of posts shown: a new one is wrapped again.
	gen uint64
	// atEnd: the pane keeps its last line in sight, until the person scrolls
	// away from it to offset.
	atEnd  bool
	offset int
	wrap   conversationWrap
	// wraps counts the wraps of the text, for the tests of the cache.
	wraps int
}

// conversationWrap is the pane's text wrapped once, and what it was wrapped
// from and at.
type conversationWrap struct {
	key    conversationWrapKey
	lines  []string
	styles []present.LineStyle
}

type conversationWrapKey struct {
	width  int
	method ansi.Method
	gen    uint64
	head   string
}

func (a *app) conversationOn() bool { return a.on("conversation") }

// conversationKey is the read of what a conversation is, conversationPostsKey
// that of its newest posts.
func (a *app) conversationKey(org, id string) cache.Key {
	k := a.ns.Key(api.ConversationRESTSpec.Name)
	k.Organisation, k.Ticket = org, id
	return k
}

func (a *app) conversationPostsKey(org, id string) cache.Key {
	k := a.ns.Key(api.ConversationPostsRESTSpec.Name)
	k.Organisation, k.Ticket, k.PostsPerPage = org, id, gateway.ConversationPostsSize
	return k
}

// --- opening and leaving -----------------------------------------------------

// openConversation is Enter on a row: the focus moves to the pane, which
// shows the conversation from its newest post up; what of it the pane does not
// hold fresh is read.
func (m Model) openConversation() (Model, tea.Cmd) {
	a := m.app
	d := a.selectedConversation()
	if d == nil {
		return m, nil
	}
	m.focus, d.atEnd = view.Object, true
	return m, a.readConversation(d, false)
}

// conversationSelectionChanged follows what may have changed the selection or
// the focus: the conversation goes when the focus is elsewhere and its row is
// not the selected one; a pane that has the focus and holds none reads the
// selected row's. One it holds is read again when its row has news, else that
// is Enter's and R's.
func (m Model) conversationSelectionChanged() tea.Cmd {
	a := m.app
	d := a.conversation
	if m.focus != view.Object {
		if d != nil && d.id != a.messages.selected {
			a.dropConversation()
		}
		return nil
	}
	if d != nil && a.lastEntry(d) == d.asOf {
		return nil
	}
	if d == nil {
		d = a.selectedConversation()
	}
	if d == nil {
		return nil
	}
	return a.readConversation(d, false)
}

// selectedConversation makes the pane hold the selected row's conversation:
// the one there, or a new one with what the memory keeps of it. nil without a
// row, or without the feature.
func (a *app) selectedConversation() *conversationDetail {
	v := a.messages
	i := v.index(v.selected)
	if i < 0 || !a.conversationOn() {
		return nil
	}
	if d := a.conversation; d != nil && d.id == v.selected {
		return d
	}
	a.dropConversation()
	org := v.rows[i].Organisation.ID
	d := &conversationDetail{id: v.selected, atEnd: true}
	d.head.record.ConversationHead = v.rows[i].ConversationHead
	d.head.key, d.posts.key = a.conversationKey(org, d.id), a.conversationPostsKey(org, d.id)
	if e, ok := a.store.Get(d.head.key); ok {
		if record, ans := api.DecodeConversationREST(transport.Answer{Class: transport.Object, Payload: e.Payload, Status: 200, Sent: true}); ans.OK() && gateway.CheckConversation(d.head.key, record) == nil {
			d.head.record = record
			d.head.fromCache(e)
		} else {
			a.forget(d.head.key)
		}
	}
	if e, ok := a.store.Get(d.posts.key); ok {
		if page, ans := api.DecodeConversationPostsREST(transport.Answer{Class: transport.Object, Payload: e.Payload, Status: 200, Sent: true}); ans.OK() && gateway.CheckConversationPosts(d.posts.key, page) == nil {
			d.posts.page = page
			d.posts.fromCache(e)
		} else {
			a.forget(d.posts.key)
		}
	}
	a.conversation = d
	return d
}

// lastEntry is the time of the conversation's last entry as the list's row
// names it; what it was as of without a row.
func (a *app) lastEntry(d *conversationDetail) string {
	if i := a.messages.index(d.id); i >= 0 {
		return a.messages.rows[i].LastPostAt
	}
	return d.asOf
}

// readConversation reads both parts of the conversation as the person's, each
// unless a read of it is out or, without again and without news in its row,
// the pane holds it fresh. A read that is out may be older than the news, which
// then stay for the next look.
func (a *app) readConversation(d *conversationDetail, again bool) tea.Cmd {
	last := a.lastEntry(d)
	again = again || last != d.asOf
	if !a.pending(d.head.key) && !a.pending(d.posts.key) {
		d.asOf = last
	}
	var cmds []tea.Cmd
	read := func(s *status, k cache.Key) {
		if a.pending(k) || !again && s.holds() {
			return
		}
		s.loading = true
		cmds = append(cmds, a.issue(gateway.Conversation, k, forConversation, queue.User))
	}
	read(&d.head.status, d.head.key)
	read(&d.posts.status, d.posts.key)
	return tea.Batch(cmds...)
}

// refreshConversation is R on the conversation.
func (a *app) refreshConversation() tea.Cmd { return a.readConversation(a.conversation, true) }

// canRefreshConversation: R would read one of its parts now.
func (a *app) canRefreshConversation() bool {
	d := a.conversation
	return !a.pending(d.head.key) || !a.pending(d.posts.key)
}

// dropConversation empties the pane, canceling its reads.
func (a *app) dropConversation() {
	if a.conversation != nil {
		a.cancelArea(gateway.Conversation)
		a.conversation = nil
	}
}

// --- results -----------------------------------------------------------------

// receiveConversation applies what a conversation is, receiveConversationPosts
// its newest posts, each through the one way any result takes. The list stays
// as it is: only the pane says what was refused.
func (m Model) receiveConversation(r gateway.ConversationResult) (Model, tea.Cmd) {
	a := m.app
	dec, ok := m.receive(r)
	if d := a.conversation; ok && d != nil && d.head.key == r.Key {
		switch dec {
		case cache.Replace:
			d.head.record = r.Conversation
			d.head.fresh(a.now())
		case cache.Remove:
			a.conversationGone()
		default:
			d.head.failed(dec, r.Answer)
		}
	}
	return m, nil
}

func (m Model) receiveConversationPosts(r gateway.ConversationPostsResult) (Model, tea.Cmd) {
	a := m.app
	dec, ok := m.receive(r)
	if d := a.conversation; ok && d != nil && d.posts.key == r.Key {
		switch dec {
		case cache.Replace:
			d.posts.page = r.Posts
			d.posts.fresh(a.now())
			d.gen++
		case cache.Remove:
			a.conversationGone()
		default:
			d.posts.failed(dec, r.Answer)
		}
	}
	return m, nil
}

// conversationGone: the server answered one part as not found, which is its
// answer for a conversation the person no longer reads. Both parts leave the
// pane and the memory, and the read of the other one is canceled. The head
// goes back to the row's facts, as before its first read: what the list says
// stands, and a read that brings the posts again names them.
func (a *app) conversationGone() {
	d := a.conversation
	a.cancelArea(gateway.Conversation)
	a.forget(d.head.key)
	a.forget(d.posts.key)
	head := d.head.record.ConversationHead
	if v := a.messages; v != nil {
		if i := v.index(d.id); i >= 0 {
			head = v.rows[i].ConversationHead
		}
	}
	d.head.record, d.posts.page = api.Conversation{ConversationHead: head}, api.ConversationPosts{}
	d.head.removed()
	d.posts.removed()
	d.head.loading, d.posts.loading = false, false
	d.gen++
}

// --- the view ----------------------------------------------------------------

// shownConversation is the conversation the pane draws, nil when it shows a
// row's facts: without one, and before its posts came. Beside a list on
// another row there is none (conversationSelectionChanged).
func (m Model) shownConversation() *conversationDetail {
	if d := m.app.conversation; d != nil && d.posts.known {
		return d
	}
	return nil
}

// conversationColumn is the object pane in the messages section: the
// conversation once its posts are there, under its name; before that, and for
// a row that was not opened, the row's facts.
func (m Model) conversationColumn() present.Column {
	a := m.app
	d := m.shownConversation()
	if d == nil {
		d = a.conversation
		if d == nil {
			return m.conversationFactsColumn(a.messages.selected)
		}
		c := m.conversationFactsColumn(d.id)
		c.Notice = d.notice()
		return c
	}
	head := d.head.record
	c := present.Column{Title: present.NewInline(a.conversationName(head.ConversationHead)), Cursor: -1, Notice: d.notice()}
	g := layoutWith(m.width, m.height, 1, m.focus)
	meta := view.MetaFits(view.InnerWidth(g, view.Object))
	if meta {
		c.Meta = a.conversationBar(head)
	}
	c.Wrapped, c.Styles = a.conversationLines(d, head, c, view.TextWidth(c, g, view.Object), meta, m.widthMethod)
	c.Offset = d.offset
	if d.atEnd {
		c.Offset = len(c.Wrapped) // the view keeps the last line at the bottom
	}
	return c
}

// notice says what the reads of the two parts brought: an error first, the
// posts' before the head's, then what the posts are, then the head.
func (d *conversationDetail) notice() present.Inline {
	posts, head := d.posts.notice(uitext.NoMessages, len(d.posts.page.Data) == 0), d.head.notice(uitext.NoItem, false)
	if d.posts.err.String() == "" && (d.head.err.String() != "" || posts.String() == "") {
		return head
	}
	return posts
}

// conversationBar is the conversation's facts for the bar on the pane's
// right: its organisation, its project if it has one, its people.
func (a *app) conversationBar(r api.Conversation) []present.MetaLine {
	label := func(id uitext.ID) present.MetaLine {
		return present.MetaLine{Text: uitext.Inline(id), Style: present.Faint}
	}
	value := func(text string) present.MetaLine { return present.MetaLine{Text: present.NewInline(text)} }
	bar := []present.MetaLine{label(uitext.Organisation), value(textOr(r.Organisation.Name, uitext.UnnamedOrganisation))}
	if r.Project != nil {
		bar = append(bar, present.MetaLine{}, label(uitext.BarProject), value(textOr(r.Project.Name, uitext.UnnamedProject)))
	}
	bar = append(bar, present.MetaLine{}, label(uitext.BarPeople))
	for _, name := range a.peopleOf(r.ConversationHead) {
		bar = append(bar, value(name))
	}
	return bar
}

// conversationLines is the pane's text wrapped at width: from the wrap before
// when the width, the posts and the head are the same, else wrapped once more.
// The head is small and built for every frame.
func (a *app) conversationLines(d *conversationDetail, r api.Conversation, c present.Column, width int, meta bool, method ansi.Method) ([]string, []present.LineStyle) {
	t := ticketLines{}
	t.addLead(a.conversationName(r.ConversationHead), present.Strong, "", present.Strong)
	if !meta {
		facts := textOr(r.Organisation.Name, uitext.UnnamedOrganisation)
		if r.Project != nil {
			facts += " · " + textOr(r.Project.Name, uitext.UnnamedProject)
		}
		t.add(present.LineStyle{RestStyle: present.Faint}, facts, strings.Join(a.peopleOf(r.ConversationHead), ", "))
	}
	t.add(plainLine, "")
	key := conversationWrapKey{width: width, method: method, gen: d.gen, head: strings.Join(t.lines, "\n")}
	if d.wrap.lines == nil || d.wrap.key != key {
		a.addTalk(&t, d.posts.page)
		c.Text, c.Styles = present.NewBody(strings.Join(t.lines, "\n")), t.styles
		lines, styles, _ := view.Wrap(c, width, method)
		d.wrap = conversationWrap{key: key, lines: lines, styles: styles}
		d.wraps++
	}
	return d.wrap.lines, d.wrap.styles
}

// addTalk appends the posts, oldest first: a message as a ticket's comment
// (who wrote it, the time, its text and its files), a system entry as one
// faint line. Every text is foreign and cleaned here.
func (a *app) addTalk(t *ticketLines, page api.ConversationPosts) {
	t.file = -1
	if older := page.Meta.Older; older != nil && *older {
		t.add(present.LineStyle{RestStyle: present.Faint}, uitext.Inline(uitext.OlderMessages).String(), "")
	}
	me := a.ownID()
	for i, p := range page.Data {
		if i > 0 {
			t.add(plainLine, "")
		}
		if p.Kind == api.PostSystem {
			t.addLead("", present.Faint, systemEntry(p)+" · "+a.when(p.CreatedAt), present.Faint)
			continue
		}
		author, tone := personOf(p.Author), present.Author
		if p.Author != nil && p.Author.ID == me {
			author, tone = author+" "+uitext.Inline(uitext.You).String(), present.Own
		}
		t.addLead(author, tone, "  "+a.when(p.CreatedAt), present.Faint)
		words := p.Text != nil && strings.TrimSpace(present.NewBody(*p.Text).String()) != ""
		if words {
			t.add(bodyLine, *p.Text)
		}
		for _, f := range p.Files {
			name, rest := fileLine(f)
			t.addFile(f, name, rest, "")
		}
		switch n := p.WithdrawnFiles; {
		case n == 1:
			t.add(noteLine, uitext.Inline(uitext.FileTakenBack).String())
		case n > 1:
			t.add(noteLine, uitext.Fill(uitext.FilesTakenBack, n).String())
		case !words && len(p.Files) == 0:
			t.add(noteLine, uitext.Inline(uitext.NoText).String())
		}
	}
}

// systemEntries are the sentences of the keys the client knows. The server
// names who did it, not whom it is about, so a sentence says no more; an
// ended membership names nobody.
var systemEntries = map[string]uitext.ID{
	"participant_added": uitext.EntryAdded, "participant_removed": uitext.EntryRemoved,
	"invitation_accepted": uitext.EntryAccepted, "successor_joined": uitext.EntrySuccessor,
}

// systemEntry is the sentence of a system entry, a general one for a key the
// client does not know: the keys are an open list.
func systemEntry(p api.ConversationPost) string {
	if p.SystemEvent != nil {
		if id, ok := systemEntries[*p.SystemEvent]; ok {
			return uitext.Fill(id, personOf(p.Author)).String()
		}
		if *p.SystemEvent == "membership_ended" {
			return uitext.Inline(uitext.EntryEnded).String()
		}
	}
	return uitext.Inline(uitext.EntryOther).String()
}
