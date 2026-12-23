package inboxfixture

import (
	"fmt"
	"net/http"
	"strings"
)

// The people of all organisations over REST (P1), in the shape the core sends
// them (API 1.19), by name: 28, two pages of 25. #1 is a member of Nordlicht
// whom S\u00fcdwind knows too, #2 a contact of whom nothing else is known, #3 one
// who tries to reach the terminal; the rest are plain contacts of S\u00fcdwind. A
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
