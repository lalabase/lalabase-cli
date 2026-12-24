package ui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/cache"
	"github.com/lalabase/lalabase-cli/internal/gateway"
	"github.com/lalabase/lalabase-cli/internal/queue"
	"github.com/lalabase/lalabase-cli/internal/transport"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
	"github.com/lalabase/lalabase-cli/internal/uitext"
)

// issue asks the gateway for one read under a ticket of its own, of the
// person's priority or as background work (a preview, its reload). Two
// reads of the same data in flight share one request in the queue; the
// result names the request (its flight), and the flights order the
// requests of one epoch.
func (a *app) issue(area gateway.Area, key cache.Key, p purpose, prio queue.Priority) tea.Cmd {
	if a.expired || a.scope == nil || a.deps.Gateway == nil {
		return nil
	}
	t := a.scope.Begin(area, key, prio)
	ctx, cancel := context.WithCancel(a.base)
	a.waiters[t.Waiter] = &waiter{ticket: t, cancel: cancel, purpose: p}
	return a.deps.Gateway.Read(ctx, t)
}

// pending reports a read of key still out for somebody who waits for it.
func (a *app) pending(key cache.Key) bool {
	for _, w := range a.waiters {
		if !w.canceled && w.ticket.Key == key {
			return true
		}
	}
	return false
}

// moveInbox moves the inbox selection on and cancels the waiters it leaves
// behind; they stay known until their canceled result arrives.
func (a *app) moveInbox() {
	if a.scope == nil {
		return
	}
	for _, id := range a.scope.Move(gateway.Inbox) {
		if w := a.waiters[id]; w != nil && !w.canceled {
			w.canceled = true
			w.cancel()
		}
		a.cancelDiskRead(id)
	}
}

// receive is the one way any result reaches the state: the waiter, the
// order of requests, the scope's acceptance (which files it), a 401. It
// returns the decision and whether the result is to be applied to the
// views; false means nothing of it is.
func (m *Model) receive(received gateway.Received) (cache.Decision, bool) {
	a := m.app
	r := received.Header()
	if a == nil || a.expired || a.scope == nil {
		return cache.Drop, false
	}
	w := a.waiters[r.Waiter]
	if w == nil {
		return cache.Drop, false
	}
	delete(a.waiters, r.Waiter)
	w.cancel()
	a.settleLoading()
	seq, key := uint64(r.Flight), r.Key
	removal := cache.Decide(r.Answer.Class, cache.Read) == cache.Remove
	if seq < a.newestFiled(key, removal) {
		// An older request than the newest filed for the key (for a
		// removal: for the resource): its answer is not filed over the
		// newer one. The waiter's ticket is used up. A read refused before
		// it was sent carries flight 0 and lands here too once the key was
		// filed: the model built a ticket the gateway does not read, which
		// no state of it does; nothing of that is shown.
		a.scope.Leave(r.Waiter)
		return cache.Drop, false
	}
	d, ok := a.scope.Receive(a.store, received, a.now())
	if ok && r.Answer.Class == transport.Unauthenticated {
		// Defence in depth: with a mailbox the 401 was observed on the
		// request and Update expired the session before this result
		// arrived; without one this is the path.
		m.expire()
		return d, false
	}
	if !ok {
		return cache.Drop, false
	}
	if d == cache.Replace || d == cache.Remove {
		a.filed[key] = max(a.filed[key], seq)
	}
	if d == cache.Remove {
		// Every accepted removal of a ticket takes its agent's title (C9b).
		a.titlesRemoved(key, seq)
	}
	if d == cache.KeepStale {
		a.diskReadsGoStale(key)
	}
	return d, true
}

// receiveInbox applies an inbox result: counters and view, for any
// consumer of the key.
func (m Model) receiveInbox(r gateway.InboxResult) (Model, tea.Cmd) {
	a := m.app
	d, ok := m.receive(r)
	if !ok {
		return m, nil
	}
	seq, key := uint64(r.Flight), r.Key
	switch d {
	case cache.Replace:
		a.applyCounters(seq, key, r.Page)
	case cache.Remove:
		a.forgetCounters(seq, key)
	}
	if key.Global {
		// Any consumer of a global page settles the counters step.
		a.countersResult(seq, d, r)
	}
	return m.inboxResult(key, r, d)
}

// settleLoading makes every view's loading state follow the waiters: a
// view loads while a read of its key is out for somebody, whatever became
// of the answer that just arrived.
func (a *app) settleLoading() {
	if v := a.active; v != nil {
		v.loading = a.pending(v.key)
	}
	if v := a.projects; v != nil {
		v.loading = a.pending(v.key)
	}
	if v := a.meetings; v != nil {
		v.loading = a.pending(v.key)
	}
	if d := a.meeting; d != nil {
		d.loading = a.pending(d.key)
	}
	if v := a.messages; v != nil {
		v.loading = a.pending(v.key)
	}
	if v := a.people; v != nil {
		v.loading = a.pending(v.key)
	}
	if d := a.person; d != nil {
		d.loading = a.pending(d.key)
	}
	if d := a.conversation; d != nil {
		a.settleConversation(d)
	}
	if v := a.tickets; v != nil {
		v.loading = a.pending(v.key)
		for _, g := range v.groups {
			g.loading = a.pending(g.key)
		}
	}
	if v := a.detail; v != nil {
		v.loading = a.pending(v.key)
		if e := v.expansion; e != nil {
			e.loading = a.pending(e.key)
		}
	}
}

// newestFiled is the newest request filed for the key or, for a removal,
// for any key of the key's resource: a removal takes the whole resource,
// and an older one must not take what a newer request brought.
func (a *app) newestFiled(key cache.Key, removal bool) uint64 {
	newest := a.filed[key]
	if !removal {
		return newest
	}
	res := key.Resource()
	for k, seq := range a.filed {
		if k.Resource() == res {
			newest = max(newest, seq)
		}
	}
	return newest
}

// inboxResult applies an accepted result to the active view when it is the
// view's key, whoever asked for it, and a removal when it is the view's
// resource: the server took every page of it. The order of requests was
// kept before (filed): what arrives here is the newest answer with data, or
// a failure, or a copy of the same answer, which applies the same thing
// again.
func (m Model) inboxResult(key cache.Key, r gateway.InboxResult, d cache.Decision) (Model, tea.Cmd) {
	a := m.app
	v := a.active
	if v == nil {
		return m, nil
	}
	sameResource := d == cache.Remove && v.key.Resource() == key.Resource()
	if v.key != key && !sameResource {
		return m, nil
	}
	switch d {
	case cache.Replace:
		v.rows, v.total, v.perPage = r.Page.Data, r.Page.Meta.Total, r.Page.Meta.PerPage
		v.fresh(a.now())
		v.reselect()
		if m.focus == view.Object && v.opened == "" && a.origin == nil {
			// Details whose row left close; a ticket opened from a row
			// stays, also when the row left (it was marked as read).
			m.focus = view.List
		}
		return m.correctPage()
	case cache.Remove:
		a.leaveLinkedTicket()
		v.rows, v.total = nil, 0
		v.selected, v.opened = "", ""
		v.removed()
		if m.focus == view.Object {
			m.focus = view.List
		}
	default:
		v.failed(d, r.Answer)
	}
	return m, nil
}

// correctPage reacts to a refresh that showed the current page beyond the
// last one: the resource's cached pages go (a root-initiated removal, so
// the scope is told explicitly), the view moves to the new last page and
// loads it once. A second shrink stops and offers R; a total of zero shows
// an empty page 1 without a request.
func (m Model) correctPage() (Model, tea.Cmd) {
	a := m.app
	v := a.active
	last := lastPage(v.total, v.perPage)
	if v.page <= last {
		return m, nil
	}
	a.store.Apply(v.key, cache.Remove, nil, a.now())
	a.scope.Invalidate(v.key)
	v.rows, v.selected, v.opened, v.offset = nil, "", "", 0
	if m.focus == view.Object && a.origin == nil {
		// Details go with their page; a ticket opened from a row stays
		// open (its row was marked as read, and the page shrank with it).
		m.focus = view.List
	}
	if v.total == 0 {
		v.page, v.key.Page = 1, 1
		a.remember()
		return m, nil
	}
	if v.corrected {
		v.err = uitext.Inline(uitext.ListShrank)
		return m, nil
	}
	v.corrected = true
	a.moveInbox()
	v.page, v.key.Page = last, last
	v.known, v.loading, v.fromBelow = false, true, true
	a.remember()
	return m, a.issue(gateway.Inbox, v.key, forInbox, queue.User)
}

// remember keeps the page and the selected row of the active inbox, for
// the return to it.
func (a *app) remember() {
	if v := a.active; v != nil {
		a.remembered[v.org] = position{page: v.page, selected: v.selected, order: v.order}
	}
}

// activate opens the inbox of org ("" for all): the remembered page and
// row, from the cache at once when it holds the page, then one reload.
func (m Model) activate(org string) (Model, tea.Cmd) {
	a := m.app
	if !a.canOpen(org, sectionInbox) {
		return m, nil
	}
	if a.active != nil && a.active.org == org {
		m.focus = view.List
		return m, nil
	}
	a.leaveTickets()
	a.leaveMessages()
	a.leavePeople()
	a.leaveLinkedTicket()
	a.forgetSettledMarks()
	a.remember()
	pos := a.remembered[org]
	page := 1
	if pos.page > 0 && a.pagingOn() {
		page = pos.page
	}
	a.moveInbox()
	name := ""
	if o := a.organisation(org); o != nil {
		name = o.Name
	}
	a.active = &inboxView{org: org, name: name, page: page, key: a.inboxKey(org, page), selected: pos.selected, order: pos.order}
	m.focus = view.List
	return m, a.load()
}

// load shows the cached page, if there is one that still reads, and starts
// exactly one reload of the person's priority. Without one in memory the
// disk is asked too (C1e); its answer, if it comes before the reload,
// shows as cached as well.
func (a *app) load() tea.Cmd {
	v := a.active
	if e, ok := a.cachedInbox(v); ok {
		v.fromCache(e)
	} else {
		a.diskRead(gateway.Inbox, v.key, forInbox)
	}
	v.loading = true
	return a.issue(gateway.Inbox, v.key, forInbox, queue.User)
}

// cachedInbox puts the memory entry of the view's key into the view, if
// there is one that still reads, and hands it back for the status. A
// cached page that does not read any more is forgotten.
func (a *app) cachedInbox(v *inboxView) (cache.Entry, bool) {
	e, ok := a.store.Get(v.key)
	if !ok {
		return cache.Entry{}, false
	}
	page, ans := api.DecodeNotifications(transport.Answer{Class: transport.Object, Payload: e.Payload, Status: 200, Sent: true})
	if !ans.OK() || gateway.CheckInboxPage(v.key, page) != nil {
		a.forget(v.key)
		return cache.Entry{}, false
	}
	v.rows, v.total, v.perPage = page.Data, page.Meta.Total, page.Meta.PerPage
	v.reselect()
	return e, true
}

// turnPage moves to the previous or next server page, when there is one
// and no load is pending.
func (m Model) turnPage(delta int) (Model, tea.Cmd) {
	a := m.app
	v := a.active
	if v == nil || !a.pagingOn() || v.loading {
		return m, nil
	}
	target := v.page + delta
	if target < 1 || (delta > 0 && (!v.known || target > lastPage(v.total, v.perPage))) {
		return m, nil
	}
	a.moveInbox()
	a.leaveLinkedTicket()
	v.page, v.key.Page = target, target
	v.rows, v.status = nil, status{}
	v.selected, v.opened, v.offset, v.detailOffset = "", "", 0, 0
	v.corrected, v.fromBelow = false, false
	a.remember()
	if m.focus == view.Object {
		m.focus = view.List
	}
	return m, a.load()
}

// refreshActive reloads the active page, unless a read of it is pending.
// An explicit refresh frees the page correction again.
func (a *app) refreshActive() tea.Cmd {
	v := a.active
	if v == nil {
		return nil
	}
	v.corrected = false
	v.loading = true
	if a.pending(v.key) {
		// A read of the key is out for somebody else (the counters, say):
		// the view waits for that one and issues nothing of its own.
		return nil
	}
	return a.issue(gateway.Inbox, v.key, forInbox, queue.User)
}

// anyFailed reports a startup step that failed: R retries those first.
func (a *app) anyFailed() bool {
	for _, s := range a.steps {
		if s.state == failed {
			return true
		}
	}
	return false
}

// refreshRead is one read R makes: run issues it, free says whether it
// would issue one now (a read already out for its key is not issued
// again, so R is not offered for it).
type refreshRead struct {
	free bool
	run  func() tea.Cmd
}

// refreshPlan is what R reads now, the one place that decides it: R runs
// every read of it (retryOrRefresh) and is offered while one of them is
// free (canRefresh). Which reads R makes is so decided once for both;
// each read's free stands beside its run, so the two that must agree are
// on one line.
//
// Before /me, /me again. In the agents' list, the titles whose read
// failed (C9b). Failed steps first, each alone (the tools after initialize
// come by themselves), with the page or the section in view, so R from a
// failed page reads the page, not only the counters. Healthy: the ticket
// opened from a notification, the active page, the conversation in the pane
// or the page of them, the section; from the
// chooser the directory, the counters (the messages' too, where the server has
// them) and the agents' failed titles.
func (m Model) refreshPlan() []refreshRead {
	a := m.app
	if a.expired {
		return nil
	}
	if a.steps[stepMe].state != ready {
		if a.steps[stepMe].state == failed {
			return []refreshRead{{true, func() tea.Cmd { return a.startStep(stepMe) }}}
		}
		return nil
	}
	titles := refreshRead{a.titlesFailed(), a.retryTitles}
	if m.focus == view.Agents {
		return []refreshRead{titles}
	}
	counters := refreshRead{!a.pending(a.inboxKey("", 1)), a.issueCounters}
	var messages []refreshRead
	if a.messagesOn() {
		messages = []refreshRead{{!a.pending(a.messagesKey("", 1)), a.issueMessageCounts}}
	}
	// The ticket opened from a notification takes R when the pane is
	// focused; the page takes it from the list, or from the details.
	linked := m.focus == view.Object && a.origin != nil
	var shown []refreshRead
	switch {
	case linked:
		shown = []refreshRead{{a.detail != nil && !a.pending(a.detail.key), m.refreshSection}}
	case m.focus != view.Navigation && a.active != nil:
		shown = []refreshRead{{!a.pending(a.active.key), a.refreshActive}}
	case m.focus == view.Object && a.conversation != nil:
		shown = []refreshRead{{a.canRefreshConversation(), a.refreshConversation}}
	case m.focus != view.Navigation && a.messages != nil:
		shown = []refreshRead{{!a.pending(a.messages.key), a.retryMessages}}
	case m.focus == view.Object && a.personSelected():
		shown = []refreshRead{{!a.pending(a.person.key), a.refreshPerson}}
	case m.focus != view.Navigation && a.people != nil:
		shown = []refreshRead{{!a.pending(a.people.key), a.refreshPeople}}
	}
	switch {
	case m.focus != view.Navigation && a.meetingsSection():
		shown = append(shown, refreshRead{m.canRefreshMeetings(), m.refreshMeetings})
	case m.focus != view.Navigation && a.projects != nil:
		shown = append(shown, refreshRead{m.canRefreshSection(), m.refreshSection})
	}
	if a.anyFailed() {
		var plan []refreshRead
		for i := stepInitialize; i < stepCounters; i++ {
			if a.steps[i].state == failed {
				plan = append(plan, refreshRead{true, func() tea.Cmd { return a.startStep(i) }})
			}
		}
		if a.steps[stepCounters].state == failed {
			plan = append(plan, counters)
		}
		if m.focus == view.Navigation {
			plan = append(append(plan, messages...), titles)
		}
		return append(plan, shown...)
	}
	if len(shown) > 0 {
		// Healthy, R reads one thing in view, the first of shown as it
		// is built above: the ticket of a notification, else the active
		// page, else the conversation, else the messages, else the section.
		return shown[:1]
	}
	var plan []refreshRead
	if a.steps[stepOrganisations].state == ready {
		plan = append(plan, refreshRead{true, func() tea.Cmd { return a.startStep(stepOrganisations) }})
	}
	if a.steps[stepCounters].state == ready {
		plan = append(plan, counters)
	}
	return append(append(plan, messages...), titles)
}

// retryOrRefresh is R: every read of the plan; one already out is not
// issued again.
func (m Model) retryOrRefresh() (Model, tea.Cmd) {
	var cmds []tea.Cmd
	for _, r := range m.refreshPlan() {
		cmds = append(cmds, r.run())
	}
	return m, tea.Batch(cmds...)
}

// canRefresh says whether R would read anything now.
func (m Model) canRefresh() bool {
	for _, r := range m.refreshPlan() {
		if r.free {
			return true
		}
	}
	return false
}
