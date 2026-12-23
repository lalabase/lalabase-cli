package api

import (
	"context"
	"errors"
	"net/url"
	"strconv"

	"github.com/gboyke/lalabase-cli/internal/transport"
)

// The people of all organisations over REST (P1, the core's API 1.19): one row
// per person, whatever organisations know them, page by page by name, with a
// search. Who is one person and which organisation shows its people to the token
// is decided by the server. There is no tool for them. Every text of a person is
// foreign and cleaned where it is shown.

// PeopleRESTSpec is the list of people. A person may have no function, no
// department, no company and no last contact.
var PeopleRESTSpec = Spec{
	Name: "GET /api/v1/people", Path: "/api/v1/people",
	Required: []string{
		"data[].id", "data[].name", "data[].kind", "data[].function?", "data[].department?", "data[].company?",
		"data[].last_contact?.on", "data[].last_contact?.kind",
		"data[].sources[].organisation.id", "data[].sources[].organisation.name",
		"meta.page", "meta.per_page", "meta.total", "meta.organisations[].id",
	},
	MemoryOnly: true,
}

// The kinds of a person: with an account in the organisation, or without one.
const (
	PersonMember  = "member"
	PersonContact = "contact"
)

// LastContact is the day somebody last had to do with a person, and what it
// was (a meeting, a ticket).
type LastContact struct {
	On   string `json:"on"`
	Kind string `json:"kind"`
}

// PersonRow is one person of the list. Sources are the organisations that know
// the person, in the server's order.
type PersonRow struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Kind        string         `json:"kind"`
	Function    *string        `json:"function"`
	Department  *string        `json:"department"`
	Company     *string        `json:"company"`
	LastContact *LastContact   `json:"last_contact"`
	Sources     []PersonSource `json:"sources"`
}

// PersonSource is an organisation that knows a person.
type PersonSource struct {
	Organisation Ref `json:"organisation"`
}

// PeoplePage is one page of the people. Organisations are those that show
// their people to the token.
type PeoplePage struct {
	Data []PersonRow `json:"data"`
	Meta struct {
		Page          int   `json:"page"`
		PerPage       int   `json:"per_page"`
		Total         int   `json:"total"`
		Organisations []Ref `json:"organisations"`
	} `json:"meta"`
}

// PeopleQuery is the read of a page of the people: a search or none.
type PeopleQuery struct {
	Q             string
	Page, PerPage int
}

// PeopleRESTAnswer sends the read of a page of people and returns the answer
// undecoded (DecodePeopleREST).
func (a *API) PeopleRESTAnswer(ctx context.Context, q PeopleQuery) transport.Answer {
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
	return a.c.Get(ctx, withQuery("/api/v1/people", query))
}

// DecodePeopleREST checks an answer of PeopleRESTAnswer and decodes a new page
// from it; the payload stays as it came.
func DecodePeopleREST(ans transport.Answer) (PeoplePage, transport.Answer) {
	var page PeoplePage
	if ans = decode(PeopleRESTSpec, ans, &page); !ans.OK() {
		return PeoplePage{}, ans
	}
	return page, ans
}

// CheckPeoplePage checks what the spec cannot say about a page: its counts
// agree with its rows, every person comes once and is known somewhere.
func CheckPeoplePage(p PeoplePage) error {
	m := p.Meta
	if err := checkCounts("people", m.Page, m.PerPage, m.Total, len(p.Data)); err != nil {
		return err
	}
	for _, row := range p.Data {
		if len(row.Sources) == 0 {
			return errors.New("people: a person no organisation knows")
		}
	}
	return uniqueIDs("people: data", func(yield func(string) bool) {
		for _, row := range p.Data {
			if !yield(row.ID) {
				return
			}
		}
	})
}
