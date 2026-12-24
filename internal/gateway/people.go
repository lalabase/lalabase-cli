package gateway

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/cache"
	"github.com/lalabase/lalabase-cli/internal/queue"
	"github.com/lalabase/lalabase-cli/internal/transport"
)

// The people of all organisations (P1): read over REST alone, a page of
// PeoplePageSize rows with a search or none, checked against the question
// before the model sees them. The memory keeps them, the disk never does
// (api.Spec.MemoryOnly).

// PeopleResult is one waiter's page of the people.
type PeopleResult struct {
	Ticket
	Page   api.PeoplePage
	Answer transport.Answer
	Flight queue.Flight
}

func (r PeopleResult) Header() Result {
	return Result{Ticket: r.Ticket, Answer: r.Answer, Flight: r.Flight}
}

// People reads the page of people t names.
func (g *Gateway) People(ctx context.Context, t Ticket) tea.Cmd {
	if err := CheckPeopleTicket(t); err != nil {
		return func() tea.Msg { return PeopleResult{Ticket: t, Answer: refusedTicket(err)} }
	}
	query := api.PeopleQuery{Q: t.Key.Query, Page: t.Key.Page, PerPage: t.Key.PerPage}
	return shared(g, ctx, t, "gateway: people", func(shared context.Context) transport.Answer {
		return g.src.PeopleRESTAnswer(shared, query)
	}, func(ans transport.Answer, flight queue.Flight) PeopleResult {
		page, ans := api.DecodePeopleREST(ans)
		if ans.OK() {
			if err := CheckPeoplePage(t.Key, page); err != nil {
				page, ans = api.PeoplePage{}, contradiction(ans, err)
			}
		}
		return PeopleResult{Ticket: t, Page: page, Answer: ans, Flight: flight}
	})
}

// CheckPeopleTicket: the people of all organisations, a page above zero of
// PeoplePageSize rows, a search or none, in their own area.
func CheckPeopleTicket(t Ticket) error {
	k := t.Key
	want := k.Resource()
	want.Query, want.Page, want.PerPage, want.Status = k.Query, k.Page, PeoplePageSize, ""
	switch {
	case k.Operation != api.PeopleRESTSpec.Name:
		return fmt.Errorf("people: a ticket of %q", k.Operation)
	case !k.Global || k.Organisation != "" || k.Project != "" || k.Ticket != "":
		return errors.New("people: not those of all organisations")
	case k.Page <= 0:
		return errors.New("people: a page below 1")
	case k != want:
		return errors.New("people: an option the read does not have")
	case t.Area != People:
		return errors.New("people: another area")
	}
	return nil
}

// CheckPeoplePage: the page is the one asked for, of the size asked for
// (api.CheckPeoplePage for the rest).
func CheckPeoplePage(k cache.Key, p api.PeoplePage) error {
	if err := api.CheckPeoplePage(p); err != nil {
		return err
	}
	if p.Meta.Page != k.Page || p.Meta.PerPage != k.PerPage {
		return fmt.Errorf("people: page %d of %d rows answered for page %d of %d", p.Meta.Page, p.Meta.PerPage, k.Page, k.PerPage)
	}
	return nil
}

// PersonResult is one waiter's person, the whole card (P2).
type PersonResult struct {
	Ticket
	Person api.Person
	Answer transport.Answer
	Flight queue.Flight
}

func (r PersonResult) Header() Result {
	return Result{Ticket: r.Ticket, Answer: r.Answer, Flight: r.Flight}
}

// Person reads the person t names, the one id of its key.
func (g *Gateway) Person(ctx context.Context, t Ticket) tea.Cmd {
	if err := CheckPersonTicket(t); err != nil {
		return func() tea.Msg { return PersonResult{Ticket: t, Answer: refusedTicket(err)} }
	}
	id := t.Key.Ticket
	return shared(g, ctx, t, "gateway: person", func(shared context.Context) transport.Answer {
		return g.src.PersonRESTAnswer(shared, id)
	}, func(ans transport.Answer, flight queue.Flight) PersonResult {
		p, ans := api.DecodePersonREST(ans)
		if ans.OK() {
			if err := api.CheckPerson(id, p); err != nil {
				p, ans = api.Person{}, contradiction(ans, err)
			}
		}
		return PersonResult{Ticket: t, Person: p, Answer: ans, Flight: flight}
	})
}

// CheckPersonTicket: one person, their id in the key's Ticket beside the
// organisation it names first, no other option, in its own area.
func CheckPersonTicket(t Ticket) error {
	k := t.Key
	org, _, _ := strings.Cut(k.Ticket, ":")
	want := k.Namespace().Key(api.PersonRESTSpec.Name)
	want.Organisation, want.Ticket = org, k.Ticket
	switch {
	case k.Operation != api.PersonRESTSpec.Name:
		return fmt.Errorf("person: a ticket of %q", k.Operation)
	case k.Organisation == "" || k.Ticket == "":
		return errors.New("person: no organisation or no person")
	case k != want:
		return errors.New("person: an option the read does not have")
	case t.Area != Person:
		return errors.New("person: another area")
	}
	return nil
}
