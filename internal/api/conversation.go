package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gboyke/lalabase-cli/internal/transport"
)

// One conversation over REST (N2, API 1.18): what it is, and its posts. The
// server cuts the posts by their position, never by a page number, and answers
// every refusal with the one 404.

// ConversationRESTSpec is one conversation without its posts. It may have no
// title and no project.
var ConversationRESTSpec = Spec{
	Name: "GET /api/v1/conversations/:id", Path: "/api/v1/conversations/:id",
	Required: []string{
		"data.id", "data.title?", "data.organisation.id", "data.organisation.name",
		"data.people[].id", "data.people[].name?", "data.last_post_at", "data.unread",
		"data.project?.id", "data.project?.name",
		"data.read_position", "data.last_post_position", "data.state",
	},
	MemoryOnly: true,
}

// ConversationPostsRESTSpec is a page of a conversation's posts, the oldest of
// the page first. A system entry has no text, a message none when it is of
// files alone, and neither an author once the account was erased.
var ConversationPostsRESTSpec = Spec{
	Name: "GET /api/v1/conversations/:conversation_id/posts", Path: "/api/v1/conversations/:conversation_id/posts",
	Required: []string{
		"data[].id", "data[].position", "data[].kind", "data[].system_event?",
		"data[].author?.id", "data[].author?.name?", "data[].created_at", "data[].text?",
		"meta.older?", "meta.newer",
	},
	// Since API 1.29: the files of a message, each read as an Attachment, and
	// how many were taken back.
	Newer:      []string{"data[].files[]", "data[].withdrawn_files"},
	MemoryOnly: true,
}

// The kinds of a post.
const (
	PostMessage = "message"
	PostSystem  = "system"
)

// Conversation is one conversation without its posts. ReadPosition is the
// position of the newest post the person has read, 0 for none; State is an
// open list of words, "open" the one a person can write in.
type Conversation struct {
	ConversationHead
	Project          *Ref   `json:"project"`
	ReadPosition     int    `json:"read_position"`
	LastPostPosition int    `json:"last_post_position"`
	State            string `json:"state"`
}

// ConversationPost is a message or a system entry. A system entry carries a
// key and who did it, not whom it is about. WithdrawnFiles counts the files
// taken back.
type ConversationPost struct {
	ID             string       `json:"id"`
	Position       int          `json:"position"`
	Kind           string       `json:"kind"`
	SystemEvent    *string      `json:"system_event"`
	Author         *Ref         `json:"author"`
	CreatedAt      string       `json:"created_at"`
	Text           *string      `json:"text"`
	Files          []Attachment `json:"files"`
	WithdrawnFiles int          `json:"withdrawn_files"`
}

// ConversationPosts is a page of posts. Older and Newer say whether there are
// more on that side; Older is nil where the server did not look.
type ConversationPosts struct {
	Data []ConversationPost `json:"data"`
	Meta struct {
		Older *bool `json:"older"`
		Newer bool  `json:"newer"`
	} `json:"meta"`
}

// ConversationRESTAnswer sends the read of one conversation and returns the
// answer undecoded (DecodeConversationREST).
func (a *API) ConversationRESTAnswer(ctx context.Context, id string) transport.Answer {
	conversation, ok := segment(id)
	if !ok {
		return noSegment(ConversationRESTSpec, "conversation")
	}
	return a.c.Get(ctx, "/api/v1/conversations/"+conversation)
}

// DecodeConversationREST checks an answer of ConversationRESTAnswer and
// decodes the conversation from it; the payload stays as it came.
func DecodeConversationREST(ans transport.Answer) (Conversation, transport.Answer) {
	var out struct {
		Data Conversation `json:"data"`
	}
	if ans = decode(ConversationRESTSpec, ans, &out); !ans.OK() {
		return Conversation{}, ans
	}
	return out.Data, ans
}

// PostsQuery picks a page of a conversation's posts: the newest ones, or those
// right Before or After the post of that position. The server refuses both
// together. PerPage is the server's own number when it is 0.
type PostsQuery struct{ PerPage, Before, After int }

// ConversationPostsRESTAnswer sends the read of a page of a conversation's
// posts and returns the answer undecoded (DecodeConversationPostsREST).
func (a *API) ConversationPostsRESTAnswer(ctx context.Context, id string, q PostsQuery) transport.Answer {
	conversation, ok := segment(id)
	if !ok {
		return noSegment(ConversationPostsRESTSpec, "conversation")
	}
	query := url.Values{}
	for name, n := range map[string]int{"per_page": q.PerPage, "before": q.Before, "after": q.After} {
		if n > 0 {
			query.Set(name, strconv.Itoa(n))
		}
	}
	return a.c.Get(ctx, withQuery("/api/v1/conversations/"+conversation+"/posts", query))
}

// DecodeConversationPostsREST checks an answer of ConversationPostsRESTAnswer
// and decodes a new page from it; the payload stays as it came. A page without
// posts is empty, never nil: the spec refuses a null there.
func DecodeConversationPostsREST(ans transport.Answer) (ConversationPosts, transport.Answer) {
	var page ConversationPosts
	if ans = decode(ConversationPostsRESTSpec, ans, &page); !ans.OK() {
		return ConversationPosts{}, ans
	}
	return page, ans
}

// CheckConversation checks what the spec cannot say: nothing counts below
// zero.
func CheckConversation(c Conversation) error {
	if c.Unread < 0 || c.ReadPosition < 0 || c.LastPostPosition < 0 {
		return errors.New("conversation: a number below zero")
	}
	return nil
}

// CheckConversationPosts checks what the spec cannot say about a page of
// posts: they stand in the order of their positions, from 1, each id once, and
// no count is below zero.
func CheckConversationPosts(p ConversationPosts) error {
	last := 0
	for i, post := range p.Data {
		if post.Position <= last {
			return fmt.Errorf("conversation posts: data[%d] is not behind the one before", i)
		}
		if post.WithdrawnFiles < 0 {
			return fmt.Errorf("conversation posts: data[%d] counts below zero", i)
		}
		last = post.Position
	}
	return uniqueIDs("conversation posts: data", func(yield func(string) bool) {
		for _, post := range p.Data {
			if !yield(post.ID) {
				return
			}
		}
	})
}

// MarkConversationSpec is the read mark over REST (N3, API 1.18): a write that
// moves forward alone. It says how far the person has read, what is left unread
// in the conversation and how many conversations still hold something unread, in
// every organisation. A server before API 1.30.1 does not keep the key and
// marks once more, which changes nothing.
var MarkConversationSpec = Spec{
	Name: "POST /api/v1/conversations/:id/read", Path: "/api/v1/conversations/:id/read",
	Method:     http.MethodPost,
	Required:   []string{"data.id", "data.read_position", "data.unread", "data.unread_conversations"},
	MemoryOnly: true,
}

// ConversationMark is where the read mark stands after a mark.
type ConversationMark struct {
	ID                  string `json:"id"`
	ReadPosition        int    `json:"read_position"`
	Unread              int    `json:"unread"`
	UnreadConversations int    `json:"unread_conversations"`
}

// MarkConversationRead marks a conversation as read up to the post upTo, the
// newest one shown. key is the idempotency key of the person's action.
func (a *API) MarkConversationRead(ctx context.Context, id, upTo, key string) (ConversationMark, transport.Answer) {
	conversation, ok := segment(id)
	if !ok {
		return ConversationMark{}, noSegment(MarkConversationSpec, "conversation")
	}
	var out struct {
		Data ConversationMark `json:"data"`
	}
	body := struct {
		UpTo string `json:"up_to"`
	}{upTo}
	ans := a.write(ctx, MarkConversationSpec, strings.Replace(MarkConversationSpec.Path, ":id", conversation, 1), body, key, &out)
	if !ans.OK() {
		return ConversationMark{}, ans
	}
	return out.Data, ans
}
