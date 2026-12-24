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

// The meetings of a project (K7a): read over REST alone, a page of
// MeetingPageSize rows with a search or none, checked against the question
// before the model sees them. The memory keeps them, the disk never does
// (cache.WithMemoryOnly, set where the model builds its store).

// MeetingsResult is one waiter's page of a project's meetings.
type MeetingsResult struct {
	Ticket
	Page   api.MeetingPage
	Answer transport.Answer
	Flight queue.Flight
}

func (r MeetingsResult) Header() Result {
	return Result{Ticket: r.Ticket, Answer: r.Answer, Flight: r.Flight}
}

// MeetingsQuery is the request for a meetings key: everything sent comes
// from the key.
func MeetingsQuery(k cache.Key) api.MeetingQuery {
	return api.MeetingQuery{ProjectID: k.Project, Q: k.Query, Page: k.Page, PerPage: k.PerPage}
}

// Meetings reads the page of a project's meetings t names.
func (g *Gateway) Meetings(ctx context.Context, t Ticket) tea.Cmd {
	if err := CheckMeetingsTicket(t); err != nil {
		return func() tea.Msg { return MeetingsResult{Ticket: t, Answer: refusedTicket(err)} }
	}
	query := MeetingsQuery(t.Key)
	return shared(g, ctx, t, "gateway: meetings", func(shared context.Context) transport.Answer {
		return g.src.MeetingsRESTAnswer(shared, query)
	}, func(ans transport.Answer, flight queue.Flight) MeetingsResult {
		page, ans := api.DecodeMeetingsREST(ans)
		if ans.OK() {
			if err := CheckMeetingsPage(t.Key, page); err != nil {
				page, ans = api.MeetingPage{}, contradiction(ans, err)
			}
		}
		return MeetingsResult{Ticket: t, Page: page, Answer: ans, Flight: flight}
	})
}

// CheckMeetingsTicket: one project's meetings, a page above zero of
// MeetingPageSize rows, a search or none, in their own area.
func CheckMeetingsTicket(t Ticket) error {
	k := t.Key
	switch {
	case k.Operation != api.MeetingsRESTSpec.Name:
		return fmt.Errorf("meetings: a ticket of %q", k.Operation)
	case k.Project == "":
		return errors.New("meetings: no project")
	case k.Page <= 0:
		return errors.New("meetings: a page below 1")
	case k.PerPage != MeetingPageSize:
		return fmt.Errorf("meetings: a page size of %d, not %d", k.PerPage, MeetingPageSize)
	case k.Organisation != "" || k.Global || k.Status != "" || k.Ticket != "" ||
		k.PostsPage != 0 || k.PostsPerPage != 0 || k.Newest || k.AttachmentsPage != 0 || k.FullText || k.Post != "":
		return errors.New("meetings: an option the read does not have")
	case t.Area != Meetings:
		return errors.New("meetings: another area")
	}
	return nil
}

// CheckMeetingsPage: the page is the one asked for, of the size asked
// for, every row a meeting of the project asked about (api.CheckMeetingPage
// for the rest).
func CheckMeetingsPage(k cache.Key, p api.MeetingPage) error {
	if err := checkMeetingsMeta(k, p); err != nil {
		return err
	}
	for i, row := range p.Data {
		if row.ProjectID != k.Project {
			return fmt.Errorf("meetings: data[%d] is a meeting of another project", i)
		}
	}
	return nil
}

// checkMeetingsMeta: the page is the one asked for, of the size asked for,
// and agrees with itself.
func checkMeetingsMeta(k cache.Key, p api.MeetingPage) error {
	if err := api.CheckMeetingPage(p); err != nil {
		return err
	}
	if p.Meta.Page != k.Page {
		return fmt.Errorf("meetings: page %d answered for page %d", p.Meta.Page, k.Page)
	}
	if p.Meta.PerPage != k.PerPage {
		return fmt.Errorf("meetings: a page size of %d answered for %d", p.Meta.PerPage, k.PerPage)
	}
	return nil
}

// OrganisationMeetingsResult is one waiter's count of the meetings an
// organisation has (K7e). Total is 0 unless Answer is an object.
type OrganisationMeetingsResult struct {
	Ticket
	Total  int
	Answer transport.Answer
	Flight queue.Flight
}

func (r OrganisationMeetingsResult) Header() Result {
	return Result{Ticket: r.Ticket, Answer: r.Answer, Flight: r.Flight}
}

// OrganisationMeetings reads how many meetings the organisation t names has.
func (g *Gateway) OrganisationMeetings(ctx context.Context, t Ticket) tea.Cmd {
	if err := CheckOrganisationMeetingsTicket(t); err != nil {
		return func() tea.Msg { return OrganisationMeetingsResult{Ticket: t, Answer: refusedTicket(err)} }
	}
	k := t.Key
	return shared(g, ctx, t, "gateway: organisation meetings", func(shared context.Context) transport.Answer {
		return g.src.OrganisationMeetingsRESTAnswer(shared, k.Organisation, k.Page, k.PerPage)
	}, func(ans transport.Answer, flight queue.Flight) OrganisationMeetingsResult {
		page, ans := api.DecodeOrganisationMeetingsREST(ans)
		if ans.OK() {
			if err := checkMeetingsMeta(k, page); err != nil {
				page, ans = api.MeetingPage{}, contradiction(ans, err)
			}
		}
		return OrganisationMeetingsResult{Ticket: t, Total: page.Meta.Total, Answer: ans, Flight: flight}
	})
}

// CheckOrganisationMeetingsTicket: page 1 of one organisation's meetings, of
// OrganisationMeetingsSize rows, no option, in the chooser's area.
func CheckOrganisationMeetingsTicket(t Ticket) error {
	k := t.Key
	want := k.Resource()
	want.Page, want.PerPage = 1, OrganisationMeetingsSize
	switch {
	case k.Operation != api.OrganisationMeetingsRESTSpec.Name:
		return fmt.Errorf("organisation meetings: a ticket of %q", k.Operation)
	case k.Organisation == "" || k.Global || k.Project != "" || k.Ticket != "":
		return errors.New("organisation meetings: not one organisation")
	case k != want || k.Status != "":
		return errors.New("organisation meetings: an option the read does not have")
	case t.Area != Organisations:
		return errors.New("organisation meetings: another area")
	}
	return nil
}

// MeetingResult is one waiter's meeting, whole (K7b).
type MeetingResult struct {
	Ticket
	Meeting api.Meeting
	Answer  transport.Answer
	Flight  queue.Flight
}

func (r MeetingResult) Header() Result {
	return Result{Ticket: r.Ticket, Answer: r.Answer, Flight: r.Flight}
}

// Meeting reads the meeting t names, the one id of its key.
func (g *Gateway) Meeting(ctx context.Context, t Ticket) tea.Cmd {
	if err := CheckMeetingTicket(t); err != nil {
		return func() tea.Msg { return MeetingResult{Ticket: t, Answer: refusedTicket(err)} }
	}
	id := t.Key.Ticket
	return shared(g, ctx, t, "gateway: meeting", func(shared context.Context) transport.Answer {
		return g.src.MeetingRESTAnswer(shared, id)
	}, func(ans transport.Answer, flight queue.Flight) MeetingResult {
		m, ans := api.DecodeMeetingREST(ans)
		if ans.OK() {
			if err := CheckMeeting(t.Key, m); err != nil {
				m, ans = api.Meeting{}, contradiction(ans, err)
			}
		}
		return MeetingResult{Ticket: t, Meeting: m, Answer: ans, Flight: flight}
	})
}

// CheckMeetingTicket: one meeting of one project, its id in the key's
// Ticket, no other option, in its own area.
func CheckMeetingTicket(t Ticket) error {
	k := t.Key
	switch {
	case k.Operation != api.MeetingRESTSpec.Name:
		return fmt.Errorf("meeting: a ticket of %q", k.Operation)
	case k.Project == "" || k.Ticket == "":
		return errors.New("meeting: no project or no meeting")
	case k.Organisation != "" || k.Global || k.Status != "" || k.Query != "" || k.Page != 0 || k.PerPage != 0 ||
		k.PostsPage != 0 || k.PostsPerPage != 0 || k.Newest || k.AttachmentsPage != 0 || k.FullText || k.Post != "":
		return errors.New("meeting: an option the read does not have")
	case t.Area != Meeting:
		return errors.New("meeting: another area")
	}
	return nil
}

// CheckMeeting: the meeting is the one asked for, of the project asked
// about (api.CheckMeeting for the rest).
func CheckMeeting(k cache.Key, m api.Meeting) error {
	if err := api.CheckMeeting(m); err != nil {
		return err
	}
	if m.ID != k.Ticket {
		return errors.New("meeting: another meeting answered")
	}
	if m.ProjectID != k.Project {
		return errors.New("meeting: a meeting of another project")
	}
	return nil
}
