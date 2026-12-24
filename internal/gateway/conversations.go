package gateway

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/cache"
	"github.com/lalabase/lalabase-cli/internal/queue"
	"github.com/lalabase/lalabase-cli/internal/transport"
)

// The conversations of the person (N1): read over REST alone, a page of
// ConversationPageSize rows of one organisation or of all, checked against
// the question before the model sees them. The memory keeps them, the disk
// never does (api.Spec.MemoryOnly).

// ConversationsResult is one waiter's page of the person's conversations.
type ConversationsResult struct {
	Ticket
	Page   api.ConversationPage
	Answer transport.Answer
	Flight queue.Flight
}

func (r ConversationsResult) Header() Result {
	return Result{Ticket: r.Ticket, Answer: r.Answer, Flight: r.Flight}
}

// Conversations reads the page of conversations t names.
func (g *Gateway) Conversations(ctx context.Context, t Ticket) tea.Cmd {
	if err := CheckConversationsTicket(t); err != nil {
		return func() tea.Msg { return ConversationsResult{Ticket: t, Answer: refusedTicket(err)} }
	}
	query := api.ConversationQuery{OrganisationID: t.Key.Organisation, Page: t.Key.Page, PerPage: t.Key.PerPage}
	return shared(g, ctx, t, "gateway: conversations", func(shared context.Context) transport.Answer {
		return g.src.ConversationsRESTAnswer(shared, query)
	}, func(ans transport.Answer, flight queue.Flight) ConversationsResult {
		page, ans := api.DecodeConversationsREST(ans)
		if ans.OK() {
			if err := CheckConversationsPage(t.Key, page); err != nil {
				page, ans = api.ConversationPage{}, contradiction(ans, err)
			}
		}
		return ConversationsResult{Ticket: t, Page: page, Answer: ans, Flight: flight}
	})
}

// CheckConversationsTicket: the conversations of one organisation or of
// all, a page above zero of ConversationPageSize rows, no other option, in
// their own area; those of all also in the chooser's (Organisations), whose
// counts they carry.
func CheckConversationsTicket(t Ticket) error {
	k := t.Key
	switch {
	case k.Operation != api.ConversationsRESTSpec.Name:
		return fmt.Errorf("conversations: a ticket of %q", k.Operation)
	case k.Global == (k.Organisation != ""):
		return errors.New("conversations: a key that is neither global nor of one organisation")
	case k.Page <= 0:
		return errors.New("conversations: a page below 1")
	case k.PerPage != ConversationPageSize:
		return fmt.Errorf("conversations: a page size of %d, not %d", k.PerPage, ConversationPageSize)
	case k.Project != "" || k.Status != "" || k.Query != "" || k.Ticket != "" ||
		k.PostsPage != 0 || k.PostsPerPage != 0 || k.Newest || k.AttachmentsPage != 0 || k.FullText || k.Post != "":
		return errors.New("conversations: an option the read does not have")
	case t.Area != Conversations && (t.Area != Organisations || !k.Global):
		return errors.New("conversations: another area")
	}
	return nil
}

// CheckConversationsPage: the page is the one asked for, of the size asked
// for, and of one organisation when the key names one
// (api.CheckConversationPage for the rest). A page past the end is answered
// with the last one, which is the answer to that question: its counts say
// so.
func CheckConversationsPage(k cache.Key, p api.ConversationPage) error {
	if err := api.CheckConversationPage(p); err != nil {
		return err
	}
	m := p.Meta
	if m.PerPage != k.PerPage {
		return fmt.Errorf("conversations: a page size of %d answered for %d", m.PerPage, k.PerPage)
	}
	if last := max(1, (m.Total+m.PerPage-1)/m.PerPage); m.Page != k.Page && (k.Page <= last || m.Page != last) {
		return fmt.Errorf("conversations: page %d answered for page %d", m.Page, k.Page)
	}
	if k.Organisation == "" {
		return nil
	}
	for i, row := range p.Data {
		if row.Organisation.ID != k.Organisation {
			return fmt.Errorf("conversations: data[%d] belongs to another organisation", i)
		}
	}
	for i, c := range m.ByOrganisation {
		if c.ID != k.Organisation {
			return fmt.Errorf("conversations: meta.by_organisation[%d] counts another organisation", i)
		}
	}
	return nil
}
