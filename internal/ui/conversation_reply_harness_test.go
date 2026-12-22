package ui

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/contract"
	"github.com/gboyke/lalabase-cli/internal/transport"
)

// The harness of a reply (N4): the fakes log every attempt with its key and
// carry it out as the core does. The message is the newest of its conversation,
// and what the person had seen is read with it.

type replyCall struct{ id, body, seen, key string }

type replyFakes struct {
	mu    sync.Mutex
	calls []replyCall
	// answer replaces the core's answer; carried says whether the message is
	// written all the same (an answer that got lost).
	answer  func() transport.Answer
	carried bool
	// before runs before an attempt is carried out.
	before func()
}

func (f *fakes) PostToConversation(_ context.Context, id, body, seen, key string) (api.ConversationPost, transport.Answer) {
	r := &f.replying
	r.mu.Lock()
	r.calls = append(r.calls, replyCall{id, body, seen, key})
	answer, carried, before := r.answer, r.carried, r.before
	r.mu.Unlock()
	if before != nil {
		before()
	}
	if answer != nil && !carried {
		return api.ConversationPost{}, answer()
	}
	if seen != "" {
		f.mu.Lock()
		page, _ := api.DecodeConversationPostsREST(f.posts(id))
		f.mu.Unlock()
		i := slices.IndexFunc(page.Data, func(p api.ConversationPost) bool { return p.ID == seen })
		if i < 0 {
			return api.ConversationPost{}, transport.Answer{Class: transport.Refused, Reason: "invalid_post", Status: 422, Sent: true}
		}
		f.reading.mu.Lock()
		f.reading.positions[id] = max(f.reading.positions[id], page.Data[i].Position)
		f.reading.mu.Unlock()
	}
	post := f.addPost(id, body, &api.Ref{ID: idOf(11), Name: "Anna Albers"})
	if answer != nil {
		return api.ConversationPost{}, answer()
	}
	return post, transport.Answer{Class: transport.Object, Status: 201, Sent: true}
}

// addPost writes a message behind every other one of a conversation, a minute
// after the newest of all: its posts, its head and its row say so from then on.
func (f *fakes) addPost(id, text string, author *api.Ref) api.ConversationPost {
	f.mu.Lock()
	defer f.mu.Unlock()
	head, list, posts := f.conversation, f.conversations, f.posts
	page, _ := api.DecodeConversationPostsREST(posts(id))
	last := page.Data[len(page.Data)-1]
	f.added++
	post := api.ConversationPost{
		ID: idOf(880000 + f.added), Position: last.Position + 1, Kind: api.PostMessage, Author: author, Text: &text,
		CreatedAt: "2026-02-01T09:" + twoDigits(f.added) + ":00Z", Files: []api.Attachment{},
	}
	f.posts = func(of string) transport.Answer {
		page, ans := api.DecodeConversationPostsREST(posts(of))
		if of != id || !ans.OK() {
			return posts(of)
		}
		page.Data = append(page.Data, post)
		return objectAnswer(page)
	}
	f.conversation = func(of string) transport.Answer {
		c, ans := api.DecodeConversationREST(head(of))
		if of != id || !ans.OK() {
			return head(of)
		}
		c.LastPostAt, c.LastPostPosition = post.CreatedAt, post.Position
		return headAnswer(c)
	}
	f.conversations = func(q api.ConversationQuery) transport.Answer {
		page, ans := api.DecodeConversationsREST(list(q))
		if !ans.OK() {
			return list(q)
		}
		for i := range page.Data {
			if page.Data[i].ID == id {
				page.Data[i].LastPostAt = post.CreatedAt
				page.Data[i].LastMessage = &api.LastMessage{Text: &text, Author: author, Own: author.ID == idOf(11)}
			}
		}
		return objectAnswer(page)
	}
	return post
}

func twoDigits(n int) string { return string([]byte{byte('0' + n/10%10), byte('0' + n%10)}) }

// say is Ben writing in a conversation.
func (f *fakes) say(id, text string) api.ConversationPost {
	return f.addPost(id, text, &api.Ref{ID: idOf(12), Name: "Ben Berger"})
}

func (f *fakes) replies() []replyCall {
	f.replying.mu.Lock()
	defer f.replying.mu.Unlock()
	return slices.Clone(f.replying.calls)
}

// answerReplies sets how the next attempts are answered: nil as the core does.
func (f *fakes) answerReplies(answer func() transport.Answer, carried bool) {
	f.replying.mu.Lock()
	defer f.replying.mu.Unlock()
	f.replying.answer, f.replying.carried = answer, carried
}

// beforeReply runs fn before every attempt from now on is carried out.
func (f *fakes) beforeReply(fn func()) {
	f.replying.mu.Lock()
	defer f.replying.mu.Unlock()
	f.replying.before = fn
}

// recordedReply is a recorded refusal of a reply, as the transport hands it on.
func recordedReply(t *testing.T, name string) transport.Answer {
	t.Helper()
	file, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	ex, ok := file.Contract.REST["POST /api/v1/conversations/:conversation_id/posts"][name]
	if !ok {
		t.Fatalf("no recorded case %q", name)
	}
	return transport.Answer{Class: transport.Refused, Message: string(ex.Response.Body), Status: ex.Response.Status, Sent: true}
}

// writeReply opens the box and pastes text into it.
func (h *harness) writeReply(text string) {
	h.t.Helper()
	if h.press("k"); h.m.dialog == nil {
		h.t.Fatalf("k opened no dialog: %s", h.helpText())
	}
	h.feed(tea.PasteMsg{Content: text})
}

// reply writes text and sends it: the write waits in the command.
func (h *harness) reply(text string) tea.Cmd {
	h.t.Helper()
	h.writeReply(text)
	return h.press("ctrl+s")
}

// endsWith: the pane's text ends with these lines, each a part of one.
func (h *harness) endsWith(want ...string) bool {
	lines := strings.Split(h.talkText(), "\n")
	if len(lines) < len(want) {
		return false
	}
	for i, w := range want {
		if !strings.Contains(lines[len(lines)-len(want)+i], w) {
			return false
		}
	}
	return true
}
