package gateway

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/cache"
	"github.com/lalabase/lalabase-cli/internal/features"
	"github.com/lalabase/lalabase-cli/internal/queue"
	"github.com/lalabase/lalabase-cli/internal/transport"
)

// N2: one conversation and its posts, read over REST alone, checked against
// the question, filed only through Scope.Receive.

const (
	conversationGroup = "GET /api/v1/conversations/:id"
	postsGroup        = "GET /api/v1/conversations/:conversation_id/posts"
	talk              = "00000000-0000-4000-8000-000000000121"
)

// conversationKey is the read of one conversation of org, postsKey that of its
// newest posts.
func conversationKey(ns cache.Namespace, org, id string) cache.Key {
	k := ns.Key(api.ConversationRESTSpec.Name)
	k.Organisation, k.Ticket = org, id
	return k
}

func postsKey(ns cache.Namespace, org, id string) cache.Key {
	k := ns.Key(api.ConversationPostsRESTSpec.Name)
	k.Organisation, k.Ticket, k.PostsPerPage = org, id, ConversationPostsSize
	return k
}

func TestAConversationAndItsPostsAreReadOverRESTAndFiled(t *testing.T) {
	for group, want := range map[string]string{
		conversationGroup: "GET /api/v1/conversations/" + talk,
		postsGroup:        "GET /api/v1/conversations/" + talk + "/posts?per_page=30",
	} {
		srv := serveRecorded(t, group, "ok", nil)
		gw, scope, ns := meetingsGateway(t, srv)
		key := conversationKey(ns, orgA, talk)
		if group == postsGroup {
			key = postsKey(ns, orgA, talk)
		}
		ticket := scope.Begin(Conversation, key, queue.User)
		if ticket.Way != features.REST {
			t.Fatalf("%s via %v", group, ticket.Way)
		}
		msg := result(t, run(gw.Read(context.Background(), ticket)))
		switch r := msg.(type) {
		case ConversationResult:
			if !r.Answer.OK() || *r.Conversation.Title != "Angebot Relaunch" {
				t.Fatalf("%v %q %+v", r.Answer.Class, r.Answer.Message, r.Conversation)
			}
		case ConversationPostsResult:
			if !r.Answer.OK() || len(r.Posts.Data) != 4 {
				t.Fatalf("%v %q %+v", r.Answer.Class, r.Answer.Message, r.Posts)
			}
		default:
			t.Fatalf("%s: a %T", group, msg)
		}
		if got := srv.requests(); len(got) != 1 || got[0] != want {
			t.Fatalf("sent %q, want %q", got, want)
		}
		store := cache.NewStore()
		if d, ok := scope.Receive(store, msg.(Received), time.Now()); !ok || d != cache.Replace {
			t.Fatalf("%v %v", d, ok)
		}
		if _, ok := store.Get(key); !ok {
			t.Fatalf("%s: nothing filed", group)
		}
	}
}

// Another conversation, one of another organisation, posts out of order or
// more of them than asked for are a contradiction, never shown.
func TestAConversationThatIsNotTheOneAskedForIsRefused(t *testing.T) {
	data := func(b map[string]any) map[string]any { return b["data"].(map[string]any) }
	for name, edit := range map[string]func(b map[string]any){
		"another conversation": func(b map[string]any) { data(b)["id"] = login },
		"another organisation": func(b map[string]any) { data(b)["organisation"].(map[string]any)["id"] = "other" },
		"a negative count":     func(b map[string]any) { data(b)["unread"] = -1 },
	} {
		srv := serveRecorded(t, conversationGroup, "ok", edit)
		gw, scope, ns := meetingsGateway(t, srv)
		r := result(t, run(gw.Read(context.Background(), scope.Begin(Conversation, conversationKey(ns, orgA, talk), queue.User)))).(ConversationResult)
		if r.Answer.Class != transport.Protocol || r.Conversation.ID != "" {
			t.Errorf("%s: %v %q", name, r.Answer.Class, r.Answer.Message)
		}
	}
	posts := func(b map[string]any) []any { return b["data"].([]any) }
	for name, c := range map[string]struct {
		edit func(b map[string]any)
		ok   bool
	}{
		"out of order": {func(b map[string]any) { posts(b)[0], posts(b)[1] = posts(b)[1], posts(b)[0] }, false},
		"more than asked for": {func(b map[string]any) {
			b["data"] = manyPosts(posts(b)[0].(map[string]any), ConversationPostsSize+1)
		}, false},
		"as many as asked for": {func(b map[string]any) { b["data"] = manyPosts(posts(b)[0].(map[string]any), ConversationPostsSize) }, true},
		// The newest page has nothing newer.
		"not the newest": {func(b map[string]any) { b["meta"].(map[string]any)["newer"] = true }, false},
	} {
		srv := serveRecorded(t, postsGroup, "ok", c.edit)
		gw, scope, ns := meetingsGateway(t, srv)
		r := result(t, run(gw.Read(context.Background(), scope.Begin(Conversation, postsKey(ns, orgA, talk), queue.User)))).(ConversationPostsResult)
		if r.Answer.OK() != c.ok || !c.ok && (r.Answer.Class != transport.Protocol || len(r.Posts.Data) != 0) {
			t.Errorf("%s: %v %q, %d posts", name, r.Answer.Class, r.Answer.Message, len(r.Posts.Data))
		}
	}
}

// A page beside a post held: older ones up to it, newer ones from it on, as
// many as were asked for. What stands on the wrong side is a contradiction,
// and so is a page without posts that names newer ones: reading on would ask
// the same again.
func TestThePostsBesideOneHeld(t *testing.T) {
	meta := func(b map[string]any) map[string]any { return b["meta"].(map[string]any) }
	beside := func(before, after int) func(k *cache.Key) {
		return func(k *cache.Key) {
			k.PostsBefore, k.PostsAfter = before, after
			if after > 0 {
				k.PostsPerPage = ConversationNewerSize
			}
		}
	}
	for name, c := range map[string]struct {
		recorded string
		key      func(k *cache.Key)
		edit     func(b map[string]any)
		sent     string
		rows     int
		ok       bool
	}{
		"before":                      {"ok_before", beside(3, 0), nil, "?before=3&per_page=30", 1, true},
		"before, up to it":            {"ok_before", beside(2, 0), nil, "?before=2&per_page=30", 0, false},
		"after":                       {"ok_after", beside(0, 2), nil, "?after=2&per_page=100", 2, true},
		"after, from it":              {"ok_after", beside(0, 3), nil, "?after=3&per_page=100", 0, false},
		"nothing after":               {"ok_after_nothing", beside(0, 4), nil, "?after=4&per_page=100", 0, true},
		"after, and more behind them": {"ok_after", beside(0, 2), func(b map[string]any) { meta(b)["newer"] = true }, "?after=2&per_page=100", 2, true},
		"nothing before, and older":   {"ok_after_nothing", beside(3, 0), func(b map[string]any) { meta(b)["older"] = true }, "?before=3&per_page=30", 0, false},
		"nothing before":              {"ok_after_nothing", beside(3, 0), func(b map[string]any) { meta(b)["older"] = false }, "?before=3&per_page=30", 0, true},
		"nothing after, and more":     {"ok_after_nothing", beside(0, 4), func(b map[string]any) { meta(b)["newer"] = true }, "?after=4&per_page=100", 0, false},
	} {
		srv := serveRecorded(t, postsGroup, c.recorded, c.edit)
		gw, scope, ns := meetingsGateway(t, srv)
		key := postsKey(ns, orgA, talk)
		c.key(&key)
		r := result(t, run(gw.Read(context.Background(), scope.Begin(Conversation, key, queue.User)))).(ConversationPostsResult)
		if r.Answer.OK() != c.ok || len(r.Posts.Data) != c.rows || !c.ok && r.Answer.Class != transport.Protocol {
			t.Errorf("%s: %v %q, %d posts", name, r.Answer.Class, r.Answer.Message, len(r.Posts.Data))
		}
		if got := srv.requests(); len(got) != 1 || got[0] != "GET /api/v1/conversations/"+talk+"/posts"+c.sent {
			t.Errorf("%s: sent %q", name, got)
		}
		// Accepted, it is not filed: a full memory loses no entry to it.
		store := cache.NewStore()
		for page := range cache.MaxEntries {
			store.Apply(conversationsKey(ns, orgA, page+1), cache.Replace, []byte(`{}`), time.Now())
		}
		if d, ok := scope.Receive(store, r, time.Now()); c.ok && (!ok || d != cache.Replace) {
			t.Errorf("%s: %v %v", name, d, ok)
		}
		if _, ok := store.Get(key); ok {
			t.Errorf("%s: filed", name)
		}
		if _, ok := store.Get(conversationsKey(ns, orgA, 1)); !ok {
			t.Errorf("%s: the oldest entry went", name)
		}
	}
}

// manyPosts are n posts made from one, in their order.
func manyPosts(post map[string]any, n int) []any {
	out := make([]any, n)
	for i := range out {
		p := maps.Clone(post)
		p["id"], p["position"] = "p"+string(rune('A'+i)), i+1
		out[i] = p
	}
	return out
}

func TestAConversationTicketOutsideItsShapeSendsNothing(t *testing.T) {
	srv := serveRecorded(t, conversationGroup, "ok", nil)
	gw, scope, ns := meetingsGateway(t, srv)
	for name, c := range map[string]struct {
		area Area
		edit func(k *cache.Key)
	}{
		"no conversation": {Conversation, func(k *cache.Key) { k.Ticket = "" }},
		"nobody's":        {Conversation, func(k *cache.Key) { k.Organisation = "" }},
		"a page":          {Conversation, func(k *cache.Key) { k.Page = 1 }},
		"of a project":    {Conversation, func(k *cache.Key) { k.Project = website }},
		"another size":    {Conversation, func(k *cache.Key) { k.PostsPerPage++ }},
		"a page of posts": {Conversation, func(k *cache.Key) { k.PostsPage = 1 }},
		"both sides":      {Conversation, func(k *cache.Key) { k.PostsBefore, k.PostsAfter = 3, 1 }},
		"both, as after":  {Conversation, func(k *cache.Key) { k.PostsBefore, k.PostsAfter, k.PostsPerPage = 3, 1, ConversationNewerSize }},
		"before nothing":  {Conversation, func(k *cache.Key) { k.PostsBefore = -1 }},
		"after nothing":   {Conversation, func(k *cache.Key) { k.PostsAfter, k.PostsPerPage = -1, ConversationNewerSize }},
		"a small after":   {Conversation, func(k *cache.Key) { k.PostsAfter = 3 }},
		"a large before":  {Conversation, func(k *cache.Key) { k.PostsBefore, k.PostsPerPage = 3, ConversationNewerSize }},
		"another area":    {Conversations, func(*cache.Key) {}},
	} {
		for _, k := range []cache.Key{conversationKey(ns, orgA, talk), postsKey(ns, orgA, talk)} {
			c.edit(&k)
			ticket := scope.Begin(c.area, k, queue.User)
			r := result(t, run(gw.Read(context.Background(), ticket)))
			if h := r.(Received).Header(); h.Answer.Class != transport.InvalidInput || CheckReadTicket(ticket) == nil {
				t.Errorf("%s: %s: %v %q", k.Operation, name, h.Answer.Class, h.Answer.Message)
			}
		}
	}
	for _, k := range []cache.Key{conversationKey(ns, orgA, talk), postsKey(ns, orgA, talk)} {
		if err := CheckReadTicket(scope.Begin(Conversation, k, queue.User)); err != nil {
			t.Fatal(err)
		}
	}
	// Called on its own, each read refuses a ticket of the other's operation.
	if r := result(t, run(gw.Conversation(context.Background(), scope.Begin(Conversation, postsKey(ns, orgA, talk), queue.User)))); r.(ConversationResult).Answer.Class != transport.InvalidInput {
		t.Error("the conversation was read with the key of its posts")
	}
	if r := result(t, run(gw.ConversationPosts(context.Background(), scope.Begin(Conversation, conversationKey(ns, orgA, talk), queue.User)))); r.(ConversationPostsResult).Answer.Class != transport.InvalidInput {
		t.Error("the posts were read with the key of the conversation")
	}
	if got := srv.requests(); len(got) != 0 {
		t.Fatalf("sent %q", got)
	}
}

// A conversation gone or out of reach is removed, and only it: the list it was
// picked from stays, and another conversation.
func TestAConversationOutOfReachIsRemovedAndTheListStays(t *testing.T) {
	srv := serveRecorded(t, conversationGroup, "not_found", nil)
	gw, scope, ns := meetingsGateway(t, srv)
	store := cache.NewStore()
	list, other, key := conversationsKey(ns, orgA, 1), conversationKey(ns, orgA, login), conversationKey(ns, orgA, talk)
	// Every page of its posts is of one resource, so a removal takes them all.
	newest, older := postsKey(ns, orgA, talk), postsKey(ns, orgA, talk)
	older.PostsBefore = 41
	if newest.Resource() != older.Resource() {
		t.Error("an older page of posts is another resource")
	}
	for _, k := range []cache.Key{list, other, key} {
		store.Apply(k, cache.Replace, []byte(`{}`), time.Now())
	}
	r := result(t, run(gw.Read(context.Background(), scope.Begin(Conversation, key, queue.User)))).(ConversationResult)
	if d, ok := scope.Receive(store, r, time.Now()); !ok || d != cache.Remove {
		t.Fatalf("%v %v", d, ok)
	}
	if _, ok := store.Get(key); ok {
		t.Fatal("the conversation stayed")
	}
	for _, k := range []cache.Key{list, other} {
		if _, ok := store.Get(k); !ok {
			t.Fatalf("%s went with the conversation", k)
		}
	}
	// Not found for a page beside a post is filed, though the page itself
	// would not be: the newest page goes with it.
	srv = serveRecorded(t, postsGroup, "not_found", nil)
	gw, scope, ns = meetingsGateway(t, srv)
	newest, older = postsKey(ns, orgA, talk), postsKey(ns, orgA, talk)
	older.PostsBefore = 41
	store.Apply(newest, cache.Replace, []byte(`{}`), time.Now())
	pr := result(t, run(gw.Read(context.Background(), scope.Begin(Conversation, older, queue.User)))).(ConversationPostsResult)
	if d, ok := scope.Receive(store, pr, time.Now()); !ok || d != cache.Remove {
		t.Fatalf("the older page: %v %v", d, ok)
	}
	if _, ok := store.Get(newest); ok {
		t.Fatal("the newest page stayed")
	}
}
