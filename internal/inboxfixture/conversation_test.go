package inboxfixture

import (
	"context"
	"testing"

	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/contract"
	"github.com/gboyke/lalabase-cli/internal/features"
	"github.com/gboyke/lalabase-cli/internal/transport"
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
		page, ans := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(ctx, row.ID, 100))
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
	page, ans := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(ctx, ConversationID(LongConversation), 0))
	if !ans.OK() || len(page.Data) != 30 || page.Data[29].Position != LongConversationPosts || !*page.Meta.Older || page.Meta.Newer {
		t.Fatalf("the newest page: %v, %d posts, %+v", ans.Class, len(page.Data), page.Meta)
	}
	if _, ans := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(ctx, ConversationID(1), 101)); ans.Class != transport.InvalidInput {
		t.Errorf("101 posts: %v", ans.Class)
	}
	// The other bound: one post is a page, none is refused (the adapter
	// sends no per_page for 0, so it goes out by hand).
	if page, ans := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(ctx, ConversationID(1), 1)); !ans.OK() || len(page.Data) != 1 || !*page.Meta.Older {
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
	if _, ans := api.DecodeConversationPostsREST(a.ConversationPostsRESTAnswer(ctx, none, 30)); ans.Class != transport.NotFound {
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
