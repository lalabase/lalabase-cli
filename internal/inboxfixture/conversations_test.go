package inboxfixture

import (
	"context"
	"strings"
	"testing"

	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/contract"
	"github.com/lalabase/lalabase-cli/internal/features"
	"github.com/lalabase/lalabase-cli/internal/transport"
)

// N1: the fixture serves the person's conversations as the core does, and
// every answer passes the client's own adapter and checks; a fixture before
// R1 lists none and has no route for them.
func TestTheConversationListWorksAgainstTheFixture(t *testing.T) {
	f, a, c := serve(t, Normal)
	ctx := context.Background()
	if report := reportOf(t, a, c); report.Via["conversations"] != features.REST {
		t.Fatalf("conversations via %v (missing %v)", report.Via["conversations"], report.Missing["conversations"])
	}
	list := func(q api.ConversationQuery) api.ConversationPage {
		t.Helper()
		page, ans := api.DecodeConversationsREST(a.ConversationsRESTAnswer(ctx, q))
		if !ans.OK() || api.CheckConversationPage(page) != nil {
			t.Fatalf("%+v: %v %q", q, ans.Class, ans.Message)
		}
		return page
	}
	first := list(api.ConversationQuery{Page: 1, PerPage: 25})
	if len(first.Data) != 25 || first.Meta.Total != ConversationCount || first.Meta.Unread != UnreadConversations || len(first.Meta.ByOrganisation) != 2 {
		t.Fatalf("page 1: %d rows, %+v", len(first.Data), first.Meta)
	}
	for i, row := range first.Data {
		if row.ID != ConversationID(i+1) || i > 0 && row.LastPostAt >= first.Data[i-1].LastPostAt {
			t.Fatalf("row %d is %s of %s, not the next older one", i+1, row.ID, row.LastPostAt)
		}
	}
	// The recorded four, then the two that need care.
	for n, ok := range map[int]func(r api.ConversationRow) bool{
		1: func(r api.ConversationRow) bool { return *r.Title == "Angebot Relaunch" && r.Unread == 2 },
		2: func(r api.ConversationRow) bool { return len(r.People) == 1 },
		3: func(r api.ConversationRow) bool { return r.Title == nil && r.LastMessage.Own },
		4: func(r api.ConversationRow) bool { return r.LastMessage.Author == nil },
		5: func(r api.ConversationRow) bool {
			return *r.Title == HostileConversationTitle && r.People[1].Name == HostilePersonName
		},
		6: func(r api.ConversationRow) bool { return r.LastMessage.Text == nil && r.LastMessage.FilesCount == 2 },
	} {
		if !ok(first.Data[n-1]) {
			t.Errorf("row %d: %+v", n, first.Data[n-1])
		}
	}
	// A page past the end is the last one, under its own number.
	for _, page := range []int{2, 9} {
		if p := list(api.ConversationQuery{Page: page, PerPage: 25}); p.Meta.Page != 2 || len(p.Data) != ConversationCount-25 {
			t.Fatalf("page %d: %+v", page, p.Meta)
		}
	}
	if p := list(api.ConversationQuery{OrganisationID: OrgA}); p.Meta.Total != ConversationCount || len(p.Meta.ByOrganisation) != 1 {
		t.Fatalf("one organisation: %+v", p.Meta)
	}
	if p := list(api.ConversationQuery{OrganisationID: OrgB}); p.Meta.Total != 0 || p.Meta.Page != 1 || p.Meta.ByOrganisation[0].Unread != 0 {
		t.Fatalf("an organisation without one: %+v", p.Meta)
	}
	for q, class := range map[api.ConversationQuery]transport.Class{
		{OrganisationID: "00000000-0000-4000-8000-000000000999"}: transport.NotFound,
		{PerPage: 101}: transport.InvalidInput,
	} {
		if _, ans := api.DecodeConversationsREST(a.ConversationsRESTAnswer(ctx, q)); ans.Class != class {
			t.Errorf("%+v: %v %q", q, ans.Class, ans.Message)
		}
	}
	if last := f.Requests()[len(f.Requests())-1]; last.Route != "conversations.list" {
		t.Errorf("logged as %q", last.Route)
	}
	// Before R1: no capability, no route.
	before, err := New(Normal, contract.Raw(), BeforeR1())
	if err != nil {
		t.Fatal(err)
	}
	old, oc := clientOf(t, before)
	if report := reportOf(t, old, oc); report.Enabled["conversations"] {
		t.Fatal("a fixture before R1 lists the conversations")
	}
	if _, ans := api.DecodeConversationsREST(old.ConversationsRESTAnswer(ctx, api.ConversationQuery{})); ans.Class != transport.NotFound || strings.Contains(ans.Message, "Angebot") {
		t.Fatalf("before R1: %v %q", ans.Class, ans.Message)
	}
}
