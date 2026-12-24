package api

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lalabase/lalabase-cli/internal/contract"
	"github.com/lalabase/lalabase-cli/internal/transport"
)

// N2: one conversation and its posts over REST. Every answer is a recorded one
// of the contract.

const (
	conversationGroup = "GET /api/v1/conversations/:id"
	postsGroup        = "GET /api/v1/conversations/:conversation_id/posts"
	talk              = "00000000-0000-4000-8000-000000000121"
)

func TestAConversationIsReadByItsID(t *testing.T) {
	ctx := context.Background()
	for name, want := range map[string]struct {
		title, project, state string
		read, last, unread    int
		people                int
	}{
		"ok":             {"Angebot Relaunch", "Website-Relaunch", "open", 1, 4, 2, 2},
		"ok_untitled":    {"", "", "open", 0, 1, 0, 2},
		"ok_author_gone": {"Runde", "", "open", 0, 3, 1, 2},
		"ok_alone":       {"Übergabe", "", "alone", 0, 3, 1, 1},
	} {
		api, sent := restRecorded(t, conversationGroup, name)
		ans := api.ConversationRESTAnswer(ctx, talk)
		sentOnce(t, *sent, "/api/v1/conversations/"+talk)
		c, decoded := DecodeConversationREST(ans)
		if !decoded.OK() || CheckConversation(c) != nil {
			t.Errorf("%s: %v %q", name, decoded.Class, decoded.Message)
			continue
		}
		title, project := "", ""
		if c.Title != nil {
			title = *c.Title
		}
		if c.Project != nil {
			project = c.Project.Name
		}
		if title != want.title || project != want.project || c.State != want.state || c.ReadPosition != want.read ||
			c.LastPostPosition != want.last || c.Unread != want.unread || len(c.People) != want.people || c.Organisation.ID != org {
			t.Errorf("%s: %+v", name, c)
		}
		if string(decoded.Payload) != string(ans.Payload) {
			t.Errorf("%s: the payload changed", name)
		}
	}
	for name, class := range map[string]transport.Class{
		"not_found": transport.NotFound, "not_found_malformed": transport.NotFound, "not_found_foreign": transport.NotFound,
		"not_found_reach": transport.NotFound, "unauthorized": transport.Unauthenticated,
	} {
		api, _ := restRecorded(t, conversationGroup, name)
		if c, ans := DecodeConversationREST(api.ConversationRESTAnswer(ctx, talk)); ans.Class != class || c.ID != "" {
			t.Errorf("%s: %v %+v", name, ans.Class, c)
		}
	}
}

func TestThePostsOfAConversationAreReadOldestFirst(t *testing.T) {
	ctx := context.Background()
	api, sent := restRecorded(t, postsGroup, "ok")
	ans := api.ConversationPostsRESTAnswer(ctx, talk, PostsQuery{PerPage: 30})
	sentOnce(t, *sent, "/api/v1/conversations/"+talk+"/posts?per_page=30")
	page, decoded := DecodeConversationPostsREST(ans)
	if !decoded.OK() || len(page.Data) != 4 || page.Meta.Older == nil || *page.Meta.Older || page.Meta.Newer || CheckConversationPosts(page) != nil {
		t.Fatalf("%v %q %+v", decoded.Class, decoded.Message, page)
	}
	own, file := page.Data[1], page.Data[2]
	if own.Position != 2 || own.Kind != PostMessage || own.Author.Name != "Anna Albers" || *own.Text != "Danke.\nIch lese es heute." || own.CreatedAt != "2026-01-02T09:01:00Z" {
		t.Errorf("the own post: %+v", own)
	}
	if len(file.Files) != 1 || file.Files[0].Filename != "test_document.pdf" || *file.Files[0].ByteSize != 452 || *file.Files[0].ContentType != "application/pdf" || file.WithdrawnFiles != 0 {
		t.Errorf("the post with a file: %+v", file)
	}
	if string(decoded.Payload) != string(ans.Payload) {
		t.Error("the payload changed")
	}
	// Without a size the server's own.
	api, sent = restRecorded(t, postsGroup, "ok")
	api.ConversationPostsRESTAnswer(ctx, talk, PostsQuery{})
	sentOnce(t, *sent, "/api/v1/conversations/"+talk+"/posts")
}

// The pages beside the posts held: a cursor is the position of a post.
func TestAPageOfPostsBesideAnother(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		q         PostsQuery
		sent      string
		positions []int
		older     string
	}{
		"ok_before":        {PostsQuery{PerPage: 1, Before: 3}, "?before=3&per_page=1", []int{2}, "true"},
		"ok_after":         {PostsQuery{After: 2}, "?after=2", []int{3, 4}, "not asked"},
		"ok_after_nothing": {PostsQuery{After: 4}, "?after=4", nil, "not asked"},
	} {
		api, sent := restRecorded(t, postsGroup, name)
		page, ans := DecodeConversationPostsREST(api.ConversationPostsRESTAnswer(ctx, talk, c.q))
		sentOnce(t, *sent, "/api/v1/conversations/"+talk+"/posts"+c.sent)
		var positions []int
		for _, p := range page.Data {
			positions = append(positions, p.Position)
		}
		older := "not asked"
		if page.Meta.Older != nil {
			older = strconv.FormatBool(*page.Meta.Older)
		}
		if !ans.OK() || !slices.Equal(positions, c.positions) || older != c.older {
			t.Errorf("%s: %v %v, older %s", name, ans.Class, positions, older)
		}
	}
	for _, name := range []string{"invalid_input_both_cursors", "invalid_input_cursor"} {
		api, _ := restRecorded(t, postsGroup, name)
		if ans := api.ConversationPostsRESTAnswer(ctx, talk, PostsQuery{Before: 3, After: 1}); ans.Class != transport.InvalidInput {
			t.Errorf("%s: %v", name, ans.Class)
		}
	}
}

func TestEveryRecordedPageOfPostsReads(t *testing.T) {
	ctx := context.Background()
	for name, rows := range map[string]int{
		"ok": 4, "ok_page": 2, "ok_before": 1, "ok_after": 2, "ok_after_nothing": 0, "ok_system_entry": 3, "ok_author_gone": 3,
	} {
		api, _ := restRecorded(t, postsGroup, name)
		page, ans := DecodeConversationPostsREST(api.ConversationPostsRESTAnswer(ctx, talk, PostsQuery{PerPage: 30}))
		if !ans.OK() || page.Data == nil || len(page.Data) != rows || CheckConversationPosts(page) != nil {
			t.Errorf("%s: %v %q %+v", name, ans.Class, ans.Message, page)
			continue
		}
		switch last := len(page.Data) - 1; name {
		case "ok_system_entry":
			if p := page.Data[last]; p.Kind != PostSystem || p.SystemEvent == nil || *p.SystemEvent != "participant_removed" || p.Text != nil || p.Author.Name != "Anna Albers" {
				t.Errorf("the system entry: %+v", p)
			}
		case "ok_author_gone":
			if p := page.Data[last]; p.Author != nil || *p.Text != "Ich bin dabei." {
				t.Errorf("the post of an erased account: %+v", p)
			}
		}
	}
	for name, class := range map[string]transport.Class{
		"invalid_input_per_page": transport.InvalidInput, "not_found": transport.NotFound, "not_found_foreign": transport.NotFound,
		"not_found_reach": transport.NotFound, "unauthorized": transport.Unauthenticated,
	} {
		api, _ := restRecorded(t, postsGroup, name)
		if page, ans := DecodeConversationPostsREST(api.ConversationPostsRESTAnswer(ctx, talk, PostsQuery{PerPage: 30})); ans.Class != class || len(page.Data) != 0 {
			t.Errorf("%s: %v %+v", name, ans.Class, page)
		}
	}
}

// An id that is no segment of a path sends nothing.
func TestAConversationIDThatIsNoSegmentIsNotSent(t *testing.T) {
	for _, id := range []string{"", "..", "a/b"} {
		api, sent := restRecorded(t, conversationGroup, "ok")
		if ans := api.ConversationRESTAnswer(context.Background(), id); ans.Class != transport.InvalidInput {
			t.Errorf("%q: %v", id, ans.Class)
		}
		if ans := api.ConversationPostsRESTAnswer(context.Background(), id, PostsQuery{PerPage: 30}); ans.Class != transport.InvalidInput {
			t.Errorf("the posts of %q: %v", id, ans.Class)
		}
		if len(*sent) != 0 {
			t.Errorf("%q: sent %q", id, *sent)
		}
	}
}

// What a server before API 1.29 does not send (the files of a message) may be
// absent, what may be null is read as such, anything else missing fails.
func TestAPostIsReadLenientlyWhereItMayBeNullAndNowhereElse(t *testing.T) {
	read := func(change func(post map[string]any)) (ConversationPosts, transport.Answer) {
		var body map[string]any
		if err := json.Unmarshal(recordedREST(t, postsGroup, "ok"), &body); err != nil {
			t.Fatal(err)
		}
		change(body["data"].([]any)[2].(map[string]any))
		payload, _ := json.Marshal(body)
		return DecodeConversationPostsREST(transport.Answer{Class: transport.Object, Payload: payload, Status: 200, Sent: true})
	}
	for name, change := range map[string]func(post map[string]any){
		"no files and no count":  func(p map[string]any) { delete(p, "files"); delete(p, "withdrawn_files") },
		"no words":               func(p map[string]any) { p["text"] = nil },
		"an author without name": func(p map[string]any) { p["author"].(map[string]any)["name"] = nil },
		"a file without a type":  func(p map[string]any) { p["files"].([]any)[0].(map[string]any)["content_type"] = nil },
	} {
		if page, ans := read(change); !ans.OK() || len(page.Data) != 4 {
			t.Errorf("%s: %v %q", name, ans.Class, ans.Message)
		}
	}
	for field, change := range map[string]func(post map[string]any){
		"data[2].id":              func(p map[string]any) { delete(p, "id") },
		"data[2].position":        func(p map[string]any) { p["position"] = nil },
		"data[2].kind":            func(p map[string]any) { delete(p, "kind") },
		"data[2].system_event":    func(p map[string]any) { delete(p, "system_event") },
		"data[2].author.id":       func(p map[string]any) { delete(p["author"].(map[string]any), "id") },
		"data[2].created_at":      func(p map[string]any) { delete(p, "created_at") },
		"data[2].text":            func(p map[string]any) { delete(p, "text") },
		"data[2].files[]":         func(p map[string]any) { p["files"] = nil },
		"data[2].withdrawn_files": func(p map[string]any) { p["withdrawn_files"] = nil },
	} {
		if _, ans := read(change); ans.Class != transport.Protocol || !strings.Contains(ans.Message, field) {
			t.Errorf("%s: %v %q", field, ans.Class, ans.Message)
		}
	}
}

// Every field the specs name is there, or the answer is none: a page without
// its older must not read as one that begins the conversation.
func TestAConversationWithoutAFieldIsRefused(t *testing.T) {
	for _, c := range []struct {
		group string
		spec  Spec
		read  func(transport.Answer) transport.Answer
	}{
		{conversationGroup, ConversationRESTSpec, func(ans transport.Answer) transport.Answer { _, ans = DecodeConversationREST(ans); return ans }},
		{postsGroup, ConversationPostsRESTSpec, func(ans transport.Answer) transport.Answer { _, ans = DecodeConversationPostsREST(ans); return ans }},
	} {
		for _, path := range []string{
			"data.id", "data.title", "data.organisation", "data.organisation.id", "data.organisation.name", "data.people", "data.last_post_at", "data.unread",
			"data.project", "data.project.id", "data.project.name", "data.read_position", "data.last_post_position", "data.state",
			"meta.older", "meta.newer",
		} {
			var body map[string]any
			if err := json.Unmarshal(recordedREST(t, c.group, "ok"), &body); err != nil {
				t.Fatal(err)
			}
			if _, meta := body["meta"]; meta != strings.HasPrefix(path, "meta.") {
				continue
			}
			at, keys := body, strings.Split(path, ".")
			for _, k := range keys[:len(keys)-1] {
				at = at[k].(map[string]any)
			}
			delete(at, keys[len(keys)-1])
			payload, _ := json.Marshal(body)
			if ans := c.read(transport.Answer{Class: transport.Object, Payload: payload, Status: 200, Sent: true}); ans.OK() {
				t.Errorf("%s without %s was taken", c.spec.Name, path)
			}
		}
	}
	// A person of the list without an id: a name alone says nobody.
	var body map[string]any
	if err := json.Unmarshal(recordedREST(t, conversationGroup, "ok"), &body); err != nil {
		t.Fatal(err)
	}
	delete(body["data"].(map[string]any)["people"].([]any)[0].(map[string]any), "id")
	payload, _ := json.Marshal(body)
	if _, ans := DecodeConversationREST(transport.Answer{Class: transport.Object, Payload: payload, Status: 200, Sent: true}); ans.OK() {
		t.Error("a person without an id was taken")
	}
}

// What the spec cannot say: the posts in their order, each once, no number
// below zero.
func TestThePostsAgainstTheirOwnOrder(t *testing.T) {
	good := func() ConversationPosts {
		return ConversationPosts{Data: []ConversationPost{{ID: "a", Position: 1}, {ID: "b", Position: 3}}}
	}
	if err := CheckConversationPosts(good()); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(p *ConversationPosts){
		"newest first":        func(p *ConversationPosts) { p.Data[0].Position = 4 },
		"a position twice":    func(p *ConversationPosts) { p.Data[0].Position = 3 },
		"position 0":          func(p *ConversationPosts) { p.Data[0].Position = 0 },
		"an id twice":         func(p *ConversationPosts) { p.Data[1].ID = "a" },
		"files taken back -1": func(p *ConversationPosts) { p.Data[1].WithdrawnFiles = -1 },
	} {
		p := good()
		change(&p)
		if err := CheckConversationPosts(p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for name, change := range map[string]func(c *Conversation){
		"unread -1":             func(c *Conversation) { c.Unread = -1 },
		"read up to -1":         func(c *Conversation) { c.ReadPosition = -1 },
		"the last post is a -1": func(c *Conversation) { c.LastPostPosition = -1 },
	} {
		var c Conversation
		if CheckConversation(c) != nil {
			t.Fatal("an empty conversation is refused")
		}
		change(&c)
		if err := CheckConversation(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// N3: the read mark. Every recorded answer reaches the caller sent: how far
// the person has read and what is left unread, from a 200 alone.
func TestEveryRecordedAnswerToAReadMark(t *testing.T) {
	const group = "POST /api/v1/conversations/:id/read"
	file, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	for name, ex := range file.Contract.REST[group] {
		api, _ := restWriteCase(t, group, name)
		mark, ans := api.MarkConversationRead(context.Background(), talk, "post-1", "key-0001")
		if ans.Status != ex.Response.Status || !ans.Sent || ans.OK() != (ex.Response.Status == http.StatusOK) || (mark.ID != "") != ans.OK() {
			t.Errorf("%s: %v %d sent %v, %+v", name, ans.Class, ans.Status, ans.Sent, mark)
		}
	}
	api, sent := restWriteCase(t, group, "ok")
	mark, _ := api.MarkConversationRead(context.Background(), talk, "post-1", "key-0002")
	if want := (ConversationMark{ID: talk, ReadPosition: 3, Unread: 1, UnreadConversations: 3}); mark != want {
		t.Errorf("%+v, want %+v", mark, want)
	}
	want := recordedWrite{method: http.MethodPost, path: "/api/v1/conversations/" + talk + "/read", key: "key-0002", body: `{"up_to":"post-1"}`}
	if len(*sent) != 1 || (*sent)[0] != want {
		t.Errorf("sent %+v, want %+v", *sent, want)
	}
	for _, in := range [][2]string{{talk, ""}, {talk, "short"}, {"", "key-0003"}, {"..", "key-0003"}, {"a/b", "key-0003"}} {
		if _, ans := api.MarkConversationRead(context.Background(), in[0], "post-1", in[1]); ans.Class != transport.InvalidInput || ans.Sent {
			t.Errorf("%q: %v sent %v", in, ans.Class, ans.Sent)
		}
	}
}

// N4: a reply. Every recorded answer reaches the caller sent: the message as
// the server keeps it from a 201 alone. What the pane showed goes with it only
// when there is something to name.
func TestEveryRecordedAnswerToAReply(t *testing.T) {
	const group = "POST /api/v1/conversations/:conversation_id/posts"
	file, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	for name, ex := range file.Contract.REST[group] {
		api, _ := restWriteCase(t, group, name)
		post, ans := api.PostToConversation(context.Background(), talk, "text", "", "key-0001")
		if ans.Status != ex.Response.Status || !ans.Sent || ans.OK() != (ex.Response.Status == http.StatusCreated) || (post.ID != "") != ans.OK() {
			t.Errorf("%s: %v %d sent %v, %+v", name, ans.Class, ans.Status, ans.Sent, post)
		}
	}
	text := "Donnerstag passt.\n\nBis dann <Anna> &"
	for seen, want := range map[string]map[string]string{
		"":       {"body": text},
		"post-4": {"body": text, "seen_up_to": "post-4"},
	} {
		api, sent := restWriteCase(t, group, "ok")
		post, _ := api.PostToConversation(context.Background(), talk, text, seen, "key-0002")
		if post.Position != 5 || post.Kind != PostMessage || *post.Text != text || post.Author.ID != "00000000-0000-4000-8000-000000000011" || post.Files == nil {
			t.Errorf("%+v", post)
		}
		if len(*sent) != 1 {
			t.Fatalf("sent %+v", *sent)
		}
		var body map[string]string
		if w := (*sent)[0]; json.Unmarshal([]byte(w.body), &body) != nil || !maps.Equal(body, want) || w.method != http.MethodPost || w.path != "/api/v1/conversations/"+talk+"/posts" || w.key != "key-0002" {
			t.Errorf("sent %+v, want %v", w, want)
		}
	}
	// Since API 1.29: the files, never null where they are sent.
	for payload, want := range map[string]int{
		`{"data":{"id":"p","position":5,"kind":"message","system_event":null,"author":null,"created_at":"x","text":"t"}}`:                                     0,
		`{"data":{"id":"p","position":5,"kind":"message","system_event":null,"author":null,"created_at":"x","text":"t","files":null,"withdrawn_files":null}}`: 2,
		`{"data":{"id":"p","position":null,"kind":"message","system_event":null,"author":{"id":"a","name":null},"created_at":"x","text":null,"files":[]}}`:    1,
	} {
		if missing, err := PostToConversationSpec.Missing([]byte(payload)); err != nil || len(missing) != want {
			t.Errorf("%s: missing %q %v", payload, missing, err)
		}
	}
	api, _ := restWriteCase(t, group, "ok")
	for _, in := range [][2]string{{talk, ""}, {talk, "short"}, {"", "key-0003"}, {"..", "key-0003"}, {"a/b", "key-0003"}} {
		if _, ans := api.PostToConversation(context.Background(), in[0], "text", "", in[1]); ans.Class != transport.InvalidInput || ans.Sent {
			t.Errorf("%q: %v sent %v", in, ans.Class, ans.Sent)
		}
	}
}
