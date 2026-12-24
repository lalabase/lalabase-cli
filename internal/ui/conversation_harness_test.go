package ui

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/contract"
	"github.com/lalabase/lalabase-cli/internal/transport"
)

// N2: one conversation in the harness. The recorded ones answer as recorded;
// B's hostile one tries to reach the terminal with every text it has, its
// other one holds what a message may lack; any other has one post.

func (f *fakes) ConversationRESTAnswer(ctx context.Context, id string) transport.Answer {
	return f.talkAnswer(ctx, "head "+id, func() transport.Answer { return f.conversation(id) })
}

func (f *fakes) ConversationPostsRESTAnswer(ctx context.Context, id string, q api.PostsQuery) transport.Answer {
	read := fmt.Sprintf("posts %s %d", id, q.PerPage)
	if q.Before > 0 {
		read += fmt.Sprintf(" before %d", q.Before)
	}
	if q.After > 0 {
		read += fmt.Sprintf(" after %d", q.After)
	}
	return f.talkAnswer(ctx, read, func() transport.Answer { return cutPosts(f.posts(id), q) })
}

// cutPosts is the page of q out of an answer that holds every post, as the
// server cuts it; any other answer as it is. Older posts than those held are
// the answer's own word.
func cutPosts(ans transport.Answer, q api.PostsQuery) transport.Answer {
	page, ok := api.DecodeConversationPostsREST(ans)
	if !ok.OK() {
		return ans
	}
	all, older := page.Data, page.Meta.Older != nil && *page.Meta.Older
	from, to := 0, len(all)
	place := func(position int) int {
		i, _ := slices.BinarySearchFunc(all, position, func(p api.ConversationPost, position int) int { return cmp.Compare(p.Position, position) })
		return i
	}
	if q.Before > 0 {
		to = place(q.Before)
	}
	if q.After > 0 {
		from = place(q.After + 1)
		to = min(to, from+q.PerPage)
	} else {
		from = max(0, to-q.PerPage)
	}
	older = older || from > 0
	page.Data, page.Meta.Older, page.Meta.Newer = all[from:to], &older, to < len(all)
	if q.After > 0 {
		page.Meta.Older = nil
	}
	return objectAnswer(page)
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

// opened are the two reads of an open, refreshed those of R with the newest
// post held at position last.
func opened(id string) []string { return []string{"head " + id, "posts " + id + " 30"} }

func refreshed(id string, last int) []string { return []string{"head " + id, postsAfter(id, last)} }

// postsAfter is the read of the posts that follow the one at position last.
func postsAfter(id string, last int) string { return fmt.Sprintf("posts %s 100 after %d", id, last) }

// longTalk are n messages, "message 1" to "message n", every fourth one the
// person's own.
func longTalk(n int) func(id string) transport.Answer {
	var posts []api.ConversationPost
	for i := range n {
		p := api.ConversationPost{Text: strPtr(fmt.Sprintf("message %d", i+1)), Author: &api.Ref{ID: idOf(12), Name: "Ben Berger"}}
		if i%4 == 3 {
			p.Author = &api.Ref{ID: idOf(11), Name: "Anna Albers"}
		}
		posts = append(posts, p)
	}
	return func(string) transport.Answer { return objectAnswer(postsOf(posts...)) }
}

// sight is what the object pane shows of its text now, line by line.
func (h *harness) sight() []string {
	top, capacity := h.paneTop()
	c := h.m.objectColumn()
	return c.Wrapped[top:min(len(c.Wrapped), top+capacity)]
}

// recordedTalks are the recorded answers about one conversation, read from
// the contract once: every messages harness serves them.
type recordedTalks struct {
	t    *testing.T
	file *contract.File
}

func recordedTalk(t *testing.T) recordedTalks {
	t.Helper()
	file, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	return recordedTalks{t: t, file: file}
}

// decode is a recorded answer of the contract, decoded into out.
func (r recordedTalks) decode(group, name string, out any) {
	r.t.Helper()
	if err := json.Unmarshal(r.file.Contract.REST[group][name].Response.Body, out); err != nil {
		r.t.Fatal(err)
	}
}

func (r recordedTalks) head(name string) api.Conversation {
	r.t.Helper()
	var out struct {
		Data api.Conversation `json:"data"`
	}
	r.decode("GET /api/v1/conversations/:id", name, &out)
	return out.Data
}

func (r recordedTalks) posts(name string) api.ConversationPosts {
	r.t.Helper()
	var out api.ConversationPosts
	r.decode("GET /api/v1/conversations/:conversation_id/posts", name, &out)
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

// serveTalk answers every conversation of the harness's lists.
func (h *harness) serveTalk(rows ...api.ConversationRow) {
	t := h.t
	t.Helper()
	heads := map[string]api.Conversation{}
	for _, r := range rows {
		heads[r.ID] = api.Conversation{ConversationHead: r.ConversationHead, LastPostPosition: 1, State: "open"}
	}
	rec := recordedTalk(t)
	posts := map[string]api.ConversationPosts{talkOffer: rec.posts("ok"), talkAlone: rec.posts("ok_system_entry"), talkRound: rec.posts("ok_author_gone")}
	heads[talkOffer], heads[talkAlone], heads[talkUntitled], heads[talkRound] = rec.head("ok"), rec.head("ok_alone"), rec.head("ok_untitled"), rec.head("ok_author_gone")
	if hostile, ok := heads[talkHostile]; ok {
		hostile.Project = &api.Ref{ID: idOf(67), Name: "Pro\x1b]0;owned\x07ject"}
		heads[talkHostile] = hostile
		mallory := &hostile.People[0]
		size := int64(5)
		posts[talkHostile] = postsOf(
			api.ConversationPost{Author: mallory, Text: strPtr(hostileWords), Files: []api.Attachment{{Filename: "in\x1b[2Jvoice" + override + ".pdf", ContentType: strPtr("a\x1b[31m/b"), ByteSize: &size}}},
			api.ConversationPost{Author: mallory, Kind: api.PostSystem, SystemEvent: strPtr("participant_added")},
		)
	}
	one := func(id string) api.ConversationPosts {
		page := postsOf(api.ConversationPost{Text: strPtr("The one message of " + heads[id].ID)})
		page.Data[0].CreatedAt = heads[id].LastPostAt // the row names the same entry
		return page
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
