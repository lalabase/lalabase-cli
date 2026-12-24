package inboxfixture

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/contract"
	"github.com/lalabase/lalabase-cli/internal/features"
	"github.com/lalabase/lalabase-cli/internal/transport"
)

// N2: every conversation of the list opens, its last post is the message its
// row names, and every answer passes the client's own adapter and checks.
func TestEveryConversationOfTheListOpens(t *testing.T) {
	f, a, c := serve(t, Normal)
	ctx := context.Background()
	if report := reportOf(t, a, c); report.Via["conversation"] != features.REST {
		t.Fatalf("conversation via %v (missing %v)", report.Via["conversation"], report.Missing["conversation"])
	}
	list, _ := api.DecodeConversationsREST(a.ConversationsRESTAnswer(ctx, api.ConversationQuery{PerPage: 100}))
	posts := map[string]api.ConversationPosts{}
	for i, row := range list.Data {
		head, ans := api.DecodeConversationREST(a.ConversationRESTAnswer(ctx, row.ID))
		if !ans.OK() || api.CheckConversation(head) != nil || head.ID != row.ID || head.Unread != row.Unread || head.Organisation != row.Organisation || len(head.People) != len(row.People) {
			t.Fatalf("#%d: %v %q %+v", i+1, ans.Class, ans.Message, head)
		}
		page, ans := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(ctx, row.ID, api.PostsQuery{PerPage: 100}))
		if !ans.OK() || api.CheckConversationPosts(page) != nil || len(page.Data) == 0 || *page.Meta.Older {
			t.Fatalf("the posts of #%d: %v %q", i+1, ans.Class, ans.Message)
		}
		posts[row.ID] = page
		if last := page.Data[len(page.Data)-1]; last.Position != head.LastPostPosition || head.ReadPosition > last.Position || head.Unread > 0 && head.ReadPosition == head.LastPostPosition {
			t.Errorf("#%d: read %d of %d, the last post is %d, %d unread", i+1, head.ReadPosition, head.LastPostPosition, last.Position, head.Unread)
		}
		for j := len(page.Data) - 1; j >= 0; j-- {
			if p := page.Data[j]; p.Kind == api.PostMessage {
				if got, want := p.Text, row.LastMessage.Text; (got == nil) != (want == nil) || got != nil && *got != *want || len(p.Files) != row.LastMessage.FilesCount && i > 5 {
					t.Errorf("#%d ends with %+v, its row with %+v", i+1, p, row.LastMessage)
				}
				break
			}
		}
	}
	if len(posts) != ConversationCount {
		t.Fatalf("%d conversations", len(posts))
	}
	if p := posts[ConversationID(6)].Data; len(p) != 1 || len(p[0].Files) != 2 || *p[0].Files[0].ID == *p[0].Files[1].ID || *p[0].Files[1].ID != ConversationFileID(6, 2) {
		t.Errorf("#6: %+v", p)
	}
	if p := posts[ConversationID(5)].Data; len(p) != 2 || p[0].Files[0].Filename != HostileFileName || p[1].Kind != api.PostSystem {
		t.Errorf("#5: %+v", p)
	}
	if p := posts[ConversationID(6)].Data; len(p) != 1 || p[0].Text != nil || len(p[0].Files) != 2 {
		t.Errorf("#6: %+v", p)
	}
	if p := posts[ConversationID(LongConversation)].Data; len(p) != LongConversationPosts || p[1].Author.ID == p[0].Author.ID {
		t.Errorf("the long one: %d posts", len(p))
	}
	// The server's page is the newest 30, and says that there are older ones.
	page, ans := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(ctx, ConversationID(LongConversation), api.PostsQuery{}))
	if !ans.OK() || len(page.Data) != 30 || page.Data[29].Position != LongConversationPosts || !*page.Meta.Older || page.Meta.Newer {
		t.Fatalf("the newest page: %v, %d posts, %+v", ans.Class, len(page.Data), page.Meta)
	}
	if _, ans := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(ctx, ConversationID(1), api.PostsQuery{PerPage: 101})); ans.Class != transport.InvalidInput {
		t.Errorf("101 posts: %v", ans.Class)
	}
	// The other bound: one post is a page, none is refused (the adapter
	// sends no per_page for 0, so it goes out by hand).
	if page, ans := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(ctx, ConversationID(1), api.PostsQuery{PerPage: 1})); !ans.OK() || len(page.Data) != 1 || !*page.Meta.Older {
		t.Errorf("1 post: %v, %d posts", ans.Class, len(page.Data))
	}
	if ans := c.Get(ctx, "/api/v1/conversations/"+ConversationID(1)+"/posts?per_page=0"); ans.Class != transport.InvalidInput {
		t.Errorf("0 posts: %v", ans.Class)
	}
	if last := f.Requests()[len(f.Requests())-1]; last.Route != "conversations.posts" {
		t.Errorf("logged as %q", last.Route)
	}
	none := ConversationID(ConversationCount + 1)
	if _, ans := api.DecodeConversationREST(a.ConversationRESTAnswer(ctx, none)); ans.Class != transport.NotFound {
		t.Errorf("one that is not there: %v", ans.Class)
	}
	if _, ans := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(ctx, none, api.PostsQuery{PerPage: 30})); ans.Class != transport.NotFound {
		t.Errorf("its posts: %v", ans.Class)
	}
	before, err := New(Normal, contract.Raw(), BeforeR1())
	if err != nil {
		t.Fatal(err)
	}
	old, _ := clientOf(t, before)
	if _, ans := api.DecodeConversationREST(old.ConversationRESTAnswer(ctx, ConversationID(1))); ans.Class != transport.NotFound {
		t.Errorf("before R1: %v", ans.Class)
	}
}

// The pages beside a post, as the server cuts them: by position, the ones
// right before it or right after it. Both cursors at once are refused.
func TestThePagesOfTheLongConversation(t *testing.T) {
	_, a, c := serve(t, Normal)
	for name, c := range map[string]struct {
		q           api.PostsQuery
		first, last int
		older       string
		newer       bool
	}{
		"before":           {api.PostsQuery{PerPage: 30, Before: 41}, 11, 40, "true", true},
		"the oldest ones":  {api.PostsQuery{PerPage: 30, Before: 11}, 1, 10, "false", true},
		"after":            {api.PostsQuery{PerPage: 100, After: 68}, 69, 70, "not asked", false},
		"after, in two":    {api.PostsQuery{PerPage: 40, After: 10}, 11, 50, "not asked", true},
		"nothing after it": {api.PostsQuery{PerPage: 100, After: 70}, 0, 0, "not asked", false},
	} {
		page, ans := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(context.Background(), ConversationID(LongConversation), c.q))
		first, last, older := 0, 0, "not asked"
		if n := len(page.Data); n > 0 {
			first, last = page.Data[0].Position, page.Data[n-1].Position
		}
		if page.Meta.Older != nil {
			older = strconv.FormatBool(*page.Meta.Older)
		}
		if !ans.OK() || api.CheckConversationPosts(page) != nil || first != c.first || last != c.last || older != c.older || page.Meta.Newer != c.newer {
			t.Errorf("%s: %v %q, %d to %d, older %s, newer %v", name, ans.Class, ans.Message, first, last, older, page.Meta.Newer)
		}
	}
	if ans := a.ConversationPostsRESTAnswer(context.Background(), ConversationID(1), api.PostsQuery{Before: 3, After: 1}); ans.Class != transport.InvalidInput {
		t.Errorf("both cursors: %v", ans.Class)
	}
	// A cursor below 0 is refused, not taken for none (the adapter sends no
	// cursor of 0 or less, so it goes out by hand).
	for _, cursor := range []string{"before", "after"} {
		if ans := c.Get(context.Background(), "/api/v1/conversations/"+ConversationID(1)+"/posts?"+cursor+"=-1"); ans.Class != transport.InvalidInput {
			t.Errorf("%s -1: %v", cursor, ans.Class)
		}
	}
}

// Say is somebody writing while the client runs: the newest post, one unread
// message more in the head, the row and the counts, the row first in the list.
func TestSomebodyWritesInAConversation(t *testing.T) {
	f, a, _ := serve(t, Normal)
	ctx := context.Background()
	f.Say(LongConversation, "One more.")
	list, _ := api.DecodeConversationsREST(a.ConversationsRESTAnswer(ctx, api.ConversationQuery{PerPage: 100}))
	if r := list.Data[0]; r.ID != ConversationID(LongConversation) || r.Unread != 1 || *r.LastMessage.Text != "One more." || r.LastMessage.Own || r.LastPostAt <= list.Data[1].LastPostAt {
		t.Errorf("the row: %+v", r)
	}
	if len(list.Data) != ConversationCount || list.Meta.Unread != UnreadConversations+1 {
		t.Errorf("%d rows, %d unread", len(list.Data), list.Meta.Unread)
	}
	head, _ := api.DecodeConversationREST(a.ConversationRESTAnswer(ctx, ConversationID(LongConversation)))
	if head.Unread != 1 || head.LastPostPosition != LongConversationPosts+1 || head.ReadPosition != LongConversationPosts || head.LastPostAt != list.Data[0].LastPostAt {
		t.Errorf("the head: %+v", head)
	}
	page, _ := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(ctx, ConversationID(LongConversation), api.PostsQuery{After: LongConversationPosts}))
	if len(page.Data) != 1 || *page.Data[0].Text != "One more." || page.Data[0].Author.Name != "Ben Berger" || page.Data[0].CreatedAt != head.LastPostAt || api.CheckConversationPosts(page) != nil {
		t.Errorf("the post: %+v", page)
	}
}

// The read mark (N3) as the core carries it out: forward alone, up to a post of
// the conversation, and what others wrote behind it stays unread in the head,
// the row and the counts. A key seen before answers the same again.
func TestTheReadMarkMovesForwardAlone(t *testing.T) {
	f, a, _ := serve(t, Normal)
	ctx := context.Background()
	id := ConversationID(1)
	page, _ := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(ctx, id, api.PostsQuery{}))
	post := func(position int) string { return page.Data[position-1].ID }
	for i, c := range []struct {
		upTo, key               string
		read, unread, all, left int
		inbox                   int
	}{
		{post(3), "key-00000001", 3, 1, UnreadConversations, 1, RowsA},
		{post(1), "key-00000002", 3, 1, UnreadConversations, 1, RowsA},
		{post(4), "key-00000003", 4, 0, UnreadConversations - 1, 0, RowsA - 1},
		{post(3), "key-00000001", 3, 1, UnreadConversations, 0, RowsA - 1}, // the first answer again
	} {
		mark, ans := a.MarkConversationRead(ctx, id, c.upTo, c.key)
		if want := (api.ConversationMark{ID: id, ReadPosition: c.read, Unread: c.unread, UnreadConversations: c.all}); mark != want || ans.Status != http.StatusOK {
			t.Errorf("%d: %d %+v, want %+v", i, ans.Status, mark, want)
		}
		head, _ := api.DecodeConversationREST(a.ConversationRESTAnswer(ctx, id))
		list, _ := api.DecodeConversationsREST(a.ConversationsRESTAnswer(ctx, api.ConversationQuery{}))
		if head.Unread != c.left || list.Data[0].Unread != c.left {
			t.Errorf("%d: %d unread in the head, %d in the row, want %d", i, head.Unread, list.Data[0].Unread, c.left)
		}
		// The inbox row about it goes once nothing is left to read (N5).
		if inbox, _ := a.Notifications(ctx, api.NotificationQuery{Status: "unread", OrganisationID: OrgA}); inbox.Meta.UnreadTotal != c.inbox {
			t.Errorf("%d: %d in the inbox, want %d", i, inbox.Meta.UnreadTotal, c.inbox)
		}
	}
	if n := len(f.Mutations()); n != 3 {
		t.Errorf("%d marks carried out", n)
	}
	if _, ans := a.MarkConversationRead(ctx, id, post(4), "key-00000001"); ans.Class != transport.InvalidInput {
		t.Errorf("a key with another post: %v", ans.Class)
	}
	if _, ans := a.MarkConversationRead(ctx, id, TicketID(ProjectWebsite, 1), "key-00000004"); ans.Class != transport.Refused || ans.Reason != "invalid_post" || !sameJSON(t, ans.Message, recordedRefusal(t, "POST /api/v1/conversations/:id/read", "refused_invalid_post")) {
		t.Errorf("a post of nothing: %v %q %s", ans.Class, ans.Reason, ans.Message)
	}
	if _, ans := a.MarkConversationRead(ctx, ConversationID(ConversationCount+1), post(4), "key-00000005"); ans.Class != transport.NotFound {
		t.Errorf("no conversation: %v", ans.Class)
	}
	// A system entry behind the mark is not unread.
	system, _ := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(ctx, ConversationID(5), api.PostsQuery{}))
	if mark, ans := a.MarkConversationRead(ctx, ConversationID(5), system.Data[0].ID, "key-00000008"); !ans.OK() || mark.ReadPosition != 1 || mark.Unread != 0 {
		t.Errorf("before a system entry: %v %+v", ans.Class, mark)
	}
	readOnly, b, _ := serve(t, ReadOnly)
	if _, ans := b.MarkConversationRead(ctx, id, post(4), "key-00000006"); ans.Class != transport.ReadOnly || len(readOnly.Mutations()) != 0 {
		t.Errorf("a read-only token: %v", ans.Class)
	}
	lost, l, _ := serve(t, Lost)
	if _, ans := l.MarkConversationRead(ctx, id, post(4), "key-00000007"); ans.Class != transport.Temporary || !ans.Sent || len(lost.Mutations()) != 1 {
		t.Errorf("an answer lost: %v sent %v, %d marks", ans.Class, ans.Sent, len(lost.Mutations()))
	}
	// A server before R1 has no conversations to mark.
	before, err := New(Normal, contract.Raw(), BeforeR1())
	if err != nil {
		t.Fatal(err)
	}
	old, _ := clientOf(t, before)
	if _, ans := old.MarkConversationRead(ctx, id, post(4), "key-00000009"); ans.Class != transport.NotFound || len(before.Mutations()) != 0 {
		t.Errorf("before R1: %v, %d marks", ans.Class, len(before.Mutations()))
	}
}

// A reply (N4) as the core carries it out: the message is the newest of its
// conversation and the first of the list, nobody's unread here, and what the
// person had seen is read with it, no more. A key seen before answers the same
// message and writes none.
func TestAReplyIsWrittenOnce(t *testing.T) {
	f, a, _ := serve(t, Normal)
	ctx := context.Background()
	id := ConversationID(1)
	page, _ := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(ctx, id, api.PostsQuery{}))
	first, ans := a.PostToConversation(ctx, id, "\n Yes. \r\nThursday <10> \n", "", "key-00000001")
	if !ans.OK() || ans.Status != http.StatusCreated || first.Position != 5 || *first.Text != " Yes. \nThursday <10> " || first.Author.ID != page.Data[1].Author.ID {
		t.Fatalf("%v %+v", ans.Class, first)
	}
	again, _ := a.PostToConversation(ctx, id, "\n Yes. \r\nThursday <10> \n", "", "key-00000001")
	if again.ID != first.ID || len(f.Mutations()) != 1 {
		t.Errorf("a second message %+v, %d written", again, len(f.Mutations()))
	}
	if _, ans := a.PostToConversation(ctx, id, "Other words", "", "key-00000001"); ans.Class != transport.InvalidInput {
		t.Errorf("a key with another text: %v", ans.Class)
	}
	if _, ans := a.PostToConversation(ctx, ConversationID(3), "\n Yes. \r\nThursday <10> \n", "", "key-00000001"); ans.Class != transport.InvalidInput {
		t.Errorf("a key in another conversation: %v", ans.Class)
	}
	head, _ := api.DecodeConversationREST(a.ConversationRESTAnswer(ctx, id))
	if head.Unread != 2 || head.ReadPosition != 1 || head.LastPostPosition != 5 {
		t.Errorf("nothing was seen: %+v", head)
	}
	f.Say(1, "Fine.")
	second, _ := a.PostToConversation(ctx, id, "Good.", page.Data[3].ID, "key-00000002")
	head, _ = api.DecodeConversationREST(a.ConversationRESTAnswer(ctx, id))
	list, _ := api.DecodeConversationsREST(a.ConversationsRESTAnswer(ctx, api.ConversationQuery{}))
	row := list.Data[0]
	if second.Position != 7 || head.Unread != 1 || head.ReadPosition != 4 || row.ID != id || row.Unread != 1 || row.LastPostAt != second.CreatedAt || !row.LastMessage.Own || *row.LastMessage.Text != "Good." {
		t.Errorf("%+v\n%+v\n%+v", second, head, row)
	}
	const group = "POST /api/v1/conversations/:conversation_id/posts"
	for name, c := range map[string]struct{ id, text, seen, reason, body string }{
		"blank":               {id, " \n", "", "blank_body", string(recordedRefusal(t, group, "refused_blank_body"))},
		"alone":               {ConversationID(2), "Hello?", "", "alone", string(recordedRefusal(t, group, "refused_alone"))},
		"blank and alone":     {ConversationID(2), "", "", "blank_body", string(recordedRefusal(t, group, "refused_blank_body"))},
		"a post of elsewhere": {id, "Yes", TicketID(ProjectWebsite, 1), "invalid_post", string(recordedRefusal(t, "POST /api/v1/conversations/:id/read", "refused_invalid_post"))},
	} {
		if _, ans := a.PostToConversation(ctx, c.id, c.text, c.seen, "key-"+strings.ReplaceAll(name, " ", "-")+"-01"); ans.Class != transport.Refused || ans.Reason != c.reason || !sameJSON(t, ans.Message, []byte(c.body)) {
			t.Errorf("%s: %v %q %s", name, ans.Class, ans.Reason, ans.Message)
		}
	}
	if _, ans := a.PostToConversation(ctx, ConversationID(ConversationCount+1), "Yes", "", "key-00000003"); ans.Class != transport.NotFound {
		t.Errorf("no conversation: %v", ans.Class)
	}
	if n := len(f.Mutations()); n != 2 {
		t.Errorf("%d messages written", n)
	}
	readOnly, b, _ := serve(t, ReadOnly)
	if _, ans := b.PostToConversation(ctx, id, "Yes", "", "key-00000004"); ans.Class != transport.ReadOnly || len(readOnly.Mutations()) != 0 {
		t.Errorf("a read-only token: %v", ans.Class)
	}
	lost, l, _ := serve(t, Lost)
	if _, ans := l.PostToConversation(ctx, id, "Yes", "", "key-00000005"); ans.Class != transport.Temporary || !ans.Sent || len(lost.Mutations()) != 1 {
		t.Errorf("an answer lost: %v sent %v, %d written", ans.Class, ans.Sent, len(lost.Mutations()))
	}
	// Refusals: the other reader leaves while the person writes.
	_, r, _ := serve(t, Refusals)
	before, _ := api.DecodeConversationREST(r.ConversationRESTAnswer(ctx, ConversationID(3)))
	_, ans = r.PostToConversation(ctx, ConversationID(3), "Yes", "", "key-00000006")
	after, _ := api.DecodeConversationREST(r.ConversationRESTAnswer(ctx, ConversationID(3)))
	if before.State != "open" || ans.Reason != "alone" || after.State != "alone" {
		t.Errorf("%q, refused as %q, then %q", before.State, ans.Reason, after.State)
	}
	// Nobody leaves the others.
	if _, ans := r.PostToConversation(ctx, id, "Yes", "", "key-00000007"); !ans.OK() {
		t.Errorf("another conversation in refusals: %v %q", ans.Class, ans.Reason)
	}
}

// recordedRefusal is the body the core answered a case of a write with.
func recordedRefusal(t *testing.T, group, name string) []byte {
	t.Helper()
	file, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	ex, ok := file.Contract.REST[group][name]
	if !ok {
		t.Fatalf("no recorded case %q", name)
	}
	return ex.Response.Body
}

// sameJSON: a and b say the same in JSON.
func sameJSON(t *testing.T, a string, b []byte) bool {
	t.Helper()
	var x, y any
	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}
