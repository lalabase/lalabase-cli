package api

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/gboyke/lalabase-cli/internal/transport"
)

// P1: the people of all organisations over REST. The contract names the
// capability and records no answer yet, so these have the form the core's
// Api::V1::AllPeopleSerializer gives them (API 1.30).

const peopleList = `{
  "data": [
    {"id": "00000000-0000-4000-8000-000000000001:member:00000000-0000-4000-8000-000000000011", "name": "Anna Albers", "picture": null,
     "kind": "member", "function": "Einkauf", "department": null, "company": "Nordlicht GmbH",
     "last_contact": {"on": "2026-01-04", "kind": "meeting"}, "lead_organisation_id": "00000000-0000-4000-8000-000000000001",
     "sources": [
       {"id": "member:00000000-0000-4000-8000-000000000011", "kind": "member", "organisation": {"id": "00000000-0000-4000-8000-000000000001", "name": "Nordlicht GmbH"}},
       {"id": "person:00000000-0000-4000-8000-000000000071", "kind": "contact", "organisation": {"id": "00000000-0000-4000-8000-000000000002", "name": "S\u00fcdwind AG"}}]},
    {"id": "00000000-0000-4000-8000-000000000001:person:00000000-0000-4000-8000-000000000072", "name": "Erika Beispiel", "picture": null,
     "kind": "contact", "function": null, "department": null, "company": null, "last_contact": null, "lead_organisation_id": "00000000-0000-4000-8000-000000000001",
     "sources": [{"id": "person:00000000-0000-4000-8000-000000000072", "kind": "contact", "organisation": {"id": "00000000-0000-4000-8000-000000000001", "name": "Nordlicht GmbH"}}]}
  ],
  "meta": {"page": 1, "per_page": 25, "total": 2,
    "organisations": [{"id": "00000000-0000-4000-8000-000000000001", "name": "Nordlicht GmbH"}, {"id": "00000000-0000-4000-8000-000000000002", "name": "S\u00fcdwind AG"}]}
}`

func TestThePeopleOfAllOrganisationsAreRead(t *testing.T) {
	ctx := context.Background()
	api, sent := restAnswering(t, 200, peopleList)
	ans := api.PeopleRESTAnswer(ctx, PeopleQuery{Q: "M\u00fcller", Page: 2, PerPage: 25})
	sentOnce(t, *sent, "/api/v1/people?page=2&per_page=25&q=M%C3%BCller")
	page, decoded := DecodePeopleREST(ans)
	if !decoded.OK() || CheckPeoplePage(page) != nil || len(page.Data) != 2 || page.Meta.Total != 2 || len(page.Meta.Organisations) != 2 {
		t.Fatalf("%v %q %+v", decoded.Class, decoded.Message, page)
	}
	anna, erika := page.Data[0], page.Data[1]
	if anna.Name != "Anna Albers" || anna.Kind != PersonMember || *anna.Function != "Einkauf" || anna.Department != nil || anna.LastContact.On != "2026-01-04" ||
		len(anna.Sources) != 2 || anna.Sources[1].Organisation.Name != "S\u00fcdwind AG" {
		t.Fatalf("%+v", anna)
	}
	if erika.Kind != PersonContact || erika.Function != nil || erika.Company != nil || erika.LastContact != nil {
		t.Fatalf("%+v", erika)
	}
	if string(decoded.Payload) != string(ans.Payload) {
		t.Fatal("the payload changed")
	}
	// A blank search and an unset page are not sent.
	api, sent = restAnswering(t, 200, peopleList)
	api.PeopleRESTAnswer(ctx, PeopleQuery{})
	sentOnce(t, *sent, "/api/v1/people")
}

// A list no organisation contributes to is a page without rows; a field the
// client relies on, missing, fails the answer.
func TestAListOfPeopleThatIsNotOneIsRefused(t *testing.T) {
	object := func(v any) transport.Answer {
		payload, _ := json.Marshal(v)
		return transport.Answer{Class: transport.Object, Payload: payload, Status: 200, Sent: true}
	}
	page, ans := DecodePeopleREST(object(map[string]any{"data": []any{}, "meta": map[string]any{"page": 1, "per_page": 25, "total": 0, "organisations": []any{}}}))
	if !ans.OK() || CheckPeoplePage(page) != nil || len(page.Meta.Organisations) != 0 {
		t.Fatalf("nobody: %v %q", ans.Class, ans.Message)
	}
	for field, change := range map[string]func(body map[string]any){
		"data[0].name":            func(b map[string]any) { firstRow(b)["name"] = nil },
		"data[0].kind":            func(b map[string]any) { delete(firstRow(b), "kind") },
		"data[0].last_contact.on": func(b map[string]any) { delete(firstRow(b)["last_contact"].(map[string]any), "on") },
		"data[0].sources":         func(b map[string]any) { delete(firstRow(b), "sources") },
		"data[0].sources[0].organisation.name": func(b map[string]any) {
			delete(firstRow(b)["sources"].([]any)[0].(map[string]any)["organisation"].(map[string]any), "name")
		},
		"meta.organisations": func(b map[string]any) { delete(b["meta"].(map[string]any), "organisations") },
		// Every other field the spec requires fails the answer as well.
		"data[0].id":                func(b map[string]any) { delete(firstRow(b), "id") },
		"data[0].last_contact.kind": func(b map[string]any) { delete(firstRow(b)["last_contact"].(map[string]any), "kind") },
		"data[0].sources[0].organisation.id": func(b map[string]any) {
			delete(firstRow(b)["sources"].([]any)[0].(map[string]any)["organisation"].(map[string]any), "id")
		},
		"meta.page":     func(b map[string]any) { delete(b["meta"].(map[string]any), "page") },
		"meta.per_page": func(b map[string]any) { delete(b["meta"].(map[string]any), "per_page") },
		"meta.total":    func(b map[string]any) { delete(b["meta"].(map[string]any), "total") },
		"meta.organisations[0].id": func(b map[string]any) {
			delete(b["meta"].(map[string]any)["organisations"].([]any)[0].(map[string]any), "id")
		},
	} {
		var body map[string]any
		if err := json.Unmarshal([]byte(peopleList), &body); err != nil {
			t.Fatal(err)
		}
		change(body)
		if _, ans := DecodePeopleREST(object(body)); ans.Class != transport.Protocol || !strings.Contains(ans.Message, field) {
			t.Errorf("%s: %v %q", field, ans.Class, ans.Message)
		}
	}
}

func TestAPageOfPeopleAgainstItsOwnCounts(t *testing.T) {
	good, ans := DecodePeopleREST(transport.Answer{Class: transport.Object, Payload: []byte(peopleList), Status: 200, Sent: true})
	if !ans.OK() {
		t.Fatal(ans.Message)
	}
	for name, change := range map[string]func(p *PeoplePage){
		"page 0":         func(p *PeoplePage) { p.Meta.Page = 0 },
		"per page 0":     func(p *PeoplePage) { p.Meta.PerPage = 0 },
		"negative total": func(p *PeoplePage) { p.Meta.Total = -1 },
		"over per page":  func(p *PeoplePage) { p.Meta.PerPage = 1 },
		"over the total": func(p *PeoplePage) { p.Meta.Total = 1 },
		"an id twice":    func(p *PeoplePage) { p.Data[1].ID = p.Data[0].ID },
		"known nowhere":  func(p *PeoplePage) { p.Data[1].Sources = nil },
	} {
		p := good
		p.Data = slices.Clone(good.Data)
		change(&p)
		if CheckPeoplePage(p) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// The edges hold: a page exactly full, and a total exactly its rows.
	for name, change := range map[string]func(p *PeoplePage){
		"page 1":            func(p *PeoplePage) { p.Meta.Page = 1 },
		"full to per page":  func(p *PeoplePage) { p.Meta.PerPage = len(p.Data) },
		"total of its rows": func(p *PeoplePage) { p.Meta.Total = len(p.Data) },
	} {
		p := good
		change(&p)
		if err := CheckPeoplePage(p); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
