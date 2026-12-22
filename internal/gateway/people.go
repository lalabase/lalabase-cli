package gateway

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/cache"
	"github.com/gboyke/lalabase-cli/internal/queue"
	"github.com/gboyke/lalabase-cli/internal/transport"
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
