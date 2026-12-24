package ui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/cache"
	"github.com/lalabase/lalabase-cli/internal/gateway"
	"github.com/lalabase/lalabase-cli/internal/present"
	"github.com/lalabase/lalabase-cli/internal/queue"
	"github.com/lalabase/lalabase-cli/internal/transport"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
	"github.com/lalabase/lalabase-cli/internal/uitext"
)

// The conversation in the object pane (N2a): read after the pause for the row
// the cursor rests on (N8, the end of this file), and when Enter or the arrow
// brings the focus to it, two reads (what it is, its newest posts). Messages
// stand oldest first and the pane opens at its end, at the newest.
// Like the list it stays in memory alone, and the disk is never asked.
//
// From there the posts add up (N2b): page up at the top reads the page before
// the first one held, R what came after the last one. The pane never holds a
// gap: a page that does not join is not joined.
//
// It stays in the pane while the focus is there, whatever a new list brings:
// somebody writes elsewhere, the rows move, and the text a person reads must
// not change into another conversation's.

// conversationDetail is the conversation in the pane. Its two parts are read
// and fail apart.
type conversationDetail struct {
	id string
	// fromInbox: it was opened from its inbox row, where Esc goes back to while
	// the pane keeps the focus (conversation_doors.go).
	fromInbox bool
	head      conversationHead
	// posts are every post held, the oldest first; key reads the newest page.
	posts conversationPosts
	// older is the read of the posts before the first one held.
	older status
	// gen counts the changes of the posts shown: they are wrapped again.
	gen uint64
	// atEnd: the pane keeps its last line in sight, until the person scrolls
	// away from it to offset. below: posts came under what is in sight then.
	atEnd, below bool
	offset       int
	// file is the file Tab marked (conversation_files.go), markLeft that the
	// person scrolled it out of sight.
	file     talkFile
	markLeft bool
	wrap     conversationWrap
	// wraps counts the wraps of the text, for the tests of the cache.
	wraps int
}

// asOf, of either part, is the time of the last entry that part is known to
// follow: the one the list's row named when it was asked for, or a later one its
// answer brought (heard). A row that names a later one has news the pane lacks.
type (
	conversationHead struct {
		status
		key  cache.Key
		asOf string
		// record is the row's facts until the head was read, with no project.
		record api.Conversation
		// readTo and unread are the record's as the person's last look read
		// it: what the line "n new" stands on. A read mark moves the
		// record's, not these, nor does ownRead, the read a write asked for.
		readTo, unread int
		ownRead        bool
		// disputed: it was asked for because the list said otherwise, and no
		// list since agreed with it.
		disputed bool
	}
	conversationPosts struct {
		status
		key  cache.Key
		asOf string
		page api.ConversationPosts
	}
)

// take puts a head that was read into the pane. A read a write asked for leaves
// the line "n new" as the person's last look read it.
func (h *conversationHead) take(record api.Conversation) {
	h.record = record
	if !h.ownRead {
		h.readTo, h.unread = record.ReadPosition, record.Unread
	}
}

// conversationWrap is the pane's text wrapped once, and what it was wrapped
// from and at. posts are the positions of the posts and the line each starts
// at, files the files that can be opened and theirs.
type conversationWrap struct {
	key    conversationWrapKey
	lines  []string
	styles []present.LineStyle
	posts  []postLine
	files  []talkFilePlace
}

type conversationWrapKey struct {
	width  int
	method ansi.Method
	gen    uint64
	// head is the text above the posts; the line "n new" stands above the
	// post newAt, -1 for none.
	head          string
	newAt, unread int
	file          talkFile
}

type postLine struct{ position, line int }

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

// olderKey is the read of the posts before the first one held, newerKey that
// of the posts after the last one; without a post both are the newest page's.
func (d *conversationDetail) olderKey() cache.Key {
	k := d.posts.key
	if posts := d.posts.page.Data; len(posts) > 0 {
		k.PostsBefore = posts[0].Position
	}
	return k
}

func (d *conversationDetail) newerKey() cache.Key {
	k := d.posts.key
	if posts := d.posts.page.Data; len(posts) > 0 {
		k.PostsAfter, k.PostsPerPage = posts[len(posts)-1].Position, gateway.ConversationNewerSize
	}
	return k
}

// olderPosts: the server has posts before the first one held.
func (d *conversationDetail) olderPosts() bool {
	return d.posts.page.Meta.Older != nil && *d.posts.page.Meta.Older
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
	m.focus, d.atEnd, d.below, d.file = view.Object, true, false, talkFile{}
	a.markAgain()
	return m, a.readConversation(d, queue.User, func(s status) bool { return !s.holds() })
}

// conversationSelectionChanged follows what may have changed the selection or
// the focus: the conversation goes when the focus left for elsewhere and its row
// is not the selected one, and the selected one's preview is due after the
// pause; a pane that has the focus and holds none reads the selected row's. One
// it holds is read again when its row has news, else that is Enter's and R's.
func (m Model) conversationSelectionChanged() tea.Cmd {
	a := m.app
	d := a.conversation
	if m.inConversation() && m.focus != view.Object {
		// The focus comes back to the pane (closeAgents).
		return nil
	}
	if m.focus != view.Object {
		if d != nil {
			d.fromInbox = false
			if d.id != a.messages.selected {
				a.dropConversation()
			}
		}
		return m.scheduleConversationPreview()
	}
	if d == nil {
		d = a.selectedConversation()
	}
	if d == nil {
		return nil
	}
	return a.readConversation(d, queue.User, never)
}

// selectedConversation makes the pane hold the selected row's conversation:
// the one there, or a new one with what the memory keeps of it. Until its head
// was read it is what the row says, so it follows the row. nil without a row, or
// without the feature.
func (a *app) selectedConversation() *conversationDetail {
	v := a.messages
	i := v.index(v.selected)
	if i < 0 || !a.conversationOn() {
		return nil
	}
	d := a.holdConversation(v.rows[i].ConversationHead)
	if !d.head.known {
		d.head.record.ConversationHead = v.rows[i].ConversationHead
	}
	return d
}

// holdConversation makes the pane hold the conversation that head names, which
// is what the client knows of it until it was read.
func (a *app) holdConversation(head api.ConversationHead) *conversationDetail {
	if d := a.conversation; d != nil && d.id == head.ID {
		return d
	}
	a.dropConversation()
	org := head.Organisation.ID
	d := &conversationDetail{id: head.ID, atEnd: true}
	d.head.record.ConversationHead = head
	d.head.key, d.posts.key = a.conversationKey(org, d.id), a.conversationPostsKey(org, d.id)
	if e, ok := a.store.Get(d.head.key); ok {
		if record, ans := api.DecodeConversationREST(transport.Answer{Class: transport.Object, Payload: e.Payload, Status: 200, Sent: true}); ans.OK() && gateway.CheckConversation(d.head.key, record) == nil {
			d.head.take(record)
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

// readConversation reads both parts of the conversation, each when its row has
// news or again says so, unless a read of it is out. That one may be older than
// the news, which then stay for the next look. A preview's read that is out
// becomes the person's: they join it, so its budget holds nothing they opened. A
// preview reads the posts, and the head where it says more than the row
// (previewsHead).
func (a *app) readConversation(d *conversationDetail, prio queue.Priority, again func(status) bool) tea.Cmd {
	cmds := []tea.Cmd{a.readHead(d, prio, again)}
	if a.wanted(d, prio, again(d.posts.status), &d.posts.asOf, d.posts.key, d.newerKey()) {
		cmds = append(cmds, a.readPosts(d, prio))
	}
	return tea.Batch(cmds...)
}

func (a *app) readHead(d *conversationDetail, prio queue.Priority, again func(status) bool) tea.Cmd {
	if prio == queue.Preview && !a.previewsHead(d) || !a.wanted(d, prio, again(d.head.status), &d.head.asOf, d.head.key) {
		return nil
	}
	d.head.loading, d.head.ownRead = true, false
	return a.issue(gateway.Conversation, d.head.key, forConversation, prio)
}

// wanted: the part that follows asOf and is read under keys is to be read now,
// and follows the last entry told of from then on.
func (a *app) wanted(d *conversationDetail, prio queue.Priority, again bool, asOf *string, keys ...cache.Key) bool {
	if slices.ContainsFunc(keys, a.pending) {
		return prio == queue.User && !slices.ContainsFunc(keys, a.personWaits)
	}
	if at := a.lastTold(d); later(at, *asOf) {
		*asOf = at
		return true
	}
	return again
}

// never reads for the news of the row alone.
func never(status) bool { return false }

// lastTold is the time of the last entry that the conversation's row or its head
// names, "" for none, which is later than nothing.
func (a *app) lastTold(d *conversationDetail) string {
	at := d.head.record.LastPostAt
	if i := a.messages.index(d.id); i >= 0 && later(a.messages.rows[i].LastPostAt, at) {
		at = a.messages.rows[i].LastPostAt
	}
	return at
}

// previewsHead: a preview reads what the conversation is too. Its read position
// says where the unread messages begin: those the row counts, or those the posts
// brought after the row was read. And once it was asked for, the pane holds it or
// its failure, which must not grow old beside the posts.
func (a *app) previewsHead(d *conversationDetail) bool {
	i := a.messages.index(d.id)
	return d.head.known || d.head.err.String() != "" || i >= 0 && (a.messages.rows[i].Unread > 0 || later(d.posts.asOf, a.messages.rows[i].LastPostAt))
}

// readPosts reads what came after the posts held. What the server gave in this
// look is added to; a page the memory kept, or none, is read whole.
func (a *app) readPosts(d *conversationDetail, prio queue.Priority) tea.Cmd {
	k := d.posts.key
	if d.posts.holdsServerData() {
		k = d.newerKey()
	}
	d.posts.loading = true
	return a.issue(gateway.Conversation, k, forConversation, prio)
}

// later: the server's time a is after b. "" is none yet: every other is later
// than it, and it is later than none. What is no time comes before every time,
// among its like by its letters: no two can each be later than the other, or two
// parts would be read for each other for ever.
func later(a, b string) bool {
	at, bad := time.Parse(time.RFC3339, a)
	before, none := time.Parse(time.RFC3339, b)
	switch {
	case bad == nil && none == nil:
		return at.After(before)
	case bad != nil && none != nil:
		return a > b
	}
	return bad == nil
}

// heard follows a part that landed: the head names the time of the last entry,
// and the last post held is one. A list that names the same entry later is no
// news. A part from the memory, or a head that is its row's facts, was not read
// in this look and follows nothing.
func (d *conversationDetail) heard() {
	if at := d.head.record.LastPostAt; d.head.holdsServerData() && later(at, d.head.asOf) {
		d.head.asOf = at
	}
	if posts := d.posts.page.Data; d.posts.holdsServerData() && len(posts) > 0 {
		if at := posts[len(posts)-1].CreatedAt; later(at, d.posts.asOf) {
			d.posts.asOf = at
		}
	}
}

// postsOut: the newest page or what came after it is being read.
func (a *app) postsOut(d *conversationDetail) bool {
	return a.pending(d.posts.key) || a.pending(d.newerKey())
}

// settleConversation makes the loading states follow the waiters.
func (a *app) settleConversation(d *conversationDetail) {
	d.head.loading, d.posts.loading = a.pending(d.head.key), a.postsOut(d)
	d.older.loading = a.pending(d.olderKey())
}

// readOlder is page up at the top of the text.
func (a *app) readOlder(d *conversationDetail) tea.Cmd {
	k := d.olderKey()
	if !d.olderPosts() || a.pending(k) {
		return nil
	}
	d.older = status{loading: true}
	return a.issue(gateway.Conversation, k, forConversation, queue.User)
}

// refreshConversation is R on the conversation.
func (a *app) refreshConversation() tea.Cmd {
	a.markAgain()
	return a.readConversation(a.conversation, queue.User, func(status) bool { return true })
}

// canRefreshConversation: R would read one of its parts now.
func (a *app) canRefreshConversation() bool {
	d := a.conversation
	return !a.pending(d.head.key) || !a.postsOut(d)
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
// a page of its posts, each through the one way any result takes. The list
// stays as it is: only the pane says what was refused. The unread number at the
// row follows the head, which was asked for later than the list. Read elsewhere
// meanwhile, the conversation counts no more: the counts are read again. One
// that counts now is about to be marked, and the mark reads them; where nothing
// is marked (a preview's never is) they are read here too. A head that names a
// later entry than the posts follow has them read on.
func (m Model) receiveConversation(r gateway.ConversationResult) (Model, tea.Cmd) {
	a := m.app
	dec, ok := m.receive(r)
	if d := a.conversation; ok && d != nil && d.head.key == r.Key {
		switch dec {
		case cache.Replace:
			d.head.take(r.Conversation)
			d.head.fresh(a.now())
			d.heard()
			a.overtakeMarks(r.Key.Organisation, d.id)
			on := m.readTold(d)
			if v := a.messages; v != nil {
				if i := v.index(d.id); i >= 0 {
					counted := v.rows[i].Unread > 0
					v.rows[i].Unread = r.Conversation.Unread
					if counts := r.Conversation.Unread > 0; counts != counted && (counted || m.focus != view.Object || !a.readMarkAllowed()) {
						return m, tea.Batch(on, a.issueMessageCounts())
					}
				}
			}
			return m, on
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
	d := a.conversation
	if !ok || d == nil || r.Key.Resource() != d.posts.key.Resource() {
		return m, nil
	}
	if dec == cache.Remove {
		a.conversationGone()
		return m, nil
	}
	s := &d.posts.status
	switch r.Key {
	case d.posts.key, d.newerKey():
	case d.olderKey():
		s = &d.older
	default:
		// It answers for a pane that begins or ends elsewhere by now.
		return m, nil
	}
	if dec != cache.Replace {
		s.failed(dec, r.Answer)
		return m, nil
	}
	s.fresh(a.now())
	if s == &d.posts.status && !r.Posts.Meta.Newer {
		a.readBack(d.id)
	}
	held := d.posts.page
	d.atEnd = d.atEnd || m.endInSight() // a larger terminal shows it unasked
	switch r.Key {
	case d.posts.key:
		d.show(overHeld(held, r.Posts))
	case d.newerKey():
		if len(r.Posts.Data) == 0 {
			break
		}
		held.Data = slices.Concat(held.Data, r.Posts.Data)
		d.show(held)
		if r.Posts.Meta.Newer {
			return m, a.readPosts(d, m.conversationPriority())
		}
	default:
		held.Data, held.Meta.Older = slices.Concat(r.Posts.Data, held.Data), r.Posts.Meta.Older
		d.show(held)
	}
	on := m.readTold(d)
	if m.conversationPreviewable() {
		// The posts may tell more than the row did.
		on = tea.Batch(on, a.readHead(d, queue.Preview, never))
	}
	return m, on
}

// readTold reads the posts on when the head names a later entry than they follow,
// whichever of the two landed last.
func (m Model) readTold(d *conversationDetail) tea.Cmd {
	if !later(d.head.record.LastPostAt, d.posts.asOf) {
		return nil
	}
	return m.readOn(d)
}

// readOn reads what came after the posts the pane holds, for the client has
// learned that there is more, unless a read of them is out. While the pane is not
// in sight that waits for the next look. Whatever it brings, the posts follow the
// last entry told of from then on.
func (m Model) readOn(d *conversationDetail) tea.Cmd {
	a := m.app
	if !d.posts.holds() || a.postsOut(d) {
		return nil
	}
	if !m.inConversation() && !m.conversationPreviewable() {
		d.posts.asOf = ""
		return nil
	}
	if at := a.lastTold(d); later(at, d.posts.asOf) {
		d.posts.asOf = at
	}
	return a.readPosts(d, m.conversationPriority())
}

// inConversation: the pane has the focus, or gets it back from the agents.
func (m Model) inConversation() bool {
	return m.focus == view.Object || m.focus == view.Agents && m.agentsFrom == view.Object
}

func (m Model) conversationPriority() queue.Priority {
	if m.inConversation() {
		return queue.User
	}
	return queue.Preview
}

// endInSight: the object pane shows the last line of its text.
func (m Model) endInSight() bool {
	_, end := m.linesInSight()
	return end >= view.Extent(m.objectColumn(), m.geometry(), view.Object, m.widthMethod)
}

// show puts the posts into the pane. Who is not at its end is told of posts
// that came below; where nothing is left of what was read, the pane opens anew
// at its end.
func (d *conversationDetail) show(page api.ConversationPosts) {
	last := func(posts []api.ConversationPost) int {
		if len(posts) == 0 {
			return 0
		}
		return posts[len(posts)-1].Position
	}
	held := last(d.posts.page.Data)
	d.atEnd = d.atEnd || len(page.Data) > 0 && page.Data[0].Position > held
	d.below = !d.atEnd && (d.below || last(page.Data) > held)
	d.posts.page = page
	d.gen++
	d.heard()
}

// join puts the person's own message behind the posts held, unless somebody
// else's may lie between. Who had the end in sight goes on to it, and a file
// marked further up is marked no more. The head knows of it either way, so a
// list that names it is no news.
func (d *conversationDetail) join(post api.ConversationPost) bool {
	d.atEnd = !d.below
	if d.atEnd {
		d.file = talkFile{}
	}
	if head := &d.head.record; post.Position > head.LastPostPosition {
		head.LastPostAt, head.LastPostPosition = post.CreatedAt, post.Position
		d.heard()
	}
	page := d.posts.page
	n := len(page.Data)
	if !d.posts.holdsServerData() || n == 0 || page.Data[n-1].Position+1 != post.Position {
		return false
	}
	page.Data = append(page.Data, post)
	d.show(page)
	return true
}

// overHeld is the newest page over the posts held: the older ones stay where
// the page takes them up again, and go where posts may lie between.
func overHeld(held, page api.ConversationPosts) api.ConversationPosts {
	if len(held.Data) == 0 || len(page.Data) == 0 || page.Data[0].Position > held.Data[len(held.Data)-1].Position {
		return page
	}
	n := slices.IndexFunc(held.Data, func(p api.ConversationPost) bool { return p.Position >= page.Data[0].Position })
	page.Data, page.Meta.Older = slices.Concat(held.Data[:n], page.Data), held.Meta.Older
	return page
}

// conversationGone: the server answered one part as not found, which is its
// answer for a conversation the person no longer reads. Both parts leave the
// pane and the memory, and the read of the other one is canceled. The head
// goes back to the row's facts, as before its first read: what the list says
// stands, and a read that brings the posts again names them.
func (a *app) conversationGone() {
	d := a.conversation
	a.cancelArea(gateway.Conversation)
	// Every page of the posts goes, not the newest alone.
	a.store.Apply(d.head.key, cache.Remove, nil, a.now())
	a.store.Apply(d.posts.key, cache.Remove, nil, a.now())
	head := d.head.record.ConversationHead
	if v := a.messages; v != nil {
		if i := v.index(d.id); i >= 0 {
			head = v.rows[i].ConversationHead
		}
	}
	d.head.record, d.posts.page = api.Conversation{ConversationHead: head}, api.ConversationPosts{}
	d.head.removed()
	d.posts.removed()
	d.head.loading, d.posts.loading, d.older = false, false, status{}
	d.wrap = conversationWrap{}
	d.gen++
}

// --- the view ----------------------------------------------------------------

// shownConversation is the conversation the pane draws, nil when it shows what
// the row says: without one, and before its posts came. Beside a list on another
// row there is none (conversationSelectionChanged).
func (m Model) shownConversation() *conversationDetail {
	if d := m.app.conversation; d != nil && d.posts.known {
		return d
	}
	return nil
}

// conversationColumn is the object pane in the messages section: the
// conversation once its posts are there, under its name; before that what its
// row says, in the same place.
func (m Model) conversationColumn() present.Column {
	a := m.app
	d := m.shownConversation()
	if d == nil {
		d = a.conversation
		if d == nil {
			return m.conversationRowColumn(a.messages.selected)
		}
		c := m.conversationRowColumn(d.id)
		c.Foot = m.composerFoot()
		c.Notice = d.notice(m.standing(d))
		if a.messages.index(d.id) < 0 {
			c.Text = present.Body{} // the notice says it all
		}
		return c
	}
	head := d.head.record
	c := present.Column{Title: present.NewInline(a.conversationName(head.ConversationHead)), Cursor: -1, Notice: d.notice(m.standing(d)), Foot: m.composerFoot()}
	g, meta := m.objectLayout()
	if meta {
		c.Meta = a.conversationBar(head)
		if !m.composing() {
			// The keys beside a field are too long for the bar; the help has them.
			c.Meta = append(c.Meta, m.actionsMeta(slices.Concat(m.pageBinding(), m.refreshBinding()))...)
		}
	}
	older := uitext.OlderKey
	if m.fieldPlace() != nil {
		older = uitext.OlderCtrlKey
	}
	c.Wrapped, c.Styles = a.conversationLines(d, head, c, view.TextWidth(c, g, view.Object), meta, older, m.widthMethod)
	c.Offset = d.offset
	if d.atEnd {
		c.Offset = len(c.Wrapped) // the view keeps the last line at the bottom
	}
	return c
}

// standing is what the pane says of the conversation while its reads say
// nothing: what became of the read mark, else, where the field would stand, that
// it takes no message.
func (m Model) standing(d *conversationDetail) present.Inline {
	if mark := m.app.markNotice(d); mark.String() != "" || m.focus != view.Object {
		return mark
	}
	return m.app.noReply(d)
}

// notice says what the reads of the two parts brought: an error first, the
// posts' before the head's, then what the posts are, then the head, then that
// there is more below, then standing.
func (d *conversationDetail) notice(standing present.Inline) present.Inline {
	posts, head := d.posts.notice(uitext.NoMessages, len(d.posts.page.Data) == 0), d.head.notice(uitext.NoItem, false)
	switch {
	case d.posts.err.String() != "":
		return posts
	case d.head.err.String() != "" || posts.String() == "" && head.String() != "":
		return head
	case posts.String() == "" && d.below:
		return uitext.Inline(uitext.NewBelow)
	case posts.String() == "":
		return standing
	}
	return posts
}

// firstNew is the post the line "n new" stands above: the first one held
// behind the read position that somebody else wrote, -1 for none. The number
// is the server's, and it says whether there is one: the person's own messages
// and the system's entries behind the position are not new.
func (a *app) firstNew(d *conversationDetail) int {
	if !d.head.known || d.head.unread == 0 {
		return -1
	}
	return slices.IndexFunc(d.posts.page.Data, func(p api.ConversationPost) bool {
		return p.Position > d.head.readTo && a.fromOthers(p)
	})
}

// fromOthers: the post is a message somebody else wrote, what can be new.
func (a *app) fromOthers(p api.ConversationPost) bool {
	return p.Kind != api.PostSystem && !a.ownPost(p)
}

func (a *app) ownPost(p api.ConversationPost) bool {
	return p.Author != nil && p.Author.ID == a.ownID()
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
// when what it was wrapped from is the same, else wrapped once more, and then
// the post at the top of the pane stays there. The text above the posts is
// small and built for every frame.
func (a *app) conversationLines(d *conversationDetail, r api.Conversation, c present.Column, width int, meta bool, older uitext.ID, method ansi.Method) ([]string, []present.LineStyle) {
	t := a.conversationTop(r, meta)
	d.addOlder(&t, older)
	key := conversationWrapKey{width: width, method: method, gen: d.gen, head: strings.Join(t.lines, "\n"), newAt: a.firstNew(d), unread: d.head.unread, file: d.file}
	if d.wrap.lines == nil || d.wrap.key != key {
		posts, files := a.addTalk(&t, d.posts.page.Data, key.newAt, key.unread, d.file)
		c.Text, c.Styles = present.NewBody(strings.Join(t.lines, "\n")), t.styles
		lines, styles, origins := view.Wrap(c, width, method)
		w := conversationWrap{key: key, lines: lines, styles: styles}
		for line, o := range origins {
			if n := len(w.posts); n < len(posts) && o.Line == posts[n].line {
				w.posts = append(w.posts, postLine{posts[n].position, line})
			}
			if n := len(w.files); n < len(files) && o.Line == files[n].line {
				w.files = append(w.files, talkFilePlace{files[n].talkFile, line})
			}
		}
		d.offset = w.place(d.wrap, d.offset)
		d.wrap = w
		d.wraps++
	}
	return d.wrap.lines, d.wrap.styles
}

// conversationTop is the text above the posts: the name, and without a bar the
// facts under it.
func (a *app) conversationTop(r api.Conversation, meta bool) ticketLines {
	t := ticketLines{file: -1}
	t.addLead(a.conversationName(r.ConversationHead), present.Strong, "", present.Strong)
	if !meta {
		facts := textOr(r.Organisation.Name, uitext.UnnamedOrganisation)
		if r.Project != nil {
			facts += " · " + textOr(r.Project.Name, uitext.UnnamedProject)
		}
		t.add(present.LineStyle{RestStyle: present.Faint}, facts, strings.Join(a.peopleOf(r.ConversationHead), ", "))
	}
	t.add(plainLine, "")
	return t
}

// place is the line of w that shows what line offset of the wrap before
// showed: as far into the same post, or as far above the first one when the
// line stood in the text over them. That text itself stays in sight while the
// first post is the same.
func (w conversationWrap) place(before conversationWrap, offset int) int {
	if len(before.posts) == 0 || len(w.posts) == 0 {
		return offset
	}
	i := len(before.posts) - 1
	for i >= 0 && before.posts[i].line > offset {
		i--
	}
	if i < 0 {
		if w.posts[0].position == before.posts[0].position {
			return offset
		}
		i = 0
	}
	j := slices.IndexFunc(w.posts, func(p postLine) bool { return p.position == before.posts[i].position })
	if j < 0 {
		return offset
	}
	end := len(w.lines)
	if j+1 < len(w.posts) {
		end = w.posts[j+1].line
	}
	return min(end-1, w.posts[j].line+offset-before.posts[i].line)
}

// addOlder says that there are posts before the first one held and which key
// reads them, and how the read of them stands.
func (d *conversationDetail) addOlder(t *ticketLines, key uitext.ID) {
	if !d.olderPosts() {
		return
	}
	line := uitext.OlderMessages
	switch {
	case d.older.loading:
		line = uitext.OlderLoading
	case d.older.stale:
		line = uitext.OlderFailed
	case d.older.err.String() != "":
		t.add(present.LineStyle{RestStyle: present.Faint}, d.older.err.String())
	}
	says := uitext.Inline(line)
	if line != uitext.OlderLoading {
		says = uitext.Fill(line, uitext.Inline(key).String())
	}
	t.add(present.LineStyle{RestStyle: present.Faint}, says.String(), "")
}

// addTalk appends the posts, oldest first: a message as a ticket's comment
// (who wrote it, the time, its text and its files), a system entry as one
// faint line. Above the post newAt a rule says how many are new, and from there
// on each message of somebody else says so itself: the rule may be out of sight.
// It returns the line each post starts at and those of the files that can be
// opened, marked the one with the mark. Every text is foreign and cleaned here.
func (a *app) addTalk(t *ticketLines, posts []api.ConversationPost, newAt, unread int, marked talkFile) (starts []postLine, files []talkFilePlace) {
	for i, p := range posts {
		if i > 0 {
			t.add(plainLine, "")
		}
		if i == newAt {
			t.addLead(uitext.Fill(uitext.NewMessages, unread).String(), present.New, "", present.New)
			t.styles[len(t.styles)-1].Rule = true
			t.add(plainLine, "")
		}
		line := len(t.lines)
		starts = append(starts, postLine{p.Position, line})
		files = append(files, a.addPost(t, p, marked)...)
		if newAt >= 0 && i >= newAt && a.fromOthers(p) {
			t.markNew(line)
		}
	}
	return starts, files
}

// markNew ends the line, who wrote a message and when, in the word that it is
// new.
func (t *ticketLines) markNew(line int) {
	from := len(t.lines[line])
	t.lines[line] += " · " + uitext.Inline(uitext.NewMessage).String()
	t.styles[line].Spans = append(t.styles[line].Spans, present.Span{From: from + len(" · "), To: len(t.lines[line]), Style: present.New})
}

func (a *app) addPost(t *ticketLines, p api.ConversationPost, marked talkFile) (files []talkFilePlace) {
	if p.Kind == api.PostSystem {
		t.addLead("", present.Faint, systemEntry(p)+" · "+a.when(p.CreatedAt), present.Faint)
		return nil
	}
	author, tone := personOf(p.Author), present.Author
	if a.ownPost(p) {
		author, tone = author+" "+uitext.Inline(uitext.You).String(), present.Own
	}
	t.addLead(author, tone, "  "+a.when(p.CreatedAt), present.Faint)
	words := p.Text != nil && strings.TrimSpace(present.NewBody(*p.Text).String()) != ""
	if words {
		t.add(bodyLine, *p.Text)
	}
	stops, selected := selectable(p.Files), ""
	if p.ID == marked.post {
		selected = marked.id
	}
	for _, f := range p.Files {
		if n := len(files); n < len(stops) && f.ID != nil && *f.ID == *stops[n].ID {
			files = append(files, talkFilePlace{talkFile{p.ID, *f.ID}, len(t.lines)})
		}
		name, rest := fileLine(f)
		t.addFile(f, name, rest, selected)
	}
	switch n := p.WithdrawnFiles; {
	case n == 1:
		t.add(noteLine, uitext.Inline(uitext.FileTakenBack).String())
	case n > 1:
		t.add(noteLine, uitext.Fill(uitext.FilesTakenBack, n).String())
	case !words && len(p.Files) == 0:
		t.add(noteLine, uitext.Inline(uitext.NoText).String())
	}
	return files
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

// --- the preview -------------------------------------------------------------

// The preview (N8) is the conversation itself for the row the cursor rests on,
// under the rules of a ticket's: from the memory at once, read after the pause,
// within the previews' budget. It marks nothing as read (conversation_read.go):
// that is the focus's.

// scheduleConversationPreview shows what the memory keeps of the selected row's
// conversation and starts the timer of its read, where one is due.
func (m Model) scheduleConversationPreview() tea.Cmd {
	a := m.app
	if !m.conversationPreviewable() {
		return nil
	}
	d := a.selectedConversation()
	told := a.lastTold(d)
	if due := later(told, d.posts.asOf) || a.previewsHead(d) && later(told, d.head.asOf); !due {
		return nil
	}
	return a.startPreviewTimer()
}

// conversationPreviewable: the state in which a conversation's preview may be
// read. With the focus on the pane the read is the person's, and the agents have
// the pane for their tickets.
func (m Model) conversationPreviewable() bool {
	a := m.app
	v := a.messages
	return v != nil && !a.expired && m.mode == Navigate && m.focus != view.Object && m.focus != view.Agents &&
		v.index(v.selected) >= 0 && a.conversationOn() && m.objectVisible()
}

// conversationDue is the wake-up of a current preview timer in the messages
// section. A part that failed is not read again by it: R asks (retryMessages),
// or Enter.
func (m Model) conversationDue() (Model, tea.Cmd) {
	a := m.app
	if !m.conversationPreviewable() {
		return m, nil
	}
	return m, a.readConversation(a.selectedConversation(), queue.Preview, never)
}

// listedAgain follows a list that landed beside the conversation: another number
// of unread messages or another title than its head has is news of the head, as
// when it was read or renamed elsewhere, which adds no entry. It is asked for
// once, until the two agree or the person presses R: a server whose list and head
// never do is not asked for ever. In the pane that has the focus what is new stays marked while the
// person reads it.
func (m Model) listedAgain() {
	a := m.app
	d := a.conversation
	if d == nil || m.inConversation() {
		return
	}
	i := a.messages.index(d.id)
	if i < 0 {
		return
	}
	disputed := !sameHead(a.messages.rows[i].ConversationHead, d.head.record.ConversationHead)
	if disputed && !d.head.disputed {
		d.head.asOf = ""
	}
	d.head.disputed = disputed
}

// sameHead: the list and the head say the same of what changes without an entry.
func sameHead(row, head api.ConversationHead) bool {
	return row.Unread == head.Unread && titleOf(row) == titleOf(head)
}

// retryPreview makes a part of the conversation beside the list that failed due
// again, and the head once more where the list R reads says otherwise: that list
// brings the preview.
func (a *app) retryPreview() {
	if d := a.conversation; d != nil {
		d.head.disputed = false
		if !d.head.holds() {
			d.head.asOf = ""
		}
		if !d.posts.holds() {
			d.posts.asOf = ""
		}
	}
}
