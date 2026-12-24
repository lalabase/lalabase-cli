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

// One conversation (N2): what it is and a page of its posts (the newest ones,
// or since N2b those beside a post held), two reads over REST alone, under keys
// of its organisation and its id (the key's Ticket). As the list, both stay in
// memory, but a page beside a post, which is joined and not kept (besidePage).

// ConversationResult is one waiter's conversation, without its posts.
type ConversationResult struct {
	Ticket
	Conversation api.Conversation
	Answer       transport.Answer
	Flight       queue.Flight
}

func (r ConversationResult) Header() Result {
	return Result{Ticket: r.Ticket, Answer: r.Answer, Flight: r.Flight}
}

// ConversationPostsResult is one waiter's page of a conversation's posts.
type ConversationPostsResult struct {
	Ticket
	Posts  api.ConversationPosts
	Answer transport.Answer
	Flight queue.Flight
}

func (r ConversationPostsResult) Header() Result {
	return Result{Ticket: r.Ticket, Answer: r.Answer, Flight: r.Flight}
}

// Conversation reads the conversation t names.
func (g *Gateway) Conversation(ctx context.Context, t Ticket) tea.Cmd {
	if err := checkConversationTicket(t, api.ConversationRESTSpec); err != nil {
		return func() tea.Msg { return ConversationResult{Ticket: t, Answer: refusedTicket(err)} }
	}
	return shared(g, ctx, t, "gateway: conversation", func(shared context.Context) transport.Answer {
		return g.src.ConversationRESTAnswer(shared, t.Key.Ticket)
	}, func(ans transport.Answer, flight queue.Flight) ConversationResult {
		c, ans := api.DecodeConversationREST(ans)
		if ans.OK() {
			if err := CheckConversation(t.Key, c); err != nil {
				c, ans = api.Conversation{}, contradiction(ans, err)
			}
		}
		return ConversationResult{Ticket: t, Conversation: c, Answer: ans, Flight: flight}
	})
}

// ConversationPosts reads the page of posts t names.
func (g *Gateway) ConversationPosts(ctx context.Context, t Ticket) tea.Cmd {
	if err := checkConversationTicket(t, api.ConversationPostsRESTSpec); err != nil {
		return func() tea.Msg { return ConversationPostsResult{Ticket: t, Answer: refusedTicket(err)} }
	}
	return shared(g, ctx, t, "gateway: conversation posts", func(shared context.Context) transport.Answer {
		return g.src.ConversationPostsRESTAnswer(shared, t.Key.Ticket, api.PostsQuery{PerPage: t.Key.PostsPerPage, Before: t.Key.PostsBefore, After: t.Key.PostsAfter})
	}, func(ans transport.Answer, flight queue.Flight) ConversationPostsResult {
		p, ans := api.DecodeConversationPostsREST(ans)
		if ans.OK() {
			if err := CheckConversationPosts(t.Key, p); err != nil {
				p, ans = api.ConversationPosts{}, contradiction(ans, err)
			}
		}
		return ConversationPostsResult{Ticket: t, Posts: p, Answer: ans, Flight: flight}
	})
}

// besidePage: a page of posts beside a post held (N2b). The pane joins it to
// the posts it holds and nothing reads it back from the memory, so it is not
// filed there, where it would push out an entry that is read back. A removal
// of it is filed: it takes every page of the conversation.
func besidePage(k cache.Key) bool { return k.PostsBefore > 0 || k.PostsAfter > 0 }

// checkConversationTicket: the read of spec for one conversation of one
// organisation, in its own area, and nothing else in the key but the size of
// a page of posts and the post it stands beside, on one side alone.
func checkConversationTicket(t Ticket, spec api.Spec) error {
	k := t.Key
	if k.Operation != spec.Name {
		return fmt.Errorf("conversation: a ticket of %q", k.Operation)
	}
	if k.Organisation == "" || k.Ticket == "" {
		return errors.New("conversation: no organisation or no conversation")
	}
	if t.Area != Conversation {
		return errors.New("conversation: another area")
	}
	want := k.Namespace().Key(spec.Name)
	want.Organisation, want.Ticket = k.Organisation, k.Ticket
	if spec.Name == api.ConversationPostsRESTSpec.Name {
		want.PostsPerPage = ConversationPostsSize
		if k.PostsAfter > 0 {
			want.PostsAfter, want.PostsPerPage = k.PostsAfter, ConversationNewerSize
		} else if k.PostsBefore > 0 {
			want.PostsBefore = k.PostsBefore
		}
	}
	if k != want {
		return errors.New("conversation: an option the read does not have")
	}
	return nil
}

// CheckConversation: the conversation is the one asked for, of the
// organisation asked about (api.CheckConversation for the rest).
func CheckConversation(k cache.Key, c api.Conversation) error {
	if err := api.CheckConversation(c); err != nil {
		return err
	}
	if c.ID != k.Ticket {
		return errors.New("conversation: another conversation answered")
	}
	if c.Organisation.ID != k.Organisation {
		return errors.New("conversation: a conversation of another organisation")
	}
	return nil
}

// CheckConversationPosts: no more posts than asked for, on the side asked
// about, in their order (api.CheckConversationPosts). The newest page has no
// newer one, and a page that names further ones on its side must bring one, or
// reading on asks the same again. A post names no conversation.
func CheckConversationPosts(k cache.Key, p api.ConversationPosts) error {
	if err := api.CheckConversationPosts(p); err != nil {
		return err
	}
	if len(p.Data) > k.PostsPerPage {
		return fmt.Errorf("conversation posts: %d answered for %d", len(p.Data), k.PostsPerPage)
	}
	switch n := len(p.Data); {
	case n > 0 && k.PostsBefore > 0 && p.Data[n-1].Position >= k.PostsBefore:
		return fmt.Errorf("conversation posts: %d answered for before %d", p.Data[n-1].Position, k.PostsBefore)
	case n > 0 && p.Data[0].Position <= k.PostsAfter:
		return fmt.Errorf("conversation posts: %d answered for after %d", p.Data[0].Position, k.PostsAfter)
	case p.Meta.Newer && k.PostsBefore == 0 && (n == 0 || k.PostsAfter == 0):
		return errors.New("conversation posts: newer ones, and none of them answered")
	case n == 0 && p.Meta.Older != nil && *p.Meta.Older:
		return errors.New("conversation posts: older ones, and none of them answered")
	}
	return nil
}
