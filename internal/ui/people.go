package ui

import (
	"strings"
	"time"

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

// The people section (P1): the people of all organisations, one row per person
// whatever organisations know them, page by page by name with a search. It
// stands under "All organisations" alone, as the web's page above the
// organisations does. Read only: the object pane shows what the selected row
// says. The memory keeps the pages for this session alone (api.Spec.MemoryOnly):
// what an organisation keeps about a person stays off the disk.
//
// It has the shape of the meeting list and stands beside it on purpose, as the
// messages do (the plan's decision 2).

// peopleView is one page of the people, with its search.
type peopleView struct {
	// query is the search sent; entry the search line while it is typed.
	query, entry   string
	page           int
	key            cache.Key
	rows           []api.PersonRow
	total, perPage int
	// shownBy is how many organisations show their people to the token.
	shownBy int
	status
	selected string
	// offset is the scroll of the selected person in the pane.
	offset    int
	corrected bool
}

func (v *peopleView) index(id string) int {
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

func (v *peopleView) reselect() {
	if v.index(v.selected) < 0 {
		v.selected, v.offset = "", 0
		if len(v.rows) > 0 {
			v.selected = v.rows[0].ID
		}
	}
}

func (v *peopleView) moveSelection(delta int) {
	if len(v.rows) == 0 {
		return
	}
	at := max(0, v.index(v.selected))
	v.selected, v.offset = v.rows[max(0, min(len(v.rows)-1, at+delta))].ID, 0
}

// take puts a page into the view.
func (v *peopleView) take(page api.PeoplePage) {
	v.rows, v.total, v.perPage, v.shownBy = page.Data, page.Meta.Total, page.Meta.PerPage, len(page.Meta.Organisations)
	v.reselect()
}

func (a *app) peopleOn() bool { return a.on("people") }

// peopleKey is the read of a page of the people.
func (a *app) peopleKey(query string, page int) cache.Key {
	k := a.ns.Key(api.PeopleRESTSpec.Name)
	k.Global, k.Query, k.Page, k.PerPage = true, query, page, gateway.PeoplePageSize
	return k
}

// --- entering and leaving ----------------------------------------------------

// openPeople opens the people: the remembered page, row and search, from memory
// at once when the page is there, then one reload.
func (m Model) openPeople() (Model, tea.Cmd) {
	a := m.app
	if !a.canOpen("", sectionPeople) {
		return m, nil
	}
	m.focus = view.List
	if a.people != nil {
		return m, nil
	}
	a.leaveInbox()
	a.leaveTickets()
	a.leaveMessages()
	pos := a.rememberedPeople
	a.people = &peopleView{query: pos.query, page: max(1, pos.page), selected: pos.selected}
	a.people.key = a.peopleKey(pos.query, a.people.page)
	return m, tea.Batch(a.loadPeople(), m.selectionChanged())
}

// leavePeople closes the list, remembering its position and canceling its reads.
func (a *app) leavePeople() {
	if a.people != nil {
		a.rememberPeople()
		a.cancelArea(gateway.People)
		a.people = nil
	}
}

func (a *app) rememberPeople() {
	if v := a.people; v != nil {
		a.rememberedPeople = listPosition{page: v.page, selected: v.selected, query: v.query}
	}
}

// loadPeople shows the page from memory, if it is there and still reads, and
// starts exactly one reload of the person's priority.
func (a *app) loadPeople() tea.Cmd {
	v := a.people
	if e, ok := a.store.Get(v.key); ok {
		page, ans := api.DecodePeopleREST(transport.Answer{Class: transport.Object, Payload: e.Payload, Status: 200, Sent: true})
		if ans.OK() && gateway.CheckPeoplePage(v.key, page) == nil {
			v.fromCache(e)
			v.take(page)
		} else {
			a.forget(v.key)
		}
	}
	v.loading = true
	return a.issue(gateway.People, v.key, forPeople, queue.User)
}

// turnPeoplePage moves to the previous or next server page, when there is one
// and no load is pending.
func (m Model) turnPeoplePage(delta int) (Model, tea.Cmd) {
	v := m.app.people
	target := v.page + delta
	if v.loading || target < 1 || (delta > 0 && (!v.known || target > lastPage(v.total, v.perPage))) {
		return m, nil
	}
	return m.showPeoplePage(target, v.query)
}

// showPeoplePage replaces the page shown: another page, or page 1 of another
// search.
func (m Model) showPeoplePage(page int, query string) (Model, tea.Cmd) {
	a := m.app
	a.cancelArea(gateway.People)
	a.people = &peopleView{query: query, page: page, key: a.peopleKey(query, page)}
	a.rememberPeople()
	m.focus = view.List
	return m, tea.Batch(a.loadPeople(), m.selectionChanged())
}

// refreshPeople is R on the list: the page again, not while a read of it is out.
func (a *app) refreshPeople() tea.Cmd {
	v := a.people
	v.corrected, v.loading = false, true
	if a.pending(v.key) {
		return nil
	}
	return a.issue(gateway.People, v.key, forPeople, queue.User)
}

// --- the search line ---------------------------------------------------------

// startPeopleSearch opens the search line with the current search in it.
func (m Model) startPeopleSearch() Model {
	if v := m.app.people; v != nil && m.focus == view.List {
		v.entry = v.query
		m.mode = TextEntry
	}
	return m
}

// peopleSearchKey is a key while the search line is open, as meetingSearchKey
// is for meetings.
func (m Model) peopleSearchKey(kind Action, text string) (Model, tea.Cmd) {
	v := m.app.people
	switch kind {
	case InsertText:
		v.entry += text
	case DeleteBack:
		if runes := []rune(v.entry); len(runes) > 0 {
			v.entry = string(runes[:len(runes)-1])
		}
	case Cancel, Submit:
		query := strings.TrimSpace(v.entry)
		v.entry = ""
		m.mode = Navigate
		if kind == Submit && query != v.query {
			return m.showPeoplePage(1, query)
		}
		return m, m.selectionChanged()
	}
	return m, nil
}

// --- results -----------------------------------------------------------------

// receivePeople applies a page through the one way any result takes (receive:
// the waiter, the scope, the filing).
func (m Model) receivePeople(r gateway.PeopleResult) (Model, tea.Cmd) {
	a := m.app
	d, ok := m.receive(r)
	if !ok {
		return m, nil
	}
	v := a.people
	if v == nil || v.key != r.Key {
		return m, nil
	}
	switch d {
	case cache.Replace:
		v.fresh(a.now())
		v.take(r.Page)
		m, cmd := m.correctPeoplePage()
		return m, tea.Batch(cmd, m.selectionChanged())
	case cache.Remove:
		v.rows, v.total, v.selected = nil, 0, ""
		v.removed()
	default:
		v.failed(d, r.Answer)
	}
	return m, nil
}

// correctPeoplePage follows a page beyond the last one, as the other lists do:
// once to the last page, a second shrink stops and offers R, a total of zero
// shows an empty page 1.
func (m Model) correctPeoplePage() (Model, tea.Cmd) {
	a := m.app
	v := a.people
	last := lastPage(v.total, v.perPage)
	if v.page <= last {
		return m, nil
	}
	a.store.Apply(v.key, cache.Remove, nil, a.now())
	a.scope.Invalidate(v.key)
	v.rows, v.selected, v.offset = nil, "", 0
	if v.total == 0 {
		v.page, v.key.Page = 1, 1
		a.rememberPeople()
		return m, nil
	}
	if v.corrected {
		v.err = uitext.Inline(uitext.ListShrank)
		return m, nil
	}
	v.corrected = true
	a.cancelArea(gateway.People)
	v.page, v.key.Page = last, last
	v.known, v.loading = false, true
	a.rememberPeople()
	return m, a.issue(gateway.People, v.key, forPeople, queue.User)
}

// --- the view ----------------------------------------------------------------

// peopleColumn is the page of people: the name, and below it what the person
// does and where, then the organisations that know them. Every text is foreign
// and cleaned here (present).
func (m Model) peopleColumn() present.Column {
	v := m.app.people
	c := present.Column{Title: uitext.Inline(uitext.People), Cursor: -1}
	if m.mode == TextEntry {
		c.Notice = present.NewInline(uitext.Inline(uitext.SearchLine).String() + v.entry + uitext.Inline(uitext.Caret).String())
	} else {
		empty := uitext.NoPeople
		switch {
		case v.total > 0:
			empty = uitext.NoneOnPeoplePage
		case v.shownBy == 0:
			empty = uitext.NoPeopleShown
		case v.query != "":
			empty = uitext.NoPersonMatches
		}
		c.Notice = v.notice(empty, len(v.rows) == 0)
	}
	c.Rows = make([]present.Row, 0, len(v.rows))
	for i, r := range v.rows {
		if r.ID == v.selected {
			c.Cursor = i
		}
		c.Rows = append(c.Rows, present.Row{
			Primary:   present.NewInline(textOr(r.Name, uitext.UnnamedPerson)),
			Secondary: present.NewInline(roleOf(r) + " · " + knownIn(r)),
		})
	}
	return c
}

// roleOf is what the person does and where, else what they are to an
// organisation.
func roleOf(r api.PersonRow) string {
	var parts []string
	for _, s := range []*string{r.Function, r.Company} {
		if text := said(s); text != "" {
			parts = append(parts, text)
		}
	}
	if len(parts) == 0 {
		return kindOf(r.Kind)
	}
	return strings.Join(parts, " · ")
}

// said is an optional one-line value, cleaned, "" when nothing readable is left.
func said(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(present.NewInline(*s).String())
}

// kindOf names the kind of a person; one of a newer server stands as it came.
func kindOf(kind string) string {
	switch kind {
	case api.PersonMember:
		return uitext.Inline(uitext.KindMember).String()
	case api.PersonContact:
		return uitext.Inline(uitext.KindContact).String()
	}
	return textOr(kind, uitext.KindContact)
}

// knownIn names the first organisation that knows the person, and how many
// more do.
func knownIn(r api.PersonRow) string {
	names := organisationsOf(r)
	if len(names) == 1 {
		return uitext.Fill(uitext.KnownIn, names[0]).String()
	}
	return uitext.Fill(uitext.KnownInMore, names[0], len(names)-1).String()
}

func organisationsOf(r api.PersonRow) []string {
	names := make([]string, 0, len(r.Sources))
	for _, s := range r.Sources {
		names = append(names, textOr(s.Organisation.Name, uitext.UnnamedOrganisation))
	}
	return names
}

// personColumn is the object pane in the people section: what the row says of
// the selected person.
func (m Model) personColumn() present.Column {
	a := m.app
	c := present.Column{Title: uitext.Inline(uitext.Person), Cursor: -1}
	v := a.people
	i := v.index(v.selected)
	if i < 0 {
		c.Text = uitext.Body(uitext.NoItem)
		return c
	}
	t := a.personFacts(v.rows[i])
	c.Text, c.Styles, c.Offset = present.NewBody(strings.Join(t.lines, "\n")), t.styles, v.offset
	return c
}

// personFacts are the lines of a row: the name, what the person is and where,
// and each fact the row holds.
func (a *app) personFacts(r api.PersonRow) ticketLines {
	t := a.personHead(r.Name, r.Kind, organisationsOf(r))
	for _, f := range []struct {
		label uitext.ID
		value *string
	}{{uitext.LabelFunction, r.Function}, {uitext.LabelDepartment, r.Department}, {uitext.LabelCompany, r.Company}} {
		if text := said(f.value); text != "" {
			t.add(plainLine, labelLine(f.label, text))
		}
	}
	if r.LastContact != nil {
		t.add(plainLine, labelLine(uitext.LabelLastContact, a.lastContact(*r.LastContact)))
	}
	return t
}

// personHead names the person, what they are and the organisations that know
// them.
func (a *app) personHead(name, kind string, organisations []string) ticketLines {
	t := ticketLines{file: -1}
	t.addLead(textOr(name, uitext.UnnamedPerson), present.Strong, "", present.Strong)
	t.add(present.LineStyle{RestStyle: present.Faint}, kindOf(kind)+" · "+strings.Join(organisations, ", "))
	t.add(plainLine, "")
	return t
}

// lastContact is the day of the last contact, and what it was; a kind of a
// newer server stands as it came.
func (a *app) lastContact(l api.LastContact) string {
	what := said(&l.Kind)
	switch l.Kind {
	case "meeting":
		what = uitext.Inline(uitext.ContactMeeting).String()
	case "ticket":
		what = uitext.Inline(uitext.ContactTicket).String()
	}
	if what == "" {
		return a.day(l.On)
	}
	return uitext.Fill(uitext.LastContactOf, a.day(l.On), what).String()
}

// day shows a date the server gives without a time, as timeOf shows a time: the
// year only when it is not the current one.
func (a *app) day(raw string) string {
	t, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return uitext.Inline(uitext.TimeUnknown).String()
	}
	if t.Year() == a.now().In(a.loc).Year() {
		return t.Format("2 Jan")
	}
	return t.Format("2 Jan 2006")
}
