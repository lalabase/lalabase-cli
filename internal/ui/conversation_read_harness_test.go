package ui

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/gateway"
	"github.com/lalabase/lalabase-cli/internal/queue"
	"github.com/lalabase/lalabase-cli/internal/transport"
)

// The harness of the read mark (N3): the fakes log every attempt with its key
// and carry it out as the core does. The mark moves forward alone, and the
// heads, the lists and their counts say so from then on.

type readCall struct{ id, upTo, key string }

type readFakes struct {
	mu    sync.Mutex
	calls []readCall
	// answer replaces the core's answer; carried says whether the mark is
	// carried out all the same (an answer that got lost).
	answer  func() transport.Answer
	carried bool
	// after runs once an attempt was carried out, before its answer goes out.
	after func()
	// edit changes the answer of a mark carried out.
	edit func(api.ConversationMark) api.ConversationMark
	// gate, when set, holds every attempt until it is closed.
	gate chan struct{}
	// positions are the marks carried out, by conversation.
	positions map[string]int
}

func (f *fakes) MarkConversationRead(ctx context.Context, id, upTo, key string) (api.ConversationMark, transport.Answer) {
	r := &f.reading
	r.mu.Lock()
	r.calls = append(r.calls, readCall{id, upTo, key})
	answer, carried, gate := r.answer, r.carried, r.gate
	r.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return api.ConversationMark{}, transport.Answer{Class: transport.Canceled, Message: "canceled", Sent: true}
		}
	}
	if answer != nil && !carried {
		return api.ConversationMark{}, answer()
	}
	if !f.readUpTo(id, upTo) {
		return api.ConversationMark{}, invalidPost
	}
	r.mu.Lock()
	after, edit := r.after, r.edit
	r.mu.Unlock()
	head, _ := api.DecodeConversationREST(f.conversation(id))
	list, _ := api.DecodeConversationsREST(f.conversations(api.ConversationQuery{Page: 1, PerPage: 100}))
	if after != nil {
		after()
	}
	if answer != nil {
		return api.ConversationMark{}, answer()
	}
	mark := api.ConversationMark{ID: id, ReadPosition: head.ReadPosition, Unread: head.Unread, UnreadConversations: list.Meta.Unread}
	if edit != nil {
		mark = edit(mark)
	}
	return mark, transport.Answer{Class: transport.Object, Status: 200, Sent: true}
}

// invalidPost is the core's answer to a post the conversation does not have.
var invalidPost = transport.Answer{Class: transport.Refused, Reason: "invalid_post", Status: 422, Sent: true}

// readUpTo moves the read position of conversation id forward to the post
// named, as the core does, and says whether the conversation has that post.
func (f *fakes) readUpTo(id, post string) bool {
	f.mu.Lock()
	page, _ := api.DecodeConversationPostsREST(f.posts(id))
	f.mu.Unlock()
	i := slices.IndexFunc(page.Data, func(p api.ConversationPost) bool { return p.ID == post })
	if i < 0 {
		return false
	}
	f.reading.mu.Lock()
	defer f.reading.mu.Unlock()
	f.reading.positions[id] = max(f.reading.positions[id], page.Data[i].Position)
	return true
}

// marks are the attempts so far.
func (f *fakes) readMarks() []readCall {
	f.reading.mu.Lock()
	defer f.reading.mu.Unlock()
	return slices.Clone(f.reading.calls)
}

// answerReads sets how the next attempts are answered: nil as the core does.
func (f *fakes) answerReads(answer func() transport.Answer, carried bool) {
	f.reading.mu.Lock()
	defer f.reading.mu.Unlock()
	f.reading.answer, f.reading.carried = answer, carried
}

// afterMark runs fn after every mark carried out from now on.
func (f *fakes) afterMark(fn func()) {
	f.reading.mu.Lock()
	defer f.reading.mu.Unlock()
	f.reading.after = fn
}

// editMark changes the answers of the marks carried out from now on.
func (f *fakes) editMark(edit func(api.ConversationMark) api.ConversationMark) {
	f.reading.mu.Lock()
	defer f.reading.mu.Unlock()
	f.reading.edit = edit
}

// gateReads holds every attempt until the returned function is called.
func (f *fakes) gateReads() (open func()) {
	f.reading.mu.Lock()
	defer f.reading.mu.Unlock()
	gate := make(chan struct{})
	f.reading.gate = gate
	return func() {
		f.reading.mu.Lock()
		f.reading.gate = nil
		f.reading.mu.Unlock()
		close(gate)
	}
}

// readTo is how far the person has read a conversation by the marks so far.
func (f *fakes) readTo(id string) int {
	f.reading.mu.Lock()
	defer f.reading.mu.Unlock()
	return f.reading.positions[id]
}

// newReadingHarness is a session whose server has conversations and the read
// mark. A mark carried out leaves nothing unread that came before it.
func newReadingHarness(t *testing.T) *harness {
	t.Helper()
	h := newMessagesHarness(t)
	h.setToken(h.d.me.Token.ReadOnly)
	h.f.reading.positions = map[string]int{}
	h.f.keepMarks()
	return h
}

// keepMarks makes the heads and the lists the fakes answer now follow the marks
// carried out from here on.
func (f *fakes) keepMarks() {
	f.mu.Lock()
	defer f.mu.Unlock()
	head, list := f.conversation, f.conversations
	unread := func(id string, was int) int {
		read := f.readTo(id)
		if read == 0 {
			return was
		}
		page, _ := api.DecodeConversationPostsREST(f.posts(id)) // what came since counts too
		n := 0
		for _, p := range page.Data {
			if p.Position > read && p.Kind == api.PostMessage && (p.Author == nil || p.Author.ID != idOf(11)) {
				n++
			}
		}
		return n
	}
	f.conversation = func(id string) transport.Answer {
		c, ans := api.DecodeConversationREST(head(id))
		if !ans.OK() {
			return head(id)
		}
		c.ReadPosition, c.Unread = max(c.ReadPosition, f.readTo(id)), unread(id, c.Unread)
		return headAnswer(c)
	}
	f.conversations = func(q api.ConversationQuery) transport.Answer {
		page, ans := api.DecodeConversationsREST(list(q))
		if !ans.OK() {
			return list(q)
		}
		for i, r := range page.Data {
			page.Data[i].Unread = unread(r.ID, r.Unread)
			if r.Unread == 0 || page.Data[i].Unread > 0 {
				continue
			}
			page.Meta.Unread--
			for o := range page.Meta.ByOrganisation {
				if page.Meta.ByOrganisation[o].ID == r.Organisation.ID {
					page.Meta.ByOrganisation[o].Unread--
				}
			}
		}
		return objectAnswer(page)
	}
}

// openWithMarkHeld opens a conversation of A whose mark stays on its way until
// open is called; landed brings its end.
func (h *harness) openWithMarkHeld(id string) (landed <-chan tea.Msg, open func()) {
	h.t.Helper()
	open = h.f.gateReads()
	h.openMessages(orgA)
	h.m.app.messages.selected = id
	for out := h.spawn(h.press("enter")); len(out) > 0; out = out[1:] {
		select {
		case msg := <-out[0]:
			for _, cmd := range h.feed(msg) {
				out = append(out, h.spawn(cmd)...)
			}
		case <-time.After(200 * time.Millisecond):
			landed = out[0]
		}
	}
	if landed == nil {
		h.t.Fatal("no mark was held")
	}
	return landed, open
}

// jumpClock passes every wait at once.
type jumpClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *jumpClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *jumpClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	out := make(chan time.Time, 1)
	out <- c.now
	return out
}

// withoutWaiting gives the harness a queue whose pause after a 429 is over at
// once.
func (h *harness) withoutWaiting() {
	q := queue.New(queue.WithLifetime(h.live), queue.WithRetryDelay(0), queue.WithClock(&jumpClock{now: h.now}))
	h.m.app.deps.Gateway = gateway.New(h.live, q, h.f, gateway.WithEvents(h.events))
}
