package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/contract"
	"github.com/gboyke/lalabase-cli/internal/transport"
)

// N2: one conversation in the harness. The recorded ones answer as recorded;
// B's hostile one tries to reach the terminal with every text it has, its
// other one holds what a message may lack; any other has one post.

func (f *fakes) ConversationRESTAnswer(ctx context.Context, id string) transport.Answer {
	return f.talkAnswer(ctx, "head "+id, func() transport.Answer { return f.conversation(id) })
}

func (f *fakes) ConversationPostsRESTAnswer(ctx context.Context, id string, perPage int) transport.Answer {
	return f.talkAnswer(ctx, fmt.Sprintf("posts %s %d", id, perPage), func() transport.Answer { return f.posts(id) })
}

func (f *fakes) talkAnswer(ctx context.Context, read string, answer func() transport.Answer) transport.Answer {
	f.mu.Lock()
	f.talkLog = append(f.talkLog, read)
	held := f.gateTalk
	f.mu.Unlock()
	if !f.hold(ctx, held) {
		return transport.Answer{Class: transport.Canceled, Message: "canceled"}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return answer()
}

// talkReads are the reads of a conversation, sorted: the two of one open go
// out together.
func (f *fakes) talkReads() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(slices.Values(f.talkLog))
}

// setTalk replaces what the server answers for a conversation and its posts;
// nil keeps the answer there is.
func (f *fakes) setTalk(head, posts func(id string) transport.Answer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if head != nil {
		f.conversation = head
	}
	if posts != nil {
		f.posts = posts
	}
}

// opened are the two reads of an open.
func opened(id string) []string { return []string{"head " + id, "posts " + id + " 30"} }

// recordedTalk is a recorded answer of the contract, decoded into out.
func recordedTalk(t *testing.T, group, name string, out any) {
	t.Helper()
	file, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(file.Contract.REST[group][name].Response.Body, out); err != nil {
		t.Fatal(err)
	}
}

func recordedHead(t *testing.T, name string) api.Conversation {
	t.Helper()
	var out struct {
		Data api.Conversation `json:"data"`
	}
	recordedTalk(t, "GET /api/v1/conversations/:id", name, &out)
	return out.Data
}

func recordedPosts(t *testing.T, name string) api.ConversationPosts {
	t.Helper()
	var out api.ConversationPosts
	recordedTalk(t, "GET /api/v1/conversations/:conversation_id/posts", name, &out)
	return out
}

func headAnswer(c api.Conversation) transport.Answer { return objectAnswer(map[string]any{"data": c}) }

// postsOf makes a page of the posts given, their positions from 1.
func postsOf(posts ...api.ConversationPost) api.ConversationPosts {
	page := api.ConversationPosts{Data: append([]api.ConversationPost{}, posts...)}
	older := false
	page.Meta.Older = &older
	for i := range page.Data {
		p := &page.Data[i]
		p.Position = i + 1
		if p.ID == "" {
			p.ID = idOf(990000 + i)
		}
		if p.Kind == "" {
			p.Kind = api.PostMessage
		}
		if p.CreatedAt == "" {
			p.CreatedAt = "2026-01-03T09:00:00Z"
		}
		if p.Files == nil {
			p.Files = []api.Attachment{}
		}
	}
	return page
}

func words(text string) *string { return &text }

// serveTalk answers every conversation of the harness's lists.
func (h *harness) serveTalk(rows ...api.ConversationRow) {
	t := h.t
	t.Helper()
	heads := map[string]api.Conversation{}
	for _, r := range rows {
		heads[r.ID] = api.Conversation{ConversationHead: r.ConversationHead, LastPostPosition: 1, State: "open"}
	}
	posts := map[string]api.ConversationPosts{talkOffer: recordedPosts(t, "ok"), talkAlone: recordedPosts(t, "ok_system_entry"), talkRound: recordedPosts(t, "ok_author_gone")}
	heads[talkOffer], heads[talkAlone], heads[talkUntitled], heads[talkRound] = recordedHead(t, "ok"), recordedHead(t, "ok_alone"), recordedHead(t, "ok_untitled"), recordedHead(t, "ok_author_gone")
	if hostile, ok := heads[talkHostile]; ok {
		hostile.Project = &api.Ref{ID: idOf(67), Name: "Pro\x1b]0;owned\x07ject"}
		heads[talkHostile] = hostile
		mallory := &hostile.People[0]
		size := int64(5)
		posts[talkHostile] = postsOf(
			api.ConversationPost{Author: mallory, Text: words(hostileWords), Files: []api.Attachment{{Filename: "in\x1b[2Jvoice" + override + ".pdf", ContentType: words("a\x1b[31m/b"), ByteSize: &size}}},
			api.ConversationPost{Author: mallory, Kind: api.PostSystem, SystemEvent: words("participant_added")},
		)
	}
	one := func(id string) api.ConversationPosts {
		return postsOf(api.ConversationPost{Text: words("The one message of " + heads[id].ID)})
	}
	h.f.setTalk(func(id string) transport.Answer {
		if c, ok := heads[id]; ok {
			return headAnswer(c)
		}
		return restNotFound()
	}, func(id string) transport.Answer {
		if page, ok := posts[id]; ok {
			return objectAnswer(page)
		}
		if _, ok := heads[id]; ok {
			return objectAnswer(one(id))
		}
		return restNotFound()
	})
}

// openTalk opens the messages of an organisation and the conversation there.
// The harness's pane has room for the bar of facts; narrow leaves it none.
func (h *harness) openTalk(org, id string) {
	h.t.Helper()
	h.openMessages(org)
	h.m.app.messages.selected = id
	h.drive(h.press("enter"))
}

// talkText is the text of the object pane as drawn, line by line.
func (h *harness) talkText() string { return strings.TrimRight(h.meetingText(), "\n") }

// narrow is a terminal whose object pane has no room for the bar.
func (h *harness) narrow() {
	h.t.Helper()
	h.feed(tea.WindowSizeMsg{Width: 100, Height: 40})
}
