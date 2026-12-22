package ui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/gateway"
	"github.com/gboyke/lalabase-cli/internal/present"
	"github.com/gboyke/lalabase-cli/internal/queue"
	"github.com/gboyke/lalabase-cli/internal/transport"
	"github.com/gboyke/lalabase-cli/internal/ui/view"
	"github.com/gboyke/lalabase-cli/internal/uitext"
)

// The read mark (N3) follows the focus: a conversation that has it and stands
// there with its newest post is marked as read up to that post. Nothing is
// marked for a row the cursor rests on, from the memory, below what is in
// sight, or under a read-only token.
//
// The action is the person's Enter: a newest post is marked once, with one key,
// and a mark that did not go through waits for the next Enter, arrow or R,
// which sends it with the same key. One mark of a conversation is out at a
// time. An end nobody knows is read again, never sent again by itself.
//
// The server says what is unread, and nothing here computes it: the answer to
// the mark, or a read when that answer may be the older of the two. The line
// "n new" is the head's as it was read, so it outlives the mark and goes with
// the next read of the head.

// conversationMark is the last mark of one conversation.
type conversationMark struct {
	id                uint64
	org, conversation string
	// post is the newest post when it went out, at position; key is the
	// idempotency key of that post's mark.
	post     string
	position int
	key      string
	// unread: the conversation counted as unread when the mark went out.
	unread bool
	// running: its end is not known yet. again: the person asked once more
	// after the end.
	running, again bool
	// older: the numbers of a success may be older than what is known. The key
	// was used before, and the server answers it as it did first; or a read of
	// the same numbers landed while the mark was out.
	older bool
	// err says why the person may still see the conversation as unread.
	err    present.Inline
	cancel context.CancelFunc
}

// readMarkAllowed: the token may write, and the server has the mark.
func (a *app) readMarkAllowed() bool {
	return a.tokenWrites() && a.on("conversation_read") && a.deps.Gateway != nil
}

// dueMark is the conversation to mark now and its newest post, nil for none.
func (m Model) dueMark() (*conversationDetail, api.ConversationPost) {
	var none api.ConversationPost
	a := m.app
	if a == nil || a.expired || a.messages == nil || m.focus != view.Object || m.mode != Navigate {
		return nil, none
	}
	d := m.shownConversation()
	if d == nil || !d.head.holds() || !d.posts.holds() || d.below || len(d.posts.page.Data) == 0 || !a.readMarkAllowed() {
		return nil, none
	}
	post := d.posts.page.Data[len(d.posts.page.Data)-1]
	if c := a.conversationMarks[d.id]; c != nil && (c.running || c.post == post.ID && !c.again) {
		return nil, none
	}
	if post.Position <= d.head.record.ReadPosition || a.pending(d.head.key) || a.postsOut(d) || m.small() {
		return nil, none
	}
	return d, post
}

// markShown sends the mark that is due. It is asked after every message: a read
// that landed, the focus, a scroll to the end and a closed dialog each make one
// due, and the state alone says so.
func (m Model) markShown() tea.Cmd {
	d, post := m.dueMark()
	if d == nil {
		return nil
	}
	a := m.app
	a.nextOp++
	ctx, cancel := context.WithCancel(a.base)
	c := &conversationMark{
		id: a.nextOp, org: d.head.key.Organisation, conversation: d.id, post: post.ID, position: post.Position,
		unread: d.head.record.Unread > 0, running: true, cancel: cancel,
	}
	if last := a.conversationMarks[d.id]; last != nil && last.post == post.ID {
		c.key, c.older = last.key, true
	} else {
		c.key = a.idempotencyKey("read", c.id)
	}
	a.conversationMarks[d.id] = c
	return a.deps.Gateway.Write(ctx, gateway.WriteTicket{
		Session: a.session, Op: c.id, Kind: gateway.MarkConversation, Key: c.key,
		Conversation: c.conversation, Value: c.post, Position: c.position,
	})
}

// markAgain: the person asked for the conversation in the pane once more, so a
// mark of it that ended without success may go out again, and the head that
// lands next is theirs, even one a mark asked for. A mark still on its way is
// not asked for again: its end is shown first.
func (a *app) markAgain() {
	if d := a.conversation; d != nil {
		d.head.ownRead = false
		if c := a.conversationMarks[d.id]; c != nil && !c.running {
			c.again = true
		}
	}
}

// overtakeMarks: numbers that a mark on its way answers too were read, those of
// one conversation or, with no id, of a list ("" for that of all).
func (a *app) overtakeMarks(org, id string) {
	for _, c := range a.conversationMarks {
		if (id == "" || id == c.conversation) && (org == "" || org == c.org) {
			c.older = true
		}
	}
}

// receiveConversationMark files the end of a mark under the mark it is of,
// whatever the pane shows now. A 401 ends the session first.
func (m Model) receiveConversationMark(r gateway.WriteResult) (Model, tea.Cmd) {
	a := m.app
	if a.expired || r.Session != a.session {
		return m, nil
	}
	if r.Answer.Class == transport.Unauthenticated {
		m.expire()
		return m, nil
	}
	c := a.conversationMarks[r.Conversation]
	if c == nil || c.id != r.Op || !c.running {
		return m, nil
	}
	c.cancel()
	c.running = false
	switch end := placeWrite(r.Answer); end {
	case writeConfirmed:
		if d := a.conversation; d != nil && d.id == c.conversation {
			d.head.record.ReadPosition = r.Mark.ReadPosition
		}
		if c.older {
			return m, a.afterConversationMark(c, nil)
		}
		return m, a.afterConversationMark(c, &r.Mark)
	case writeUnknown:
		c.err = uitext.Inline(uitext.ReadUnknown)
		return m, a.afterConversationMark(c, nil)
	case writeNotSent:
		c.err = uitext.Inline(uitext.ReadNotSent)
	case writeRateLimited:
		c.err = uitext.Inline(uitext.ReadRateLimited)
	default:
		c.err = uitext.Fill(uitext.ReadRefused, notDone(notDoneWords{forbidden: uitext.ReadForbidden, gone: uitext.NotFoundRemoved}, end, r.Answer).String())
		if r.Answer.Class == transport.NotFound {
			// A refused write takes nothing away; the head says whether the
			// conversation is gone.
			return m, a.readHeadAgain(c, false)
		}
	}
	return m, nil
}

// afterConversationMark follows a confirmed mark, whose answer's numbers are
// taken as they come, and one whose numbers are not known: nobody knows its
// end, or they may be older than others (mark is nil). What the memory holds of
// the head, the lists and the inboxes is older than the mark and goes; a read
// of them on its way starts over. The counts per organisation are in no answer
// to a mark: the list of all says them, read again when the conversation
// counted as unread or does now. The inbox counts are read again after every mark, since
// the server reads the conversation's inbox row with it.
func (a *app) afterConversationMark(c *conversationMark, mark *api.ConversationMark) tea.Cmd {
	key, org, all := a.conversationKey(c.org, c.conversation), a.messagesKey(c.org, 1), a.messagesKey("", 1)
	v := a.messages
	over := a.pending(key)
	head := mark == nil || over
	list := v != nil && (v.org == "" || v.org == c.org) && (mark == nil || a.pending(v.key))
	counts := mark == nil || c.unread || mark.Unread > 0 || a.pending(all)
	a.dropResources(key.Resource(), org.Resource(), all.Resource())
	cmds := a.rereadInbox(c.org)
	if counts {
		a.messageCounts[c.org] = count{seq: a.messageCounts[c.org].seq}
		cmds = append(cmds, a.issueMessageCounts())
	}
	// The count of all organisations is the answer's, unknown without one.
	whole := count{seq: a.messageCounts[""].seq}
	if mark != nil {
		whole.known, whole.value = true, mark.UnreadConversations
	}
	a.messageCounts[""] = whole
	if mark != nil {
		if d := a.conversation; d != nil && d.id == c.conversation {
			d.head.record.Unread = mark.Unread
		}
		if v != nil {
			if i := v.index(c.conversation); i >= 0 {
				v.rows[i].Unread = mark.Unread
			}
		}
	}
	if list {
		cmds = append(cmds, a.refreshMessages())
	}
	if head {
		cmds = append(cmds, a.readHeadAgain(c, over))
	}
	return tea.Batch(cmds...)
}

// readHeadAgain reads what the conversation of c is, if the pane still has it.
// The read is the mark's, unless it starts over one that was out (over): that
// is the person's, since no mark goes out while its own read of the head is.
func (a *app) readHeadAgain(c *conversationMark, over bool) tea.Cmd {
	d := a.conversation
	if d == nil || d.id != c.conversation || a.pending(d.head.key) {
		return nil
	}
	d.head.loading, d.head.ownRead = true, !over
	return a.issue(gateway.Conversation, d.head.key, forConversation, queue.User)
}

// markNotice says that the conversation in the pane was not marked, while the
// server has not read that far for all the client knows.
func (a *app) markNotice(d *conversationDetail) present.Inline {
	c := a.conversationMarks[d.id]
	if c == nil || d.head.record.ReadPosition >= c.position {
		return present.Inline{}
	}
	return c.err
}
