package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/cache"
	"github.com/lalabase/lalabase-cli/internal/contract"
	"github.com/lalabase/lalabase-cli/internal/features"
	"github.com/lalabase/lalabase-cli/internal/queue"
	"github.com/lalabase/lalabase-cli/internal/transport"
)

// N1: the person's conversations, read over REST alone, checked against the
// question before the model sees them, filed only through Scope.Receive.

const conversationsGroup = "GET /api/v1/conversations"

// serveRecorded serves one recorded REST answer, edited when edit is set,
// and records what it was sent.
func serveRecorded(t *testing.T, group, name string, edit func(body map[string]any)) *meetingsServer {
	t.Helper()
	file, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	ex, ok := file.Contract.REST[group][name]
	if !ok {
		t.Fatalf("the contract has no %s/%s", group, name)
	}
	out := []byte(ex.Response.Body)
	if edit != nil {
		var body map[string]any
		_ = json.Unmarshal(out, &body)
		edit(body)
		out, _ = json.Marshal(body)
	}
	return serveAnswer(t, ex.Response.Status, out)
}

// serveAnswer serves one answer to every request, and records them.
func serveAnswer(t *testing.T, status int, body []byte) *meetingsServer {
	t.Helper()
	s := &meetingsServer{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.sent = append(s.sent, r.Method+" "+r.URL.RequestURI())
		s.mu.Unlock()
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c, err := transport.New(srv.URL, "lalab_pat_synthetic")
	if err != nil {
		t.Fatal(err)
	}
	s.api = api.New(c)
	return s
}

// conversationsKey is a page of the conversations of org, "" for all.
func conversationsKey(ns cache.Namespace, org string, page int) cache.Key {
	k := ns.Key(api.ConversationsRESTSpec.Name)
	k.Global, k.Organisation, k.Page, k.PerPage = org == "", org, page, ConversationPageSize
	return k
}

func TestAConversationPageIsReadOverRESTAndFiledThroughTheScope(t *testing.T) {
	for org, want := range map[string]string{
		"":   "GET /api/v1/conversations?page=1&per_page=25",
		orgA: "GET /api/v1/conversations?organisation_ids%5B%5D=" + orgA + "&page=1&per_page=25",
	} {
		srv := serveRecorded(t, conversationsGroup, "ok", nil)
		gw, scope, ns := meetingsGateway(t, srv)
		key := conversationsKey(ns, org, 1)
		ticket := scope.Begin(Conversations, key, queue.User)
		if ticket.Way != features.REST {
			t.Fatalf("via %v", ticket.Way)
		}
		r := result(t, run(gw.Read(context.Background(), ticket))).(ConversationsResult)
		if !r.Answer.OK() || len(r.Page.Data) != 4 {
			t.Fatalf("%v %q %+v", r.Answer.Class, r.Answer.Message, r.Page)
		}
		if got := srv.requests(); len(got) != 1 || got[0] != want {
			t.Fatalf("sent %q, want %q", got, want)
		}
		store := cache.NewStore()
		if d, ok := scope.Receive(store, r, time.Now()); !ok || d != cache.Replace {
			t.Fatalf("%v %v", d, ok)
		}
		if _, ok := store.Get(key); !ok {
			t.Fatal("nothing filed")
		}
	}
}

// A page that is not the answer to the question is a contradiction the model
// never sees as rows. A page past the end is answered with the last one: that
// is an answer.
func TestAConversationPageThatAnswersAnotherQuestionIsRefused(t *testing.T) {
	meta := func(b map[string]any) map[string]any { return b["meta"].(map[string]any) }
	for name, c := range map[string]struct {
		page int
		edit func(b map[string]any)
		ok   bool
	}{
		"as asked":               {1, func(map[string]any) {}, true},
		"past the end, the last": {3, func(map[string]any) {}, true},
		"past the end, not last": {4, func(b map[string]any) { meta(b)["total"] = 60 }, false},
		// The last page counts a partial one: 29 rows are two pages.
		"past the end, a partial last page": {3, func(b map[string]any) { meta(b)["page"], meta(b)["total"] = 2, 29 }, true},
		"past the end, before the last":     {3, func(b map[string]any) { meta(b)["total"] = 29 }, false},
		// No conversation at all still has a page 1.
		"past the end of none":            {2, func(b map[string]any) { b["data"], meta(b)["total"] = []any{}, 0 }, true},
		"another page":                    {1, func(b map[string]any) { meta(b)["page"], meta(b)["total"] = 2, 60 }, false},
		"the last page, not past the end": {1, func(b map[string]any) { meta(b)["page"], meta(b)["total"] = 2, 26 }, false},
		"an earlier page":                 {2, func(b map[string]any) { meta(b)["total"] = 60 }, false},
		"another size":                    {1, func(b map[string]any) { meta(b)["per_page"] = 26 }, false},
		"a short total":                   {1, func(b map[string]any) { meta(b)["total"] = 1 }, false},
		"another's row": {1, func(b map[string]any) {
			b["data"].([]any)[1].(map[string]any)["organisation"].(map[string]any)["id"] = "other"
		}, false},
		"another's count":           {1, func(b map[string]any) { meta(b)["by_organisation"].([]any)[0].(map[string]any)["id"] = "other" }, false},
		"a row with minus messages": {1, func(b map[string]any) { b["data"].([]any)[0].(map[string]any)["unread"] = -1 }, false},
	} {
		srv := serveRecorded(t, conversationsGroup, "ok", c.edit)
		gw, scope, ns := meetingsGateway(t, srv)
		r := result(t, run(gw.Read(context.Background(), scope.Begin(Conversations, conversationsKey(ns, orgA, c.page), queue.User)))).(ConversationsResult)
		if r.Answer.OK() != c.ok || !c.ok && (r.Answer.Class != transport.Protocol || len(r.Page.Data) != 0) {
			t.Errorf("%s: %v %q, %d rows", name, r.Answer.Class, r.Answer.Message, len(r.Page.Data))
		}
	}
	// Of all organisations rows and counts of any are an answer.
	srv := serveRecorded(t, conversationsGroup, "ok", func(b map[string]any) {
		b["data"].([]any)[1].(map[string]any)["organisation"].(map[string]any)["id"] = "other"
	})
	gw, scope, ns := meetingsGateway(t, srv)
	if r := result(t, run(gw.Read(context.Background(), scope.Begin(Conversations, conversationsKey(ns, "", 1), queue.User)))).(ConversationsResult); !r.Answer.OK() {
		t.Errorf("of all: %v %q", r.Answer.Class, r.Answer.Message)
	}
}

func TestAConversationsTicketOutsideItsShapeSendsNothing(t *testing.T) {
	srv := serveRecorded(t, conversationsGroup, "ok", nil)
	gw, scope, ns := meetingsGateway(t, srv)
	good := conversationsKey(ns, orgA, 1)
	for name, c := range map[string]struct {
		area Area
		edit func(k *cache.Key)
	}{
		"nobody's":        {Conversations, func(k *cache.Key) { k.Organisation = "" }},
		"one and all":     {Conversations, func(k *cache.Key) { k.Global = true }},
		"page 0":          {Conversations, func(k *cache.Key) { k.Page = 0 }},
		"another size":    {Conversations, func(k *cache.Key) { k.PerPage++ }},
		"a project":       {Conversations, func(k *cache.Key) { k.Project = website }},
		"a search":        {Conversations, func(k *cache.Key) { k.Query = "x" }},
		"one of them":     {Conversations, func(k *cache.Key) { k.Ticket = login }},
		"a page of posts": {Conversations, func(k *cache.Key) { k.PostsPage = 1 }},
		"a status":        {Conversations, func(k *cache.Key) { k.Status = "open" }},
		"posts per page":  {Conversations, func(k *cache.Key) { k.PostsPerPage = 25 }},
		"the newest":      {Conversations, func(k *cache.Key) { k.Newest = true }},
		"attachments":     {Conversations, func(k *cache.Key) { k.AttachmentsPage = 1 }},
		"the full text":   {Conversations, func(k *cache.Key) { k.FullText = true }},
		"one post":        {Conversations, func(k *cache.Key) { k.Post = "p" }},
		"another area":    {Inbox, func(*cache.Key) {}},
	} {
		k := good
		c.edit(&k)
		r := result(t, run(gw.Read(context.Background(), scope.Begin(c.area, k, queue.User))))
		if h := r.(Received).Header(); h.Answer.Class != transport.InvalidInput {
			t.Errorf("%s: %v %q", name, h.Answer.Class, h.Answer.Message)
		}
	}
	if got := srv.requests(); len(got) != 0 {
		t.Fatalf("sent %q", got)
	}
	if err := CheckReadTicket(scope.Begin(Conversations, good, queue.User)); err != nil {
		t.Fatal(err)
	}
	// The counts of the chooser, in its own area, come from a list of all.
	if err := CheckReadTicket(scope.Begin(Organisations, conversationsKey(ns, "", 1), queue.User)); err != nil {
		t.Fatal(err)
	}
	if err := CheckReadTicket(scope.Begin(Organisations, good, queue.User)); err == nil {
		t.Fatal("the chooser's area read one organisation")
	}
	// Called on its own, the read refuses a ticket of another operation.
	other := good
	other.Operation = api.MeetingsRESTSpec.Name
	if r := result(t, run(gw.Conversations(context.Background(), scope.Begin(Conversations, other, queue.User)))).(ConversationsResult); r.Answer.Class != transport.InvalidInput {
		t.Errorf("another operation: %v %q", r.Answer.Class, r.Answer.Message)
	}
	if got := srv.requests(); len(got) != 0 {
		t.Fatalf("sent %q", got)
	}
}

// An organisation out of the token's reach is a removal: every page of its
// conversations goes, another's stay.
func TestConversationsOutOfReachAreRemoved(t *testing.T) {
	srv := serveRecorded(t, conversationsGroup, "not_found_organisation", nil)
	gw, scope, ns := meetingsGateway(t, srv)
	store := cache.NewStore()
	second, all := conversationsKey(ns, orgA, 2), conversationsKey(ns, "", 1)
	for _, k := range []cache.Key{second, all} {
		store.Apply(k, cache.Replace, []byte(`{}`), time.Now())
	}
	r := result(t, run(gw.Read(context.Background(), scope.Begin(Conversations, conversationsKey(ns, orgA, 1), queue.User)))).(ConversationsResult)
	if d, ok := scope.Receive(store, r, time.Now()); !ok || d != cache.Remove {
		t.Fatalf("%v %v", d, ok)
	}
	if _, ok := store.Get(second); ok {
		t.Fatal("another page of the organisation stayed")
	}
	if _, ok := store.Get(all); !ok {
		t.Fatal("the conversations of all organisations went with one")
	}
}
