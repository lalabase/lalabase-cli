package api

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/lalabase/lalabase-cli/internal/transport"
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
	// Organisation is the card's alone (P2).
	Organisation *Ref `json:"organisation"`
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

// PersonSource is an organisation that knows a person. ID, the entry within
// the organisation, and Notes are the card's alone (P2).
type PersonSource struct {
	ID           string  `json:"id"`
	Notes        *string `json:"notes"`
	Organisation Ref     `json:"organisation"`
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

// PersonRESTSpec is the card of one person (P2): every value any organisation
// holds of them, with the organisations that hold it, and the notes of each. A
// fixed field has no label (the client names it), a detail has the one its
// organisation wrote.
var PersonRESTSpec = Spec{
	Name: "GET /api/v1/people/{id}", Path: "/api/v1/people/{id}",
	Required: []string{
		"data.id", "data.name", "data.kind",
		"data.fields[].key", "data.fields[].label?", "data.fields[].differs",
		"data.fields[].values[].text", "data.fields[].values[].organisation_ids",
		"data.sources[].id", "data.sources[].notes?", "data.sources[].organisation.id", "data.sources[].organisation.name",
		"data.last_contact?.on", "data.last_contact?.kind", "data.last_contact?.organisation.name",
	},
	MemoryOnly: true,
}

// PersonField is one field of a card. Differs: not every organisation that knows
// the person holds the same.
type PersonField struct {
	Key     string  `json:"key"`
	Label   *string `json:"label"`
	Differs bool    `json:"differs"`
	Values  []struct {
		Text            string   `json:"text"`
		OrganisationIDs []string `json:"organisation_ids"`
	} `json:"values"`
}

// Person is the card of one person.
type Person struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Kind        string         `json:"kind"`
	Fields      []PersonField  `json:"fields"`
	Sources     []PersonSource `json:"sources"`
	LastContact *LastContact   `json:"last_contact"`
}

// PersonRESTAnswer sends the read of one person and returns the answer
// undecoded (DecodePersonREST).
func (a *API) PersonRESTAnswer(ctx context.Context, id string) transport.Answer {
	person, ok := segment(id)
	if !ok {
		return noSegment(PersonRESTSpec, "person")
	}
	return a.c.Get(ctx, "/api/v1/people/"+person)
}

// DecodePersonREST checks an answer of PersonRESTAnswer and decodes the person
// from it; the payload stays as it came.
func DecodePersonREST(ans transport.Answer) (Person, transport.Answer) {
	var out struct {
		Data Person `json:"data"`
	}
	if ans = decode(PersonRESTSpec, ans, &out); !ans.OK() {
		return Person{}, ans
	}
	return out.Data, ans
}

// CheckPerson: the card is the one asked for with id. Every organisation that
// knows the person has an id for them, and the server answers any of these with
// the first, so the card may carry another than the question.
func CheckPerson(id string, p Person) error {
	if len(p.Sources) == 0 {
		return errors.New("person: known nowhere")
	}
	if strings.EqualFold(p.ID, id) {
		return nil
	}
	for _, s := range p.Sources {
		if strings.EqualFold(s.Organisation.ID+":"+s.ID, id) {
			return nil
		}
	}
	return errors.New("person: another person answered")
}
