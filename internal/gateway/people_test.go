package gateway

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/cache"
	"github.com/lalabase/lalabase-cli/internal/features"
	"github.com/lalabase/lalabase-cli/internal/queue"
	"github.com/lalabase/lalabase-cli/internal/transport"
)

// P1: the people of all organisations, read over REST alone and filed only
// through Scope.Receive. The contract records no answer of this route yet
// (internal/api has the form).

func peoplePage(page, perPage, total int) []byte {
	return fmt.Appendf(nil, `{"data":[{"id":"%[1]s:member:m1","name":"Anna Albers","kind":"member","function":null,"department":null,"company":null,"last_contact":null,`+
		`"sources":[{"organisation":{"id":"%[1]s","name":"Nordlicht GmbH"}}]}],"meta":{"page":%d,"per_page":%d,"total":%d,"organisations":[{"id":"%[1]s","name":"Nordlicht GmbH"}]}}`,
		orgA, page, perPage, total)
}

func peopleKey(ns cache.Namespace, q string, page int) cache.Key {
	k := ns.Key(api.PeopleRESTSpec.Name)
	k.Global, k.Query, k.Page, k.PerPage = true, q, page, PeoplePageSize
	return k
}

func TestAPageOfPeopleIsReadOverRESTAndFiledThroughTheScope(t *testing.T) {
	srv := serveAnswer(t, 200, peoplePage(1, PeoplePageSize, 1))
	gw, scope, ns := meetingsGateway(t, srv)
	key := peopleKey(ns, "alb", 1)
	ticket := scope.Begin(People, key, queue.User)
	r := result(t, run(gw.Read(context.Background(), ticket))).(PeopleResult)
	if ticket.Way != features.REST || !r.Answer.OK() || len(r.Page.Data) != 1 || r.Page.Data[0].Name != "Anna Albers" {
		t.Fatalf("via %v, %v %q %+v", ticket.Way, r.Answer.Class, r.Answer.Message, r.Page)
	}
	if got := srv.requests(); len(got) != 1 || got[0] != "GET /api/v1/people?page=1&per_page=25&q=alb" {
		t.Fatalf("sent %q", got)
	}
	store := cache.NewStore()
	if d, ok := scope.Receive(store, r, time.Now()); !ok || d != cache.Replace {
		t.Fatalf("%v %v", d, ok)
	}
	if _, ok := store.Get(key); !ok {
		t.Fatal("nothing filed")
	}
}

func TestAPageOfPeopleThatAnswersAnotherQuestionIsRefused(t *testing.T) {
	for name, body := range map[string][]byte{
		"another page":  peoplePage(2, PeoplePageSize, 60),
		"another size":  peoplePage(1, 50, 1),
		"a short total": peoplePage(1, PeoplePageSize, 0),
	} {
		gw, scope, ns := meetingsGateway(t, serveAnswer(t, 200, body))
		r := result(t, run(gw.Read(context.Background(), scope.Begin(People, peopleKey(ns, "", 1), queue.User)))).(PeopleResult)
		if r.Answer.Class != transport.Protocol || len(r.Page.Data) != 0 {
			t.Errorf("%s: %v %q", name, r.Answer.Class, r.Answer.Message)
		}
	}
}

func TestAPeopleTicketOutsideItsShapeSendsNothing(t *testing.T) {
	srv := serveAnswer(t, 200, peoplePage(1, PeoplePageSize, 1))
	gw, scope, ns := meetingsGateway(t, srv)
	for name, c := range map[string]struct {
		area Area
		edit func(k *cache.Key)
	}{
		"an organisation": {People, func(k *cache.Key) { k.Global, k.Organisation = false, orgA }},
		"not global":      {People, func(k *cache.Key) { k.Global = false }},
		"a project":       {People, func(k *cache.Key) { k.Project = "p1" }},
		"a ticket":        {People, func(k *cache.Key) { k.Ticket = "t1" }},
		"page 0":          {People, func(k *cache.Key) { k.Page = 0 }},
		"another size":    {People, func(k *cache.Key) { k.PerPage = 50 }},
		"a status":        {People, func(k *cache.Key) { k.Status = "new" }},
		"a page of posts": {People, func(k *cache.Key) { k.PostsPage = 1 }},
		"another area":    {Meetings, func(*cache.Key) {}},
	} {
		k := peopleKey(ns, "", 1)
		c.edit(&k)
		r := result(t, run(gw.Read(context.Background(), scope.Begin(c.area, k, queue.User))))
		if h := r.(Received).Header(); h.Answer.Class != transport.InvalidInput {
			t.Errorf("%s: %v %q", name, h.Answer.Class, h.Answer.Message)
		}
	}
	if got := srv.requests(); len(got) != 0 {
		t.Fatalf("sent %q", got)
	}
}

// P2: the card of one person, asked for with the id of the row.

const personID = orgA + ":member:m1"

func personCard(org, entry string) []byte {
	return fmt.Appendf(nil, `{"data":{"id":"%[1]s:%[2]s","name":"Anna Albers","kind":"member","fields":[],"last_contact":null,`+
		`"sources":[{"id":"%[2]s","notes":null,"organisation":{"id":"%[1]s","name":"Nordlicht GmbH"}}]}}`, org, entry)
}

func personKey(ns cache.Namespace) cache.Key {
	k := ns.Key(api.PersonRESTSpec.Name)
	k.Organisation, k.Ticket = orgA, personID
	return k
}

func TestAPersonIsReadOverRESTAndFiledThroughTheScope(t *testing.T) {
	srv := serveAnswer(t, 200, personCard(orgA, "member:m1"))
	gw, scope, ns := meetingsGateway(t, srv)
	ticket := scope.Begin(Person, personKey(ns), queue.User)
	r := result(t, run(gw.Read(context.Background(), ticket))).(PersonResult)
	if ticket.Way != features.REST || !r.Answer.OK() || r.Person.Name != "Anna Albers" {
		t.Fatalf("via %v, %v %q %+v", ticket.Way, r.Answer.Class, r.Answer.Message, r.Person)
	}
	if got := srv.requests(); len(got) != 1 || got[0] != "GET /api/v1/people/"+personID {
		t.Fatalf("sent %q", got)
	}
	store := cache.NewStore()
	if d, ok := scope.Receive(store, r, time.Now()); !ok || d != cache.Replace {
		t.Fatalf("%v %v", d, ok)
	}
	if _, ok := store.Get(personKey(ns)); !ok {
		t.Fatal("nothing filed")
	}

	gw, scope, ns = meetingsGateway(t, serveAnswer(t, 200, personCard(orgA, "member:m2")))
	r = result(t, run(gw.Read(context.Background(), scope.Begin(Person, personKey(ns), queue.User)))).(PersonResult)
	if r.Answer.Class != transport.Protocol || r.Person.Name != "" {
		t.Fatalf("another person: %v %+v", r.Answer.Class, r.Person)
	}
}

func TestAPersonTicketOutsideItsShapeSendsNothing(t *testing.T) {
	srv := serveAnswer(t, 200, personCard(orgA, "member:m1"))
	gw, scope, ns := meetingsGateway(t, srv)
	for name, c := range map[string]struct {
		area Area
		edit func(k *cache.Key)
	}{
		"nobody":               {Person, func(k *cache.Key) { k.Ticket = "" }},
		"a project":            {Person, func(k *cache.Key) { k.Project = website }},
		"a page":               {Person, func(k *cache.Key) { k.Page = 1 }},
		"a search":             {Person, func(k *cache.Key) { k.Query = "a" }},
		"a status":             {Person, func(k *cache.Key) { k.Status = "new" }},
		"a page of posts":      {Person, func(k *cache.Key) { k.PostsPage = 1 }},
		"all of them":          {Person, func(k *cache.Key) { k.Global = true }},
		"another organisation": {Person, func(k *cache.Key) { k.Organisation = website }},
		"another area":         {People, func(*cache.Key) {}},
	} {
		k := personKey(ns)
		c.edit(&k)
		r := result(t, run(gw.Read(context.Background(), scope.Begin(c.area, k, queue.User))))
		if h := r.(Received).Header(); h.Answer.Class != transport.InvalidInput {
			t.Errorf("%s: %v %q", name, h.Answer.Class, h.Answer.Message)
		}
	}
	if got := srv.requests(); len(got) != 0 {
		t.Fatalf("sent %q", got)
	}
}
