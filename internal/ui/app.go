package ui

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/cache"
	"github.com/lalabase/lalabase-cli/internal/features"
	"github.com/lalabase/lalabase-cli/internal/gateway"
	"github.com/lalabase/lalabase-cli/internal/present"
	"github.com/lalabase/lalabase-cli/internal/transport"
)

// stepIndex names the five reads of the start. The first four are the
// gateway's startup steps, in its order; the counters are an inbox read
// through the gateway's scope.
type stepIndex uint8

const (
	stepMe stepIndex = iota
	stepInitialize
	stepTools
	stepOrganisations
	stepCounters
	stepCount
)

type stepState uint8

const (
	blocked stepState = iota
	loading
	ready
	failed
	unsupported
)

// stage is one read of the start: its state, the attempt it waits for, how
// to cancel it, and what went wrong.
type stage struct {
	state   stepState
	attempt uint64
	cancel  context.CancelFunc
	err     present.Inline
}

// count is one unread counter: unknown until observed, and stamped with the
// request that observed it, so a newer request's observation wins whatever
// order the answers arrive in.
type count struct {
	known bool
	value int
	seq   uint64
}

// setNewer files c for id unless a newer request's observation is there.
func setNewer(counts map[string]count, id string, c count) {
	if c.seq > counts[id].seq {
		counts[id] = c
	}
}

// purpose says what a waiter's result is for.
type purpose uint8

const (
	forCounters purpose = iota
	forInbox
	forProjects
	forTickets
	forDetail
	forExpansion
	// forTitle: the title of an agent's ticket (C9b).
	forTitle
	// forTime: the time the person booked on the ticket in the pane (S6).
	forTime
	// forGroup: a page of one status of the ticket list (C11).
	forGroup
	// forMeetings: a page of a project's meetings (K7a).
	forMeetings
	// forMeeting: the meeting in the object pane (K7b).
	forMeeting
	// forFindPage: a page of comments the find in the ticket reads (F2).
	forFindPage
	// forMessages: a page of the person's conversations (N1).
	forMessages
	// forPeople: a page of the people of all organisations (P1).
	forPeople
	// forPerson: the person in the object pane (P2).
	forPerson
	// forMeetingTotal: how many meetings an organisation has (K7e).
	forMeetingTotal
	// forConversation: the conversation in the object pane (N2).
	forConversation
)

// waiter is one consumer of a read in flight: its ticket, how to cancel it,
// and what it was issued for. The queue shares the request between the
// waiters of one key; the model does not need to.
type waiter struct {
	ticket   gateway.Ticket
	cancel   context.CancelFunc
	canceled bool
	purpose  purpose
}

// section is what an organisation's entry of the chooser opens.
type section uint8

const (
	sectionInbox section = iota
	sectionTickets
	// sectionMeetings: a project's meetings (K7a), read only.
	sectionMeetings
	// sectionMessages: the person's conversations (N1), of all
	// organisations or of one.
	sectionMessages
	// sectionPeople: the people of all organisations (P1).
	sectionPeople
)

// position is where the person was in an organisation's inbox: remembered
// per organisation, restored on return.
type position struct {
	page     int
	selected string
	// order is the inbox's alone (inboxView).
	order []string
}

// inboxView is the active inbox: one organisation (or all), one page.
type inboxView struct {
	org string // "" for all organisations
	// name is the organisation's name when the inbox was opened: the
	// heading keeps it when the directory no longer lists the organisation.
	name           string
	page           int
	key            cache.Key
	rows           []api.Notification
	total, perPage int
	status
	selected, opened     string // notification ids
	offset, detailOffset int
	// order is the ids of the page as the cursor last stood on it, which say
	// what followed its row once that has left.
	order []string
	// fromBelow: the page shown was corrected from beyond its end (the last page
	// shrank away), so the cursor comes from below its last row.
	fromBelow bool
	// corrected: the one page correction after a shrink was done; an
	// explicit R frees it again.
	corrected bool
}

func (v *inboxView) index(id string) int {
	if id == "" {
		return -1
	}
	for i, row := range v.rows {
		if row.ID == id {
			return i
		}
	}
	return -1
}

// reselect keeps the selected row by its id when it is still there, else
// takes the one that followed it; opened details whose row is gone are closed.
func (v *inboxView) reselect() {
	if v.index(v.selected) < 0 {
		v.selected = v.successor()
	}
	v.fromBelow = false
	v.order = make([]string, len(v.rows))
	for i, row := range v.rows {
		v.order[i] = row.ID
	}
	if v.opened != "" && v.index(v.opened) < 0 {
		v.opened = ""
	}
}

// successor is the row the cursor goes to when its own has left, most often
// because it was marked as read: the next one below that is still there, so that
// r again is about the next row and not about one nobody looked at. Below the
// last of them it is the row that moved up; on a page corrected from below, its
// last row. The first where nothing is known.
func (v *inboxView) successor() string {
	if len(v.rows) == 0 {
		return ""
	}
	if v.fromBelow {
		return v.rows[len(v.rows)-1].ID
	}
	if at := slices.Index(v.order, v.selected); at >= 0 {
		for _, id := range v.order[at+1:] {
			if v.index(id) >= 0 {
				return id
			}
		}
		for _, id := range slices.Backward(v.order[:at]) {
			if i := v.index(id); i >= 0 {
				return v.rows[min(i+1, len(v.rows)-1)].ID
			}
		}
	}
	return v.rows[0].ID
}

// app is the state of one session.
type app struct {
	deps Session
	now  func() time.Time
	// loc is the zone times are shown in: the person's.
	loc     *time.Location
	base    context.Context
	session gateway.Session

	steps  [stepCount]stage
	me     api.Me
	server transport.ServerInfo
	ns     cache.Namespace
	scope  *gateway.Scope
	store  *cache.Store
	report *features.Report

	directory []api.Ref
	counters  map[string]count
	global    count
	// countersSeq is the request that settled the counters step last.
	countersSeq uint64
	// snapshot is the newest global page applied: it spoke for every
	// organisation, so no older filtered answer may set a count.
	snapshot uint64

	waiters map[gateway.Waiter]*waiter
	// filed is, per key, the newest request whose answer was filed in the
	// cache: an older request's answer that arrives later is not filed
	// over it. The scope orders by generation and epoch; within one epoch
	// the requests are ordered by their flight.
	filed map[cache.Key]uint64

	// highlight and highlightSection name the entry the cursor is on in
	// the chooser: an organisation ("" for all) and its section.
	highlight        string
	highlightSection section
	// active is the open inbox; projects, tickets and detail the open
	// tickets section (C1c). One of active and projects is set at most.
	active     *inboxView
	remembered map[string]position
	projects   *projectsView
	tickets    *ticketsView
	detail     *detailView
	// rememberedProject is the selected project per organisation,
	// rememberedTickets the page, row and search per project.
	rememberedProject map[string]string
	rememberedTickets map[string]ticketPosition
	// meetings is the open meeting list (K7a), under the projects opened
	// for the meetings section; rememberedMeetings the page, row and
	// search per project.
	meetings           *meetingsView
	rememberedMeetings map[string]listPosition
	// meetingTotals is how many meetings an organisation has (K7e), by its id,
	// meetingAsks the organisations still to be asked, meetingPreviews how
	// many of the session's asks went as previews.
	meetingTotals   map[string]count
	meetingAsks     []string
	meetingPreviews int
	// meeting is the meeting in the object pane (K7b), of the list's
	// selected row.
	meeting *meetingDetail
	// messages is the open list of conversations (N1), never beside an open
	// inbox or projects; rememberedMessages the page and row per
	// organisation ("" for all); messageCounts how many conversations hold
	// something unread, per organisation and for all, known once a list
	// named it: the start reads one of all (N9).
	messages           *messagesView
	rememberedMessages map[string]position
	messageCounts      map[string]count
	// people is the open list of people (P1), never beside another list;
	// rememberedPeople its page, row and search.
	people           *peopleView
	rememberedPeople listPosition
	// person is the person in the object pane (P2), previewed or opened.
	person *personDetail
	// conversation is the conversation in the object pane (N2), of the list's
	// selected row or, with the focus there, the one opened.
	conversation *conversationDetail
	// conversationMarks are the read marks (N3), by conversation, each the
	// last of its conversation.
	conversationMarks map[string]*conversationMark
	// replies are the replies on their way or unclear (N4), by conversation.
	replies map[string]*ticketOp
	// previewToken names the timer of the row the cursor rests on: only the
	// wake-up with the current token reads a preview.
	previewToken uint64
	// titles are the reads of the titles of the agents' tickets the
	// session did not hold (C9b), by ticket id: each is read once.
	titles map[string]*title

	// marks are the operations of marking as read, by notification id, each
	// the newest for its target (C1f); nextOp numbers them. origin is the
	// notification the ticket in the pane was opened from, nil when the
	// pane shows no such ticket.
	marks  map[string]*markOp
	nextOp uint64
	origin *origin
	// bookings are the bookings of time out or not cleared up (K6), comments
	// the comments (K3a), each by ticket id, each the newest for its ticket;
	// bookNotices say what became of either where its dialog cannot. drafts
	// are the texts of comments left with esc, by ticket id, in memory alone.
	bookings    map[string]*ticketOp
	comments    map[string]*ticketOp
	bookNotices []bookNotice
	drafts      map[string]string
	// composers are the fields of the conversations written in (N10), by id;
	// entered is when a text came into sight in one that no key wrote just now
	// (samePress), until the next key.
	composers map[string]*composer
	entered   time.Time
	// groupNotice says why g did not group (C11); it stands as long as a
	// hint.
	groupNotice bookNotice

	expired bool
	pause   time.Time

	// disk is the disk cache (C1e), outside reset: an ended session still
	// has its namespace to remove from it.
	disk *diskState

	// launch is the launch of Claude Code beside a ticket (C7), outside
	// reset: its numbering goes on, so a late answer frees nothing.
	launch launchState
	// viewing is the agent the viewer was last asked to show (agents in
	// tmux), "" for none.
	viewing string

	// agents is what the sessions x started do (C9a), outside reset: they
	// are the profile's, and an expired session still has them.
	agents agentsState
}

func newApp(s Session) *app {
	a := &app{deps: s, now: time.Now, loc: time.Local, session: gateway.NewSession(), disk: newDiskState(s.Disk)}
	if s.Events != nil {
		a.session = s.Events.Session()
	}
	a.reset()
	return a
}

// reset empties every piece of state the session owned.
func (a *app) reset() {
	a.steps = [stepCount]stage{}
	a.me, a.server, a.report = api.Me{}, transport.ServerInfo{}, nil
	a.ns, a.scope, a.store = cache.Namespace{}, nil, nil
	a.directory, a.counters, a.global, a.countersSeq, a.snapshot = nil, map[string]count{}, count{}, 0, 0
	a.waiters, a.filed = map[gateway.Waiter]*waiter{}, map[cache.Key]uint64{}
	a.highlight, a.highlightSection, a.active, a.remembered = "", sectionInbox, nil, map[string]position{}
	a.projects, a.tickets, a.detail, a.meetings, a.meeting = nil, nil, nil, nil, nil
	a.rememberedProject, a.rememberedTickets, a.previewToken = map[string]string{}, map[string]ticketPosition{}, 0
	a.rememberedMeetings, a.meetingTotals, a.meetingAsks, a.meetingPreviews = map[string]listPosition{}, map[string]count{}, nil, 0
	a.conversation, a.conversationMarks = nil, map[string]*conversationMark{}
	a.messages, a.rememberedMessages, a.messageCounts = nil, map[string]position{}, map[string]count{}
	a.people, a.person, a.rememberedPeople = nil, nil, listPosition{}
	a.titles = map[string]*title{}
	a.marks, a.origin = map[string]*markOp{}, nil
	a.bookings, a.bookNotices, a.groupNotice = map[string]*ticketOp{}, nil, bookNotice{}
	a.comments, a.replies, a.drafts = map[string]*ticketOp{}, map[string]*ticketOp{}, map[string]string{}
	a.composers, a.entered = map[string]*composer{}, time.Time{}
	a.pause = time.Time{}
}

func (a *app) wait() tea.Cmd {
	if a.deps.Events == nil {
		return nil
	}
	return a.deps.Events.Wait()
}

// revoked is the durable state of the mailbox: checked before any result
// is acted on and before any key does anything.
func (a *app) revoked() bool {
	return a.deps.Events != nil && a.deps.Events.State().Revoked
}

func (a *app) on(feature string) bool { return a.report != nil && a.report.Enabled[feature] }
func (a *app) inboxOn() bool          { return a.on("inbox") }
func (a *app) byOrgOn() bool          { return a.on("inbox_by_organisation") }

// The capabilities of the tickets section: the list, the search on it, the
// ticket, and the paged comments and attachments of the ticket.
func (a *app) ticketsOn() bool { return a.on("tickets") }
func (a *app) searchOn() bool  { return a.on("tickets_search") }
func (a *app) ticketOn() bool  { return a.on("ticket") }
func (a *app) pagedOn() bool   { return a.on("ticket_posts_paged") }

// fullTextOn: the description or one comment can be read whole (C1d).
func (a *app) fullTextOn() bool { return a.on("ticket_full_text") }

// canOpen says whether the entry of org ("" for all) and section can be
// opened: the capabilities are known and allow it. Without the organisation
// filter only the inbox of all organisations opens; the tickets open per
// organisation only, with the list tool; the messages open for all of them
// and for one; the people for all of them alone.
func (a *app) canOpen(org string, s section) bool {
	if a.expired || a.scope == nil {
		return false
	}
	if s == sectionTickets {
		return org != "" && a.ticketsOn()
	}
	if s == sectionMeetings {
		return org != "" && a.meetingsOn()
	}
	if s == sectionMessages {
		return a.messagesOn()
	}
	if s == sectionPeople {
		return org == "" && a.peopleOn()
	}
	return a.inboxOn() && (org == "" || a.byOrgOn())
}

// pagingOn: server pages are read only with the organisation filter;
// without it the global inbox shows page 1 only.
func (a *app) pagingOn() bool { return a.byOrgOn() }
