package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/cache"
	"github.com/lalabase/lalabase-cli/internal/gateway"
	"github.com/lalabase/lalabase-cli/internal/present"
	"github.com/lalabase/lalabase-cli/internal/queue"
	"github.com/lalabase/lalabase-cli/internal/transport"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
	"github.com/lalabase/lalabase-cli/internal/uitext"
)

// The person in the object pane (P2): the whole card, every value any
// organisation holds of them and the notes of each. It is read as a meeting is
// (meeting.go): whole when Enter or the arrow brings the focus to the pane,
// previewed after the pause otherwise. Until then, and on a server without the
// card, the pane shows what the row says (P1). Read only, and in memory alone
// (api.PersonRESTSpec is MemoryOnly).

// personDetail is the person in the pane. Its scroll is the list's
// (peopleView.offset): the row's facts and the card are one text to the reader.
type personDetail struct {
	id     string
	key    cache.Key
	record api.Person
	status
	// requested belongs to this selection, as a meeting's does.
	requested bool
}

func (a *app) personOn() bool { return a.on("person") }

// personKey is the read of one person. Their id starts with the organisation
// that names them first; the key carries it too, since a record has one.
func (a *app) personKey(id string) cache.Key {
	k := a.ns.Key(api.PersonRESTSpec.Name)
	k.Organisation, _, _ = strings.Cut(id, ":")
	k.Ticket = id
	return k
}

// personSelectionChanged follows what may have changed the selected person, the
// focus or the panes shown, as meetingSelectionChanged does for a meeting.
func (m Model) personSelectionChanged() tea.Cmd {
	a := m.app
	v := a.people
	if v == nil || !a.personOn() {
		return nil
	}
	if d := a.person; d != nil && d.id != v.selected {
		a.dropPerson()
	}
	if v.index(v.selected) < 0 {
		return nil
	}
	if a.person == nil {
		a.showCachedPerson(v.selected)
	}
	if m.focus != view.Object {
		if m.personAwaited() {
			return a.startPreviewTimer()
		}
		return nil
	}
	if d := a.person; d != nil && (a.personWaits(d.key) || d.requested && !d.loading) {
		return nil
	}
	return a.readPersonUnlessFresh(v.selected)
}

// personAwaited: the preview of the selected person may be read, and the pane
// holds nothing of them yet but a record awaiting its one reload.
func (m Model) personAwaited() bool {
	a := m.app
	v := a.people
	if v == nil || a.expired || m.mode != Navigate || v.index(v.selected) < 0 || !a.personOn() || !m.objectVisible() {
		return false
	}
	d := a.person
	return d == nil || d.id != v.selected || !d.loading && d.awaitingReload()
}

// personDue is the wake-up of a current preview timer in the people section.
func (m Model) personDue() (Model, tea.Cmd) {
	if !m.personAwaited() {
		return m, nil
	}
	a := m.app
	d := a.ensurePerson(a.people.selected)
	d.loading, d.requested = true, true
	return m, a.issue(gateway.Person, d.key, forPerson, queue.Preview)
}

// openPerson is Enter on a person's row: the focus moves to the pane, and the
// card is read as the person's unless the pane holds it fresh.
func (m Model) openPerson() (Model, tea.Cmd) {
	a := m.app
	v := a.people
	if v.index(v.selected) < 0 || !a.personOn() {
		return m, nil
	}
	m.focus = view.Object
	v.offset = 0
	return m, a.readPersonUnlessFresh(v.selected)
}

// readPersonUnlessFresh reads the card with the priority of a key press unless
// the pane holds it fresh; a pending preview is joined and raised by the queue.
func (a *app) readPersonUnlessFresh(id string) tea.Cmd {
	d := a.ensurePerson(id)
	if d.holds() && !d.loading {
		return nil
	}
	d.loading, d.requested = true, true
	return a.issue(gateway.Person, d.key, forPerson, queue.User)
}

// refreshPerson is R on the pane: the card again, not while a read of it is out.
func (a *app) refreshPerson() tea.Cmd {
	d := a.person
	d.loading, d.requested = true, true
	if a.pending(d.key) {
		return nil
	}
	return a.issue(gateway.Person, d.key, forPerson, queue.User)
}

// ensurePerson makes the pane hold the person: the one there, the one in
// memory, or a new one with nothing known yet.
func (a *app) ensurePerson(id string) *personDetail {
	if d := a.person; d != nil && d.id == id {
		return d
	}
	a.dropPerson()
	if !a.showCachedPerson(id) {
		a.person = &personDetail{id: id, key: a.personKey(id)}
	}
	return a.person
}

// showCachedPerson puts the card into the pane when the memory holds it and it
// still reads, and says whether it did.
func (a *app) showCachedPerson(id string) bool {
	k := a.personKey(id)
	e, ok := a.store.Get(k)
	if !ok {
		return false
	}
	record, ans := api.DecodePersonREST(transport.Answer{Class: transport.Object, Payload: e.Payload, Status: 200, Sent: true})
	if !ans.OK() || api.CheckPerson(id, record) != nil {
		a.forget(k)
		return false
	}
	a.person = &personDetail{id: id, key: k, record: record}
	a.person.fromCache(e)
	return true
}

// dropPerson empties the pane, canceling its read.
func (a *app) dropPerson() {
	if a.person != nil {
		a.cancelArea(gateway.Person)
		a.person = nil
	}
}

// personSelected: the pane holds the selected person, read or not.
func (a *app) personSelected() bool {
	return a.person != nil && a.people != nil && a.person.id == a.people.selected
}

// receivePerson applies a card through the one way any result takes. A refusal
// or a removal leaves the list as it is: only the pane says so.
func (m Model) receivePerson(r gateway.PersonResult) (Model, tea.Cmd) {
	a := m.app
	dec, ok := m.receive(r)
	if !ok {
		return m, nil
	}
	d := a.person
	if d == nil || d.key != r.Key {
		return m, nil
	}
	switch dec {
	case cache.Replace:
		d.record = r.Person
		d.fresh(a.now())
	case cache.Remove:
		d.record = api.Person{}
		d.removed()
	default:
		d.failed(dec, r.Answer)
	}
	return m, nil
}

// --- the view ----------------------------------------------------------------

// personColumn is the object pane in the people section: the card once read,
// what the row says of the selected person before that.
func (m Model) personColumn() present.Column {
	a := m.app
	c := present.Column{Title: uitext.Inline(uitext.Person), Cursor: -1}
	v := a.people
	i := v.index(v.selected)
	if i < 0 {
		c.Text = uitext.Body(uitext.NoItem)
		return c
	}
	d, selected := a.person, a.personSelected()
	var t ticketLines
	if selected && d.known {
		t = a.personCard(d.record)
	} else {
		t = a.personFacts(v.rows[i])
	}
	if selected {
		c.Notice = d.notice(uitext.NoItem, false)
	}
	c.Text, c.Styles, c.Offset = present.NewBody(strings.Join(t.lines, "\n")), t.styles, v.offset
	return c
}

// personCard are the lines of a card: the name, what the person is and where,
// a line per value, the last contact, then the notes of each organisation. A
// value names the organisations that hold it only where they differ. Every text
// is foreign and cleaned here (present).
func (a *app) personCard(p api.Person) ticketLines {
	names := map[string]string{}
	var known []string
	for _, s := range p.Sources {
		name := textOr(s.Organisation.Name, uitext.UnnamedOrganisation)
		names[s.Organisation.ID] = name
		known = append(known, name)
	}
	several := len(p.Sources) > 1
	t := a.personHead(p.Name, p.Kind, known)
	for _, f := range p.Fields {
		if f.Key == "name" && !f.Differs {
			// The head says it; names that differ stand each with its holders.
			continue
		}
		for _, value := range f.Values {
			text := said(&value.Text)
			if text == "" {
				continue
			}
			var holders []string
			if several && f.Differs {
				for _, id := range value.OrganisationIDs {
					if name, ok := names[id]; ok && !slices.Contains(holders, name) {
						holders = append(holders, name)
					}
				}
			}
			rest := ""
			if len(holders) > 0 {
				rest = " (" + strings.Join(holders, ", ") + ")"
			}
			t.addLead(fieldLabel(f)+": "+text, present.Plain, rest, present.Faint)
		}
	}
	if l := p.LastContact; l != nil {
		in := ""
		if several && l.Organisation != nil {
			in = " " + uitext.Fill(uitext.KnownIn, textOr(l.Organisation.Name, uitext.UnnamedOrganisation)).String()
		}
		t.addLead(labelLine(uitext.LabelLastContact, a.lastContact(*l)), present.Plain, in, present.Faint)
	}
	for _, s := range p.Sources {
		if s.Notes == nil {
			continue
		}
		notes := strings.TrimSpace(present.NewBody(*s.Notes).String())
		if notes == "" {
			continue
		}
		t.add(plainLine, "")
		t.add(present.LineStyle{RestStyle: present.Strong}, uitext.Fill(uitext.NotesFrom, names[s.Organisation.ID]).String())
		t.add(plainLine, notes)
	}
	return t
}

// fixedFields are the labels of the fields the server leaves to the client.
var fixedFields = map[string]uitext.ID{
	"name": uitext.LabelName, "salutation": uitext.LabelSalutation, "function": uitext.LabelFunction, "department": uitext.LabelDepartment,
	"company": uitext.LabelCompany, "email": uitext.LabelEmail, "phone": uitext.LabelPhone,
}

// fieldLabel names a field: a fixed one here, a detail as its organisation
// wrote it; one of a newer server, or a detail without a name, by its key.
func fieldLabel(f api.PersonField) string {
	if label := said(f.Label); label != "" {
		return label
	}
	if id, ok := fixedFields[f.Key]; ok {
		return uitext.Inline(id).String()
	}
	return textOr(strings.TrimPrefix(f.Key, "detail:"), uitext.LabelDetail)
}
