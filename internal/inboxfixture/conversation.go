package inboxfixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"time"
)

// One conversation over REST (N2), in the shape the core sends it: what it is
// and its posts. #1, #2 and #4 are as the contract records them (four posts,
// one with a file; a person who is alone; a writer who is gone), #3 has one
// post of the person's own, #5 a message, a file and a system entry that try
// to reach the terminal, #6 two files without a word, LongConversation more
// posts than a page holds, every other one post.

const (
	// LongConversation has LongConversationPosts posts.
	LongConversation      = 7
	LongConversationPosts = 70

	// HostileFileName is that of the file in conversation #5.
	HostileFileName = "in\x1b[2Jvoice\u202e.pdf"
)

// talk is one conversation: what it is and its posts, the oldest first.
type talk struct {
	head  map[string]any
	posts []map[string]any
}

// recordedTalk is the data of a recorded answer about one conversation.
func recordedTalk[T any](file contractFile, group, name string) (T, error) {
	var out struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(file.Contract.REST[group][name].Response.Body, &out); err != nil {
		return out.Data, errors.New("inbox fixture: the contract copy does not record " + group + " " + name)
	}
	return out.Data, nil
}

// conversationTalks makes every conversation of the list from its row and the
// recorded ones, by id.
func conversationTalks(file contractFile, rows []map[string]any) (map[string]*talk, error) {
	const show, posts = "GET /api/v1/conversations/:id", "GET /api/v1/conversations/:conversation_id/posts"
	heads, talks := []string{"ok", "ok_alone", "ok_untitled", "ok_author_gone"}, []string{"ok", "ok_system_entry", "", "ok_author_gone"}
	template, err := recordedTalk[[]map[string]any](file, posts, "ok")
	if err != nil || len(template) != 4 {
		return nil, errors.New("inbox fixture: the contract copy records no posts of a conversation")
	}
	me := template[1]["author"]
	out := map[string]*talk{}
	for i, row := range rows {
		n, t := i+1, &talk{head: maps.Clone(row)}
		last := row["last_message"].(map[string]any)
		author := last["author"]
		texts := []any{last["text"]}
		if n == LongConversation {
			texts = nil
			for p := 1; p < LongConversationPosts; p++ {
				texts = append(texts, fmt.Sprintf("Message %d of a long conversation.", p))
			}
			texts = append(texts, last["text"])
		}
		end, err := time.Parse(time.RFC3339, row["last_post_at"].(string))
		if err != nil {
			return nil, err
		}
		for p, text := range texts {
			post := maps.Clone(template[0])
			post["id"], post["position"], post["text"], post["author"] = conversationPostID(n, p+1), p+1, text, author
			if p < len(texts)-1 && p%2 == 1 {
				post["author"] = me
			}
			post["created_at"] = end.Add(time.Duration(p+1-len(texts)) * time.Minute).Format(time.RFC3339)
			t.posts = append(t.posts, post)
		}
		recordedFile := func(name string) map[string]any {
			f := maps.Clone(template[2]["files"].([]any)[0].(map[string]any))
			f["filename"] = name
			return f
		}
		switch n {
		case 5:
			t.posts[0]["files"] = []any{recordedFile(HostileFileName)}
			entry := maps.Clone(t.posts[0])
			entry["id"], entry["position"], entry["kind"], entry["system_event"], entry["text"], entry["files"] = conversationPostID(n, 2), 2, "system", "participant_added", nil, []any{}
			t.posts = append(t.posts, entry)
		case 6:
			t.posts[0]["files"] = []any{recordedFile("floor plan.pdf"), recordedFile("offer.pdf")}
		}
		t.head["project"], t.head["state"] = nil, "open"
		if n <= len(heads) {
			if t.head, err = recordedTalk[map[string]any](file, show, heads[i]); err != nil {
				return nil, err
			}
			if talks[i] != "" {
				if t.posts, err = recordedTalk[[]map[string]any](file, posts, talks[i]); err != nil {
					return nil, err
				}
			}
		} else {
			t.head["last_post_position"], t.head["read_position"] = len(t.posts), len(t.posts)
			if row["unread"] != 0 {
				t.head["read_position"] = 0
			}
		}
		out[ConversationID(n)] = t
	}
	return out, nil
}

// conversationPostID is the id of post p of conversation n, both from 1, where
// the contract records none.
func conversationPostID(n, p int) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", 500_000+n*1000+p)
}

// restConversation is GET /api/v1/conversations/:id.
func (f *Fixture) restConversation(w http.ResponseWriter, req Request, id string) {
	t := f.talks[id]
	if t == nil {
		restError(w, req, f, http.StatusNotFound, "not_found", "")
		return
	}
	restObject(w, req, f, map[string]any{"data": t.head})
}

// restConversationPosts is GET /api/v1/conversations/:id/posts: the newest
// posts, oldest first.
func (f *Fixture) restConversationPosts(w http.ResponseWriter, r *http.Request, req Request, id string) {
	t := f.talks[id]
	if t == nil {
		restError(w, req, f, http.StatusNotFound, "not_found", "")
		return
	}
	perPage := 30
	if raw := r.URL.Query().Get("per_page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			restError(w, req, f, http.StatusBadRequest, "invalid_input", "invalid per_page")
			return
		}
		perPage = n
	}
	from := max(0, len(t.posts)-perPage)
	restObject(w, req, f, map[string]any{
		"data": t.posts[from:],
		"meta": map[string]any{"older": from > 0, "newer": false},
	})
}
