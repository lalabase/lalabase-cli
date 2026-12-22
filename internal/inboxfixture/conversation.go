package inboxfixture

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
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
		files := 0
		recordedFile := func(name string) map[string]any {
			f := maps.Clone(template[2]["files"].([]any)[0].(map[string]any))
			files++
			f["id"], f["filename"] = ConversationFileID(n, files), name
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

// ConversationFileID is the id of file i of conversation n, both from 1, where
// the contract records none.
func ConversationFileID(n, i int) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", 850_000+n*100+i)
}

// Say is somebody else writing in conversation n (from 1) while a client runs:
// the newest post of all, one unread message more.
func (f *Fixture) Say(n int, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.write(ConversationID(n), text, false)
}

// write puts a message at the end of a conversation, the newest of all: the
// person's own, or Ben's, which is one unread more. What was served before is
// not changed under its reader: the maps are copies. Called with f.mu held.
func (f *Fixture) write(id, text string, own bool) map[string]any {
	recorded, unread := f.talks[ConversationID(1)].posts, 1
	post := maps.Clone(recorded[0])
	if own {
		post, unread = maps.Clone(recorded[1]), 0
	}
	newest, err := time.Parse(time.RFC3339, f.conversations[0]["last_post_at"].(string))
	if err != nil {
		panic(err) // the fixture's own time
	}
	at := newest.Add(time.Minute).Format(time.RFC3339)
	old := f.talks[id]
	t := &talk{head: maps.Clone(old.head), posts: slices.Clone(old.posts)}
	last := t.posts[len(t.posts)-1]
	position := intOf(last["position"]) + 1
	post["id"], post["position"], post["text"], post["created_at"] = conversationPostID(conversationNumber(id), position), position, text, at
	t.posts = append(t.posts, post)
	t.head["last_post_position"], t.head["last_post_at"], t.head["unread"] = position, at, intOf(t.head["unread"])+unread
	f.talks[id] = t

	i := slices.IndexFunc(f.conversations, func(row map[string]any) bool { return row["id"] == id })
	row := maps.Clone(f.conversations[i])
	message := maps.Clone(row["last_message"].(map[string]any))
	message["text"], message["author"], message["own"], message["files_count"] = text, post["author"], own, 0
	row["last_post_at"], row["unread"], row["last_message"] = at, t.head["unread"], message
	f.conversations = append([]map[string]any{row}, slices.Delete(slices.Clone(f.conversations), i, i+1)...)
	return post
}

// intOf is a number of the fixture's or of the decoded contract.
func intOf(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	panic(fmt.Sprintf("inbox fixture: %v is no number", v))
}

// talkOf is the conversation opened, nil for none.
func (f *Fixture) talkOf(id string) *talk {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.talks[id]
}

// restConversation is GET /api/v1/conversations/:id.
func (f *Fixture) restConversation(w http.ResponseWriter, req Request, id string) {
	t := f.talkOf(id)
	if t == nil {
		restError(w, req, f, http.StatusNotFound, "not_found", "")
		return
	}
	restObject(w, req, f, map[string]any{"data": t.head})
}

// restConversationPosts is GET /api/v1/conversations/:id/posts, oldest first:
// the newest posts, or with a cursor those right before or right after the
// post of that position.
func (f *Fixture) restConversationPosts(w http.ResponseWriter, r *http.Request, req Request, id string) {
	t := f.talkOf(id)
	if t == nil {
		restError(w, req, f, http.StatusNotFound, "not_found", "")
		return
	}
	perPage, before, after := 30, -1, -1
	for name, v := range map[string]*int{"per_page": &perPage, "before": &before, "after": &after} {
		if raw := r.URL.Query().Get(name); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 || name == "per_page" && (n < 1 || n > 100) {
				restError(w, req, f, http.StatusBadRequest, "invalid_input", "invalid "+name)
				return
			}
			*v = n
		}
	}
	if before >= 0 && after >= 0 {
		restError(w, req, f, http.StatusBadRequest, "invalid_input", "before and after exclude each other")
		return
	}
	// index is the place of the first post at position p or behind it.
	index := func(p int) int {
		i, _ := slices.BinarySearchFunc(t.posts, p, func(post map[string]any, p int) int { return cmp.Compare(intOf(post["position"]), p) })
		return i
	}
	from, to := 0, len(t.posts)
	if before >= 0 {
		to = index(before)
	}
	if after >= 0 {
		from = index(after + 1)
		to = min(to, from+perPage)
	} else {
		from = max(0, to-perPage)
	}
	meta := map[string]any{"older": from > 0, "newer": to < len(t.posts)}
	if after >= 0 {
		meta["older"] = nil
	}
	restObject(w, req, f, map[string]any{"data": append([]map[string]any{}, t.posts[from:to]...), "meta": meta})
}

// textInvalidPost is the core's sentence for a post of no use, as recorded.
const textInvalidPost = "Diese Nachricht gehört nicht zu der Unterhaltung."

// markConversation is POST /api/v1/conversations/:id/read (N3): the person's
// mark moves forward to the post named, never back, and what others wrote
// behind it stays unread. The inbox row about the conversation is read with it
// once nothing is left. What was served before is not changed: the maps are
// copies.
func (f *Fixture) markConversation(w http.ResponseWriter, r *http.Request, req Request) {
	id := recordWrite(r.URL.Path, "conversations", "read")
	var body struct {
		UpTo string `json:"up_to"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&body); err != nil || !f.r1 {
		restError(w, req, f, http.StatusNotFound, "not_found", "")
		return
	}
	req.Route, req.Args = "conversations.read", map[string]any{"id": id, "up_to": body.UpTo}
	key := r.Header.Get("Idempotency-Key")
	if f.restWriteGate(w, req, key, "read:"+id, http.StatusOK) {
		return
	}
	f.mu.Lock()
	t := f.talks[id]
	if t == nil {
		f.mu.Unlock()
		restError(w, req, f, http.StatusNotFound, "not_found", "")
		return
	}
	i := slices.IndexFunc(t.posts, func(p map[string]any) bool { return p["id"] == body.UpTo })
	if i < 0 {
		f.mu.Unlock()
		f.restRefused(w, req, "invalid_post", textInvalidPost)
		return
	}
	mark := f.readTo(id, intOf(t.posts[i]["position"]))
	f.mutations = append(f.mutations, Mutation{Kind: MutationRead, Conversation: id, Key: key})
	f.remember(key, req.Args, mark)
	f.mu.Unlock()
	if f.answerDue(w, r, req) {
		f.restWritten(w, req, http.StatusOK, mark)
	}
}

// readTo moves the person's mark of a conversation forward to position and
// answers how it stands. Called with f.mu held.
func (f *Fixture) readTo(id string, position int) map[string]any {
	old := f.talks[id]
	position = max(position, intOf(old.head["read_position"]))
	unread := 0
	for _, p := range old.posts {
		author, _ := p["author"].(map[string]any)
		if intOf(p["position"]) > position && p["kind"] == "message" && (author == nil || author["id"] != f.meID) {
			unread++
		}
	}
	t := &talk{head: maps.Clone(old.head), posts: old.posts}
	t.head["read_position"], t.head["unread"] = position, unread
	f.talks[id] = t
	rows, left := slices.Clone(f.conversations), 0
	for n, row := range rows {
		if row["id"] == id {
			row = maps.Clone(row)
			row["unread"], rows[n] = unread, row
		}
		if intOf(row["unread"]) > 0 {
			left++
		}
	}
	f.conversations = rows
	if unread == 0 {
		f.readRowsAbout("notifiable", id)
	}
	return map[string]any{"id": id, "read_position": position, "unread": unread, "unread_conversations": left}
}

// The core's sentences for a reply it refuses, as recorded.
const (
	textBlankBody = "Bitte schreibe eine Nachricht."
	textAlone     = "In dieser Unterhaltung ist sonst niemand mehr."
)

// refusedReply is the conversation whose other reader leaves while the person
// writes, in the Refusals scenario: it says that it is open, and refuses.
const refusedReply = 3

// replyInConversation is POST /api/v1/conversations/:id/posts (N4), in the
// core's order: the conversation, a text, somebody else who reads, and the post
// seen, up to which the person has read then. The message itself is behind the
// mark and counts for nobody here.
func (f *Fixture) replyInConversation(w http.ResponseWriter, r *http.Request, req Request) {
	id := recordWrite(r.URL.Path, "conversations", "posts")
	var body struct {
		Body     string `json:"body"`
		SeenUpTo string `json:"seen_up_to"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&body); err != nil || !f.r1 {
		restError(w, req, f, http.StatusNotFound, "not_found", "")
		return
	}
	req.Route, req.Args = "conversations.post", map[string]any{"conversation_id": id, "body": body.Body, "seen_up_to": body.SeenUpTo}
	key := r.Header.Get("Idempotency-Key")
	if f.restWriteGate(w, req, key, "reply:"+id, http.StatusCreated) {
		return
	}
	f.mu.Lock()
	t := f.talks[id]
	if t == nil {
		f.mu.Unlock()
		restError(w, req, f, http.StatusNotFound, "not_found", "")
		return
	}
	if f.scenario == Refusals && id == ConversationID(refusedReply) {
		t = &talk{head: maps.Clone(t.head), posts: t.posts}
		t.head["state"], f.talks[id] = "alone", t
	}
	seen := slices.IndexFunc(t.posts, func(p map[string]any) bool { return p["id"] == body.SeenUpTo })
	reason, sentence := "", ""
	switch text := plainText(body.Body); {
	case text == "":
		reason, sentence = "blank_body", textBlankBody
	case t.head["state"] == "alone":
		reason, sentence = "alone", textAlone
	case body.SeenUpTo != "" && seen < 0:
		reason, sentence = "invalid_post", textInvalidPost
	}
	if reason != "" {
		f.mu.Unlock()
		f.restRefused(w, req, reason, sentence)
		return
	}
	post := f.write(id, plainText(body.Body), true)
	if seen >= 0 {
		f.readTo(id, intOf(t.posts[seen]["position"]))
	}
	f.mutations = append(f.mutations, Mutation{Kind: MutationReply, Conversation: id, Key: key})
	f.remember(key, req.Args, post)
	f.mu.Unlock()
	if f.answerDue(w, r, req) {
		f.restWritten(w, req, http.StatusCreated, post)
	}
}
