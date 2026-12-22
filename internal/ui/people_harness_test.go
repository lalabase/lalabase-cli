package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/transport"
	"github.com/gboyke/lalabase-cli/internal/ui/view"
)

// P1: the people of all organisations in the harness, by name: Anna Albers,
// a member of A whom B knows too; Bert, a contact of A of whom nothing else is
// known; a hostile one; then 27 plain ones of B, so two pages.

func (f *fakes) PeopleRESTAnswer(ctx context.Context, q api.PeopleQuery) transport.Answer {
	f.mu.Lock()
	f.peopleQueries = append(f.peopleQueries, q)
	answer, held := f.people, f.gatePeople
	f.mu.Unlock()
	if !f.hold(ctx, held) {
		return transport.Answer{Class: transport.Canceled, Message: "canceled"}
	}
	return answer(q)
}

func (f *fakes) peopleReads() []api.PeopleQuery {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.peopleQueries)
}

func (f *fakes) setPeople(fn func(q api.PeopleQuery) transport.Answer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.people = fn
}

const hostilePerson = "Mallory \x1b[31mred\x1b[0m \u202eeve"

// personID is the id of person n: of the organisation that names them first.
func personID(org string, n int) string { return org + ":person:" + idOf(900+n) }

func personRow(org string, n int, name string) api.PersonRow {
	r := api.PersonRow{ID: personID(org, n), Name: name, Kind: api.PersonContact}
	r.Sources = append(r.Sources, struct {
		Organisation api.Ref `json:"organisation"`
	}{api.Ref{ID: org, Name: map[string]string{orgA: "Nordlicht GmbH", orgB: "S\u00fcdwind AG"}[org]}})
	return r
}

func peopleRows() []api.PersonRow {
	anna := personRow(orgA, 1, "Anna Albers")
	anna.Kind, anna.Function, anna.Department, anna.Company = api.PersonMember, strPtr("Head of design"), strPtr("Design"), strPtr("Nordlicht GmbH")
	anna.LastContact = &api.LastContact{On: "2026-01-04", Kind: "meeting"}
	anna.Sources = append(anna.Sources, personRow(orgB, 1, "").Sources...)
	mallory := personRow(orgB, 3, hostilePerson)
	mallory.Function = strPtr("Sales\x1b[2J")
	mallory.LastContact = &api.LastContact{On: "2025-12-24", Kind: "fax"}
	rows := []api.PersonRow{anna, personRow(orgA, 2, "Bert"), mallory}
	for n := 4; n <= 30; n++ {
		rows = append(rows, personRow(orgB, n, fmt.Sprintf("Person %02d", n)))
	}
	return rows
}

// answerPeople answers as the core does: the search on the names, a page past
// the end without rows under its own number.
func answerPeople(all []api.PersonRow) func(q api.PeopleQuery) transport.Answer {
	return func(q api.PeopleQuery) transport.Answer {
		rows := slices.DeleteFunc(slices.Clone(all), func(r api.PersonRow) bool {
			return !strings.Contains(strings.ToLower(r.Name), strings.ToLower(q.Q))
		})
		var page api.PeoplePage
		page.Meta.Page, page.Meta.PerPage, page.Meta.Total = q.Page, q.PerPage, len(rows)
		page.Meta.Organisations = []api.Ref{{ID: orgA, Name: "Nordlicht GmbH"}, {ID: orgB, Name: "S\u00fcdwind AG"}}
		from := min(len(rows), (q.Page-1)*q.PerPage)
		page.Data = append([]api.PersonRow{}, rows[from:min(len(rows), from+q.PerPage)]...)
		return objectAnswer(page)
	}
}

func (f *fakes) PersonRESTAnswer(ctx context.Context, id string) transport.Answer {
	f.mu.Lock()
	f.personIDs = append(f.personIDs, id)
	answer, held := f.person, f.gatePerson
	f.mu.Unlock()
	if !f.hold(ctx, held) {
		return transport.Answer{Class: transport.Canceled, Message: "canceled"}
	}
	return answer(id)
}

func (f *fakes) personReads() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.personIDs)
}

func (f *fakes) setPerson(fn func(id string) transport.Answer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.person = fn
}

// personField is a field of a card, a value per text, all held by the
// organisations named: a differing one names them per value (holders).
func personField(key, label string, differs bool, texts map[string][]string, order ...string) map[string]any {
	var values []any
	for _, text := range order {
		values = append(values, map[string]any{"text": text, "kind": nil, "organisation_ids": texts[text]})
	}
	f := map[string]any{"key": key, "label": nil, "differs": differs, "values": values}
	if label != "" {
		f["label"] = label
	}
	return f
}

// cardOf is a card with these fields; notes per organisation, "" for none.
func cardOf(r api.PersonRow, fields []any, notes ...string) map[string]any {
	var sources []any
	for i, s := range r.Sources {
		source := map[string]any{"id": "person:" + idOf(950+i), "kind": r.Kind, "name": r.Name, "notes": nil, "organisation": s.Organisation}
		if i < len(notes) && notes[i] != "" {
			source["notes"] = notes[i]
		}
		sources = append(sources, source)
	}
	var last any
	if r.LastContact != nil {
		last = map[string]any{"on": r.LastContact.On, "kind": r.LastContact.Kind, "organisation": r.Sources[len(r.Sources)-1].Organisation}
	}
	return map[string]any{"id": r.ID, "name": r.Name, "kind": r.Kind, "fields": append([]any{}, fields...), "sources": sources, "last_contact": last}
}

// defaultPerson is the card of a person of peopleRows: Anna's says more than
// her row, Mallory's tries to reach the terminal, the others have nothing.
func defaultPerson(id string) transport.Answer {
	rows := peopleRows()
	i := slices.IndexFunc(rows, func(r api.PersonRow) bool { return r.ID == id })
	if i < 0 {
		return restNotFound()
	}
	both, a, b := []string{orgA, orgB}, []string{orgA}, []string{orgB}
	switch i {
	case 0:
		return objectAnswer(map[string]any{"data": cardOf(rows[0], []any{
			personField("name", "", false, map[string][]string{"Anna Albers": both}, "Anna Albers"),
			personField("function", "", true, map[string][]string{"Head of design": a}, "Head of design"),
			personField("company", "", false, map[string][]string{"Nordlicht GmbH": both}, "Nordlicht GmbH"),
			personField("email", "", true, map[string][]string{"anna@nordlicht.example": a, "anna@suedwind.example": b}, "anna@nordlicht.example", "anna@suedwind.example"),
			personField("phone", "", false, map[string][]string{"+49 30 5550100": both}, "+49 30 5550100"),
			personField("detail:lager", "Store", true, map[string][]string{"Kiefernweg 3": a}, "Kiefernweg 3"),
		}, "Prefers the morning.\nSpeaks French.", "Met in Leipzig.")})
	case 2:
		return objectAnswer(map[string]any{"data": cardOf(rows[2], []any{
			personField("detail:x", "Desk\x1b[31m", true, map[string][]string{"Room 3\u202e\x1b[2J": b}, "Room 3\u202e\x1b[2J"),
			personField("pronouns", "", false, map[string][]string{"they": b}, "they"),
			personField("fax", " ", false, map[string][]string{"\u202e": b}, "\u202e"),
		}, "First\x1b[2J line\nsecond \u202eline")})
	}
	return objectAnswer(map[string]any{"data": cardOf(rows[i], nil)})
}

// choosePeople highlights the people of all organisations and opens them.
func (h *harness) choosePeople() tea.Cmd {
	h.t.Helper()
	h.m.focus = view.Navigation
	h.m.app.highlight, h.m.app.highlightSection = "", sectionPeople
	return h.press("enter")
}

// openedPeople is a session with the people open.
func (h *harness) openedPeople() *harness {
	h.t.Helper()
	h.start()
	h.drive(h.choosePeople())
	return h
}

// peopleLines are the rows of the list as text, primary and secondary.
func (h *harness) peopleLines() []string {
	var out []string
	for _, r := range h.m.listColumn().Rows {
		out = append(out, r.Primary.String()+" | "+r.Secondary.String())
	}
	return out
}
