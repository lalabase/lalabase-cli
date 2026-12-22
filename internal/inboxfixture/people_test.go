package inboxfixture

import (
	"context"
	"testing"

	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/contract"
	"github.com/gboyke/lalabase-cli/internal/features"
	"github.com/gboyke/lalabase-cli/internal/transport"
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
