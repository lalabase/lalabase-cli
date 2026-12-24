package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/gateway"
	"github.com/lalabase/lalabase-cli/internal/transport"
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
	if seen != "" && !f.readUpTo(id, seen) {
		return api.ConversationPost{}, invalidPost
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
		CreatedAt: fmt.Sprintf("2026-02-01T09:%02d:00Z", f.added), Files: []api.Attachment{},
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

// recordedReply is a recorded refusal of a reply as an answer.
func recordedReply(t *testing.T, name string) transport.Answer {
	t.Helper()
	return recordedWrite(t, "POST /api/v1/conversations/:conversation_id/posts", name, transport.Refused)
}

// refresh and openPage press what R and w are in the pane: with Ctrl beside the
// field of a conversation, whose letters are text.
func (h *harness) refresh() tea.Cmd {
	h.t.Helper()
	return h.press(h.besideField("ctrl+r", "R"))
}

func (h *harness) openPage() tea.Cmd {
	h.t.Helper()
	return h.press(h.besideField("ctrl+o", "w"))
}

func (h *harness) besideField(field, pane string) string {
	if h.m.composing() {
		return field
	}
	return pane
}

// writeReply pastes text into the field of the conversation, which has the keys.
func (h *harness) writeReply(text string) {
	h.t.Helper()
	if !h.m.composing() {
		h.t.Fatalf("no field has the keys: %s", h.helpText())
	}
	h.feed(tea.PasteMsg{Content: text})
}

// reply writes text and sends it: the write waits in the command.
func (h *harness) reply(text string) tea.Cmd {
	h.t.Helper()
	h.writeReply(text)
	return h.press("enter")
}

// again is an Enter of its own on a text that came back.
func (h *harness) again() tea.Cmd {
	h.t.Helper()
	h.now = h.now.Add(samePress)
	return h.press("enter")
}

// written is what the field of the conversation in the pane holds, fieldLine
// what it says above that.
func (h *harness) written() string {
	h.t.Helper()
	return h.field().entry.Value()
}

func (h *harness) fieldLine() string {
	h.t.Helper()
	note, _ := h.m.app.composerNote(h.m.app.conversation.id, h.field())
	return note.String()
}

func (h *harness) field() *composer {
	h.t.Helper()
	if h.m.app.conversation == nil {
		h.t.Fatal("no conversation in the pane")
	}
	return h.m.app.composerOf(h.m.app.conversation.id)
}

// foot is the field as drawn, line by line.
func (h *harness) foot() (lines []string) {
	for _, l := range h.m.objectColumn().Foot {
		lines = append(lines, l.Lead.String()+l.Text.String())
	}
	return lines
}

// replyLanding sends text and lands what is read after it: the lists first, or
// last.
func (h *harness) replyLanding(text string, listFirst bool) {
	h.t.Helper()
	var landing []tea.Msg
	for _, cmd := range h.feed(messages(h.t, h.reply(text))...) {
		landing = append(landing, messages(h.t, cmd)...)
	}
	place := func(m tea.Msg) int {
		if _, ok := m.(gateway.ConversationsResult); ok == listFirst {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(landing, func(a, b tea.Msg) int { return place(a) - place(b) })
	h.drive(h.feed(landing...)...)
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
