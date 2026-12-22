package api

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"github.com/gboyke/lalabase-cli/internal/transport"
)

// Meetings over REST (K7a, the core's R8): a project's meetings, newest
// first, page by page, with a search. There is no tool for them: the
// feature has the REST way alone. Every text of a meeting is foreign and
// cleaned where it is shown.

// MeetingsRESTSpec is the meeting list of a project. A meeting may have no
// duration, and its creator may be gone (no name).
var MeetingsRESTSpec = Spec{
	Name: "GET /api/v1/projects/:project_id/meetings", Path: "/api/v1/projects/:project_id/meetings",
	Required: []string{
		"data[].id", "data[].project_id", "data[].title", "data[].occurred_at", "data[].duration_minutes?",
		"data[].creator.id", "data[].creator.name?",
		"meta.page", "meta.per_page", "meta.total",
	},
	MemoryOnly: true,
}

// MeetingRESTSpec is one meeting, whole (K7b): the row's fields, the
// participants, the summary (Markdown, shown as written), the notes and
// the transcript, never cut. A meeting may have no summary, notes or
// transcript, and a participant no name.
var MeetingRESTSpec = Spec{
	Name: "GET /api/v1/meetings/:id", Path: "/api/v1/meetings/:id",
	Required: []string{
		"data.id", "data.project_id", "data.title", "data.occurred_at", "data.duration_minutes?",
		"data.creator.id", "data.creator.name?", "data.participants[].display_name?",
		"data.generated_summary?", "data.notes?", "data.transcript?", "data.updated_at",
	},
	MemoryOnly: true,
}

// OrganisationMeetingsRESTSpec is the meeting list of an organisation across
// its projects (K7e, the core's API 1.28.0), read for how many there are: the
// rows are shown nowhere, so nothing of them but their id is relied on.
var OrganisationMeetingsRESTSpec = Spec{
	Name: "GET /api/v1/organisations/:organisation_id/meetings", Path: "/api/v1/organisations/:organisation_id/meetings",
	Required:   []string{"data[].id", "meta.page", "meta.per_page", "meta.total"},
	MemoryOnly: true,
}

// MeetingRow is one meeting of a list.
type MeetingRow struct {
	ID              string `json:"id"`
	ProjectID       string `json:"project_id"`
	Title           string `json:"title"`
	OccurredAt      string `json:"occurred_at"`
	DurationMinutes *int   `json:"duration_minutes"`
	Creator         struct {
		ID   string  `json:"id"`
		Name *string `json:"name"`
	} `json:"creator"`
}

// MeetingPage is one page of a project's meetings.
type MeetingPage struct {
	Data []MeetingRow `json:"data"`
	Meta struct {
		Page    int `json:"page"`
		PerPage int `json:"per_page"`
		Total   int `json:"total"`
	} `json:"meta"`
}

// MeetingQuery is the read of a page of a project's meetings: a search or
// none, a page and its size or the server's.
type MeetingQuery struct {
	ProjectID, Q  string
	Page, PerPage int
}

// MeetingsRESTAnswer sends the read of a meeting list and returns the
// answer undecoded (DecodeMeetingsREST). A blank search and an unset page
// are not sent.
func (a *API) MeetingsRESTAnswer(ctx context.Context, q MeetingQuery) transport.Answer {
	project, ok := segment(q.ProjectID)
	if !ok {
		return noSegment(MeetingsRESTSpec, "project")
	}
	query := url.Values{}
	if q.Q != "" {
		query.Set("q", q.Q)
	}
	if q.Page > 0 {
		query.Set("page", strconv.Itoa(q.Page))
	}
	if q.PerPage > 0 {
		query.Set("per_page", strconv.Itoa(q.PerPage))
	}
	return a.c.Get(ctx, withQuery("/api/v1/projects/"+project+"/meetings", query))
}

// DecodeMeetingsREST checks an answer of MeetingsRESTAnswer and decodes a
// new page from it; the payload stays as it came. An empty list is a page
// without rows, never nil.
func DecodeMeetingsREST(ans transport.Answer) (MeetingPage, transport.Answer) {
	var page MeetingPage
	if ans = decode(MeetingsRESTSpec, ans, &page); !ans.OK() {
		return MeetingPage{}, ans
	}
	if page.Data == nil {
		page.Data = []MeetingRow{}
	}
	return page, ans
}

// OrganisationMeetingsRESTAnswer sends the read of a page of an
// organisation's meetings and returns the answer undecoded
// (DecodeOrganisationMeetingsREST).
func (a *API) OrganisationMeetingsRESTAnswer(ctx context.Context, organisationID string, page, perPage int) transport.Answer {
	organisation, ok := segment(organisationID)
	if !ok {
		return noSegment(OrganisationMeetingsRESTSpec, "organisation")
	}
	query := url.Values{"page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(perPage)}}
	return a.c.Get(ctx, withQuery("/api/v1/organisations/"+organisation+"/meetings", query))
}

// DecodeOrganisationMeetingsREST checks an answer of
// OrganisationMeetingsRESTAnswer and decodes a new page from it.
func DecodeOrganisationMeetingsREST(ans transport.Answer) (MeetingPage, transport.Answer) {
	var page MeetingPage
	if ans = decode(OrganisationMeetingsRESTSpec, ans, &page); !ans.OK() {
		return MeetingPage{}, ans
	}
	return page, ans
}

// CheckMeetingPage checks what the spec cannot say about a page: its
// counts agree with its rows, every row's id comes once, no duration is
// below zero.
func CheckMeetingPage(p MeetingPage) error {
	m := p.Meta
	switch {
	case m.Page <= 0:
		return errors.New("meetings: meta.page is not above zero")
	case m.PerPage <= 0:
		return errors.New("meetings: meta.per_page is not above zero")
	case m.Total < 0:
		return errors.New("meetings: meta.total is negative")
	case len(p.Data) > m.PerPage:
		return errors.New("meetings: more rows than meta.per_page")
	case len(p.Data) > m.Total:
		return errors.New("meetings: more rows than meta.total")
	}
	for i, row := range p.Data {
		if row.DurationMinutes != nil && *row.DurationMinutes < 0 {
			return fmt.Errorf("meetings: data[%d] lasts less than nothing", i)
		}
	}
	return uniqueIDs("meetings: data", func(yield func(string) bool) {
		for _, row := range p.Data {
			if !yield(row.ID) {
				return
			}
		}
	})
}

// Meeting is one meeting, whole.
type Meeting struct {
	MeetingRow
	Participants []struct {
		DisplayName *string `json:"display_name"`
	} `json:"participants"`
	Summary    *string `json:"generated_summary"`
	Notes      *string `json:"notes"`
	Transcript *string `json:"transcript"`
	UpdatedAt  string  `json:"updated_at"`
}

// MeetingRESTAnswer sends the read of one meeting and returns the answer
// undecoded (DecodeMeetingREST).
func (a *API) MeetingRESTAnswer(ctx context.Context, id string) transport.Answer {
	meeting, ok := segment(id)
	if !ok {
		return noSegment(MeetingRESTSpec, "meeting")
	}
	return a.c.Get(ctx, "/api/v1/meetings/"+meeting)
}

// DecodeMeetingREST checks an answer of MeetingRESTAnswer and decodes the
// meeting from it; the payload stays as it came.
func DecodeMeetingREST(ans transport.Answer) (Meeting, transport.Answer) {
	var out struct {
		Data Meeting `json:"data"`
	}
	if ans = decode(MeetingRESTSpec, ans, &out); !ans.OK() {
		return Meeting{}, ans
	}
	return out.Data, ans
}

// CheckMeeting checks what the spec cannot say: no duration below zero.
func CheckMeeting(m Meeting) error {
	if m.DurationMinutes != nil && *m.DurationMinutes < 0 {
		return errors.New("meeting: it lasts less than nothing")
	}
	return nil
}
