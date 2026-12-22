package api

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"github.com/gboyke/lalabase-cli/internal/transport"
)

// Conversations over REST (N1, API 1.18): the messages between people that
// the token's owner takes part in, above the organisations. There is no tool
// for them: the feature has the REST way alone. Every text of a conversation
// is foreign and cleaned where it is shown, and none of it goes to the disk.

// ConversationsRESTSpec is a page of the person's conversations, the newest
// post first. A conversation may have no title, a last message no text (files
// alone) or no author (an erased account).
var ConversationsRESTSpec = Spec{
	Name: "GET /api/v1/conversations", Path: "/api/v1/conversations",
	Required: []string{
		"data[].id", "data[].title?", "data[].organisation.id", "data[].organisation.name",
		"data[].people[].id", "data[].people[].name?", "data[].last_post_at",
		"data[].last_message?.text?", "data[].last_message?.author?.id", "data[].last_message?.author?.name?", "data[].last_message?.own",
		"data[].unread",
		"meta.page", "meta.per_page", "meta.total", "meta.unread_conversations",
		"meta.by_organisation[].id", "meta.by_organisation[].name", "meta.by_organisation[].unread_conversations",
	},
	// Since API 1.29: how many files the last message has.
	Newer:      []string{"data[].last_message?.files_count"},
	MemoryOnly: true,
}

// LastMessage is the last message of a conversation as its row shows it, its
// text cut by the server. Text is nil for a message of files alone, Author
// for an erased account; a name the account does not have is "".
type LastMessage struct {
	Text       *string `json:"text"`
	Author     *Ref    `json:"author"`
	Own        bool    `json:"own"`
	FilesCount int     `json:"files_count"`
}

// ConversationHead is what the list and the read of one conversation both say
// of it. The order of People means nothing; a name the account does not have
// is "". Unread counts messages.
type ConversationHead struct {
	ID           string  `json:"id"`
	Title        *string `json:"title"`
	Organisation Ref     `json:"organisation"`
	People       []Ref   `json:"people"`
	LastPostAt   string  `json:"last_post_at"`
	Unread       int     `json:"unread"`
}

// ConversationRow is one conversation of the list.
type ConversationRow struct {
	ConversationHead
	LastMessage *LastMessage `json:"last_message"`
}

// ConversationCount is how many conversations of an organisation hold
// something unread.
type ConversationCount struct {
	Ref
	Unread int `json:"unread_conversations"`
}

// ConversationPage is one page of the person's conversations. Every number
// of Meta counts what the query names: one organisation or all of them.
type ConversationPage struct {
	Data []ConversationRow `json:"data"`
	Meta struct {
		Page           int                 `json:"page"`
		PerPage        int                 `json:"per_page"`
		Total          int                 `json:"total"`
		Unread         int                 `json:"unread_conversations"`
		ByOrganisation []ConversationCount `json:"by_organisation"`
	} `json:"meta"`
}

// ConversationQuery is the read of a page of conversations: of one
// organisation, or of all without one; a page and its size or the server's.
type ConversationQuery struct {
	OrganisationID string
	Page, PerPage  int
}

// ConversationsRESTAnswer sends the read of a page of conversations and
// returns the answer undecoded (DecodeConversationsREST).
func (a *API) ConversationsRESTAnswer(ctx context.Context, q ConversationQuery) transport.Answer {
	query := url.Values{}
	if q.OrganisationID != "" {
		query.Set("organisation_ids[]", q.OrganisationID)
	}
	if q.Page > 0 {
		query.Set("page", strconv.Itoa(q.Page))
	}
	if q.PerPage > 0 {
		query.Set("per_page", strconv.Itoa(q.PerPage))
	}
	return a.c.Get(ctx, withQuery("/api/v1/conversations", query))
}

// DecodeConversationsREST checks an answer of ConversationsRESTAnswer and
// decodes a new page from it; the payload stays as it came. An empty list is
// a page without rows, never nil.
func DecodeConversationsREST(ans transport.Answer) (ConversationPage, transport.Answer) {
	var page ConversationPage
	if ans = decode(ConversationsRESTSpec, ans, &page); !ans.OK() {
		return ConversationPage{}, ans
	}
	if page.Data == nil {
		page.Data = []ConversationRow{}
	}
	return page, ans
}

// CheckConversationPage checks what the spec cannot say about a page: its
// counts agree with its rows, every id comes once, nothing counts below zero.
func CheckConversationPage(p ConversationPage) error {
	m := p.Meta
	switch {
	case m.Page <= 0:
		return errors.New("conversations: meta.page is not above zero")
	case m.PerPage <= 0:
		return errors.New("conversations: meta.per_page is not above zero")
	case m.Total < 0:
		return errors.New("conversations: meta.total is negative")
	case m.Unread < 0:
		return errors.New("conversations: meta.unread_conversations is negative")
	case len(p.Data) > m.PerPage:
		return errors.New("conversations: more rows than meta.per_page")
	case len(p.Data) > m.Total:
		return errors.New("conversations: more rows than meta.total")
	}
	for i, row := range p.Data {
		if row.Unread < 0 || (row.LastMessage != nil && row.LastMessage.FilesCount < 0) {
			return fmt.Errorf("conversations: data[%d] counts below zero", i)
		}
	}
	for i, c := range m.ByOrganisation {
		if c.Unread < 0 {
			return fmt.Errorf("conversations: meta.by_organisation[%d] counts below zero", i)
		}
	}
	if err := uniqueIDs("conversations: meta.by_organisation", func(yield func(string) bool) {
		for _, c := range m.ByOrganisation {
			if !yield(c.ID) {
				return
			}
		}
	}); err != nil {
		return err
	}
	return uniqueIDs("conversations: data", func(yield func(string) bool) {
		for _, row := range p.Data {
			if !yield(row.ID) {
				return
			}
		}
	})
}
