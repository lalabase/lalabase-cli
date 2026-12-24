package inboxfixture

import (
	"context"
	"testing"

	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/contract"
	"github.com/lalabase/lalabase-cli/internal/features"
	"github.com/lalabase/lalabase-cli/internal/transport"
)

// P1: the fixture serves the people as the core does, and every answer passes
// the client's own adapter and checks; a fixture before R1 has none.
func TestThePeopleWorkAgainstTheFixture(t *testing.T) {
	f, a, c := serve(t, Normal)
	ctx := context.Background()
	if report := reportOf(t, a, c); report.Via["people"] != features.REST {
		t.Fatalf("via %v (missing %v)", report.Via["people"], report.Missing["people"])
	}
	for name, want := range map[string]struct {
		q           api.PeopleQuery
		rows, total int
	}{
		"page 1":       {api.PeopleQuery{Page: 1, PerPage: 25}, 25, PeopleCount},
		"page 2":       {api.PeopleQuery{Page: 2, PerPage: 25}, PeopleCount - 25, PeopleCount},
		"past the end": {api.PeopleQuery{Page: 3, PerPage: 25}, 0, PeopleCount},
		"a search":     {api.PeopleQuery{Q: "ANNA", Page: 1, PerPage: 25}, 1, 1},
		"no match":     {api.PeopleQuery{Q: "zz", Page: 1, PerPage: 25}, 0, 0},
	} {
		page, ans := api.DecodePeopleREST(a.PeopleRESTAnswer(ctx, want.q))
		if !ans.OK() || api.CheckPeoplePage(page) != nil || len(page.Data) != want.rows || page.Meta.Total != want.total || page.Meta.Page != want.q.Page {
			t.Errorf("%s: %v %q, %d rows, %+v", name, ans.Class, ans.Message, len(page.Data), page.Meta)
		}
	}
	if last := f.Requests()[len(f.Requests())-1]; last.Route != "all_people.list" {
		t.Errorf("recorded as %q", last.Route)
	}
	if ans := a.PeopleRESTAnswer(ctx, api.PeopleQuery{Page: 1, PerPage: 500}); ans.Class != transport.InvalidInput {
		t.Errorf("500 a page: %v", ans.Class)
	}
	before, err := New(Normal, contract.Raw(), BeforeR1())
	if err != nil {
		t.Fatal(err)
	}
	old, oc := clientOf(t, before)
	if report := reportOf(t, old, oc); report.Enabled["people"] {
		t.Error("a fixture before R1 lists the people")
	}
	if ans := old.PeopleRESTAnswer(ctx, api.PeopleQuery{}); ans.Class != transport.NotFound {
		t.Errorf("before R1: %v", ans.Class)
	}
}

// P2: every person has a card, whoever's id asks for it; an id of nobody, and a
// fixture before R1, have none.
func TestEveryPersonHasACardInTheFixture(t *testing.T) {
	f, a, c := serve(t, Normal)
	ctx := context.Background()
	if report := reportOf(t, a, c); report.Via["person"] != features.REST {
		t.Fatalf("via %v (missing %v)", report.Via["person"], report.Missing["person"])
	}
	for n := 1; n <= PeopleCount; n++ {
		p, ans := api.DecodePersonREST(a.PersonRESTAnswer(ctx, PersonID(n)))
		if !ans.OK() || api.CheckPerson(PersonID(n), p) != nil || p.Fields[0].Key != "name" {
			t.Fatalf("#%d: %v %q %+v", n, ans.Class, ans.Message, p)
		}
	}
	other := OrgB + ":person:00000000-0000-4000-8000-000000000901"
	p, ans := api.DecodePersonREST(a.PersonRESTAnswer(ctx, other))
	if !ans.OK() || p.ID != PersonID(1) || api.CheckPerson(other, p) != nil || p.Sources[1].Notes == nil {
		t.Fatalf("the other organisation's id: %v %+v", ans.Class, p)
	}
	if last := f.Requests()[len(f.Requests())-1]; last.Route != "all_people.show" {
		t.Errorf("recorded as %q", last.Route)
	}
	if ans := a.PersonRESTAnswer(ctx, OrgA+":person:nobody"); ans.Class != transport.NotFound {
		t.Errorf("nobody: %v", ans.Class)
	}
	before, err := New(Normal, contract.Raw(), BeforeR1())
	if err != nil {
		t.Fatal(err)
	}
	old, _ := clientOf(t, before)
	if ans := old.PersonRESTAnswer(ctx, PersonID(1)); ans.Class != transport.NotFound {
		t.Errorf("before R1: %v", ans.Class)
	}
}
