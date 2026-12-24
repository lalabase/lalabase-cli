package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/gateway"
	"github.com/lalabase/lalabase-cli/internal/present"
	"github.com/lalabase/lalabase-cli/internal/queue"
	"github.com/lalabase/lalabase-cli/internal/uitext"
)

// A reply in a conversation (N4): the field at its foot (composer.go) sends its
// text, plain, with the newest message the person had seen: the server marks the
// conversation as read up to it in the same step. A conversation that takes no
// message has a sentence in place of the field.
//
// The lock and the ends are those of every write on a ticket (write.go), with the
// conversation in the ticket's place. A message sent twice cannot be taken back:
// one whose end nobody knows is never sent again. What came after the last
// message held is read instead, the lock holds until a read has reached the end
// of it, and the text goes back into the field.

// replyAllowed: the token may write, and the server takes a reply.
func (a *app) replyAllowed() bool {
	return a.tokenWrites() && a.on("conversation_reply") && a.deps.Gateway != nil
}

// replyWrites is the reply among the writes on a ticket (write.go).
func (a *app) replyWrites() ticketWrites {
	return ticketWrites{
		kind: gateway.Reply, name: "reply", ops: a.replies, busy: uitext.ReplyBusy,
		clearing: func(op *ticketOp) bool { return !op.readBack },
		done: func(op *ticketOp, r gateway.WriteResult) (present.Inline, tea.Cmd) {
			c := a.composerOf(op.ticket)
			c.sent, c.refusal = "", present.Inline{}
			return uitext.Fill(uitext.ReplyDone, op.called()), a.afterReply(op, &r)
		},
		unclear: func(op *ticketOp) tea.Cmd { return a.afterReply(op, nil) },
		// Whether anybody is left to write to, or the conversation is still
		// the person's, is what it says itself.
		refused: func(op *ticketOp) tea.Cmd { return a.readHeadAgain(op.ticket, false) },
		held: func(op *ticketOp) (present.Inline, present.Style) {
			d := a.conversation
			switch {
			case op.readBack:
				return uitext.Inline(uitext.ReplyUnclear), present.NoticeProblem
			case d != nil && d.id == op.ticket && a.postsOut(d):
				return uitext.Inline(uitext.ReplyUnclearReading), present.NoticeWaiting
			}
			return uitext.Inline(uitext.ReplyUnclearNotRead), present.NoticeProblem
		},
		why: func(end writeEnd, r gateway.WriteResult) present.Inline {
			return notDone(notDoneWords{uitext.ReplyNotSent, uitext.ReplyRateLimited, uitext.ReplyForbidden, uitext.NotFoundRemoved}, end, r.Answer)
		},
		notDone: uitext.ReplyNotDone, unclearNotice: uitext.ReplyUnclearNotice,
		field: Model.giveBack,
	}
}

// readBack: the conversation was read to its end, so it says whether a reply
// with an unknown end is there.
func (a *app) readBack(conversation string) {
	if op := a.replies[conversation]; op != nil && op.unclear && !op.readBack {
		op.readBack, a.entered = true, a.now() // from here on Enter sends again
	}
}

// noReply is what the pane says where the conversation takes no message, empty
// where it does, or where the person could write in none.
func (a *app) noReply(d *conversationDetail) present.Inline {
	switch {
	case !a.replyAllowed() || !d.head.known || d.head.record.State == api.ConversationOpen:
		return present.Inline{}
	case d.head.record.State == api.ConversationAlone:
		return uitext.Inline(uitext.NoReplyAlone)
	}
	return uitext.Inline(uitext.NoReply)
}

// afterReply follows a confirmed reply (r) and one nobody knows the end of
// (nil). A confirmed one stands in the pane from its answer where it follows
// the last message held; else, and where nobody knows, what came after that one
// is read. Where the reply does not follow the last post the head knew of,
// somebody else wrote in between: how much is unread is the head's to say, read
// again before a mark of it goes out. What the memory holds of the conversation
// and of the lists it is in is older than the reply and goes; a read of them on
// its way starts over. The lists and the counts are read again, the inbox where
// the server read the conversation's row in it with the message the person had
// seen, or where nobody can say so, the pane being elsewhere.
func (a *app) afterReply(op *ticketOp, r *gateway.WriteResult) tea.Cmd {
	key := a.conversationKey(op.org, op.ticket)
	d := a.conversation
	if d != nil && d.id != op.ticket {
		d = nil
	}
	// What is out is asked before the reads go, which cancels them.
	unclear, over := r == nil, a.pending(key)
	inbox := unclear || r.Position > 0
	var newer, older, between bool
	if d != nil {
		newer, older = unclear || a.postsOut(d), a.pending(d.olderKey())
	}
	a.dropResources(key.Resource(), a.conversationPostsKey(op.org, op.ticket).Resource(), a.messagesKey(op.org, 1).Resource(), a.messagesKey("", 1).Resource())
	if d != nil && r != nil {
		between = r.Post.Position != d.head.record.LastPostPosition+1
		newer = !d.join(r.Post) || newer
		inbox = r.Position > d.head.record.ReadPosition // known here alone
		d.head.record.ReadPosition = max(d.head.record.ReadPosition, r.Position)
	}
	var cmds []tea.Cmd
	if d != nil {
		if newer {
			cmds = append(cmds, a.readPosts(d, queue.User))
		}
		if unclear || over || between {
			cmds = append(cmds, a.readHeadAgain(op.ticket, over))
		}
		if older {
			cmds = append(cmds, a.readOlder(d))
		}
	}
	if inbox {
		cmds = append(cmds, a.rereadInbox(op.org)...)
	}
	cmds = append(cmds, a.issueMessageCounts())
	if v := a.messages; v != nil && (v.org == "" || v.org == op.org) {
		cmds = append(cmds, a.refreshMessages())
	}
	return tea.Batch(cmds...)
}
