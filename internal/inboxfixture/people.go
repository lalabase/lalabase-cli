package inboxfixture

import (
	"fmt"
	"net/http"
	"strings"
)

// The people of all organisations over REST (P1), in the shape the core sends
// them (API 1.19), by name: 28, two pages of 25. #1 is a member of Nordlicht
// whom S\u00fcdwind knows too, #2 a contact of whom nothing else is known, #3 one
// who tries to reach the terminal; #1 and #3 have a card that says more than the
// row (P2); the rest are plain contacts of S\u00fcdwind. A
// fixture before R1 lists no such capability and has no route here.

// PeopleCount is the number of people.
const PeopleCount = 28

// PersonID is the id of person n, from 1: the organisation that names them
// first, and their entry there.
func PersonID(n int) string {
	switch n {
	case 1:
		return OrgA + ":member:00000000-0000-4000-8000-000000000011"
	case 2:
		return fmt.Sprintf("%s:person:00000000-0000-4000-8000-%012d", OrgA, 900+n)
	}
	return fmt.Sprintf("%s:person:00000000-0000-4000-8000-%012d", OrgB, 900+n)
}

// personRow is person n of the list.
func personRow(n int) map[string]any {
	id := PersonID(n)
	org, entry, _ := strings.Cut(id, ":")
	kind, name := "contact", fmt.Sprintf("Person %02d", n)
	source := func(org, entry, kind string) map[string]any {
		return map[string]any{"id": entry, "kind": kind, "organisation": map[string]any{"id": org, "name": peopleOrganisations[org]}}
	}
	row := map[string]any{"id": id, "picture": nil, "function": nil, "department": nil, "company": nil, "last_contact": nil, "lead_organisation_id": org}
	var more []any
	switch n {
	case 1:
		name, kind = "Anna Albers", "member"
		row["function"], row["department"], row["company"] = "Head of design", "Design", "Nordlicht GmbH"
		row["last_contact"] = map[string]any{"on": "2026-01-04", "kind": "meeting"}
		more = []any{source(OrgB, "person:00000000-0000-4000-8000-000000000901", "contact")}
	case 2:
		name = "Bert"
	case 3:
		name, row["function"] = HostilePersonName, "Sales\x1b[2J"
		row["last_contact"] = map[string]any{"on": "2025-12-24", "kind": "ticket"}
	}
	row["name"], row["kind"] = name, kind
	row["sources"] = append([]any{source(org, entry, kind)}, more...)
	return row
}

// peopleOrganisations are the organisations that show their people.
var peopleOrganisations = map[string]string{OrgA: "Nordlicht GmbH", OrgB: "S\u00fcdwind AG"}

// restPeople is GET /api/v1/people: a page past the end has no rows and its own
// number. The fixture searches the names alone; the core searches name,
// function, department, company and email.
func (f *Fixture) restPeople(w http.ResponseWriter, r *http.Request, req Request) {
	page, perPage, ok := f.restPaging(w, r, req)
	if !ok {
		return
	}
	q, rows := strings.ToLower(r.URL.Query().Get("q")), []map[string]any{}
	for n := 1; n <= PeopleCount; n++ {
		if row := personRow(n); strings.Contains(strings.ToLower(row["name"].(string)), q) {
			rows = append(rows, row)
		}
	}
	from := min(len(rows), (page-1)*perPage)
	restObject(w, req, f, map[string]any{
		"data": rows[from:min(len(rows), from+perPage)],
		"meta": map[string]any{"page": page, "per_page": perPage, "total": len(rows), "organisations": []any{
			map[string]any{"id": OrgA, "name": peopleOrganisations[OrgA]}, map[string]any{"id": OrgB, "name": peopleOrganisations[OrgB]},
		}},
	})
}

// personCard is the card of person n (P2): what the row says as fields, and for
// #1 and #3 what only a card holds. A value names the organisations that hold it.
func personCard(n int) map[string]any {
	row := personRow(n)
	var sources []any
	var all []any
	for _, s := range row["sources"].([]any) {
		source := s.(map[string]any)
		all = append(all, source["organisation"].(map[string]any)["id"])
		sources = append(sources, map[string]any{"id": source["id"], "kind": source["kind"], "name": row["name"], "notes": nil, "organisation": source["organisation"]})
	}
	var fields []any
	field := func(key string, label any, text any, in ...any) {
		if text == nil {
			return
		}
		value := map[string]any{"text": text, "kind": nil, "organisation_ids": in}
		if last := len(fields) - 1; last >= 0 && fields[last].(map[string]any)["key"] == key {
			f := fields[last].(map[string]any)
			f["values"], f["differs"] = append(f["values"].([]any), value), true
			return
		}
		fields = append(fields, map[string]any{"key": key, "label": label, "differs": len(in) != len(all), "values": []any{value}})
	}
	field("name", nil, row["name"], all...)
	field("function", nil, row["function"], row["lead_organisation_id"])
	field("department", nil, row["department"], row["lead_organisation_id"])
	field("company", nil, row["company"], all...)
	var last any
	if l, ok := row["last_contact"].(map[string]any); ok {
		last = map[string]any{"on": l["on"], "kind": l["kind"], "organisation": sources[0].(map[string]any)["organisation"]}
	}
	switch n {
	case 1:
		field("email", nil, "anna.albers@nordlicht.example", OrgA)
		field("email", nil, "anna@suedwind.example", OrgB)
		field("phone", nil, "+49 30 5550100", all...)
		field("detail:lager", "Lager", "Kiefernweg 3, 10115 Berlin", OrgA)
		sources[0].(map[string]any)["notes"] = "Prefers a call in the morning.\nSpeaks French."
		sources[1].(map[string]any)["notes"] = "Met at the fair in Leipzig."
	case 3:
		field("detail:x", "Desk\x1b[31m", "Room 3\u202e", OrgB)
		sources[0].(map[string]any)["notes"] = "First line\x1b[2J\nsecond line"
	}
	return map[string]any{
		"id": row["id"], "name": row["name"], "picture": nil, "kind": row["kind"], "lead_organisation_id": row["lead_organisation_id"],
		"fields": fields, "sources": sources, "last_contact": last,
	}
}

// restPerson is GET /api/v1/people/:id: any organisation's id of the person
// opens the card, which carries the first; every other id is nobody's.
func (f *Fixture) restPerson(w http.ResponseWriter, req Request, id string) {
	for n := 1; n <= PeopleCount; n++ {
		card := personCard(n)
		for _, s := range card["sources"].([]any) {
			source := s.(map[string]any)
			if strings.EqualFold(source["organisation"].(map[string]any)["id"].(string)+":"+source["id"].(string), id) {
				restObject(w, req, f, map[string]any{"data": card})
				return
			}
		}
	}
	restError(w, req, f, http.StatusNotFound, "not_found", "")
}
