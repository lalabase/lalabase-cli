package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/gateway"
	"github.com/gboyke/lalabase-cli/internal/present"
	"github.com/gboyke/lalabase-cli/internal/ui/view"
	"github.com/gboyke/lalabase-cli/internal/uitext"
)

// A reply in a conversation (N4): k on the conversation in the focused pane
// opens the large dialog, Ctrl-S sends its text, plain, with the newest message
// the person had seen when the box opened: the server marks the conversation as
// read up to it in the same step. A conversation that takes no message has a
// sentence in k's place.
//
// The lock, the ends and the draft are those of every write through a dialog
// (write.go, comment.go), with the conversation in the ticket's place. A message
// sent twice cannot be taken back: one whose end nobody knows is never sent
// again. What came after the last message held is read instead, the lock holds
// until that read went through, and the text stays a draft.

// replyAllowed: the token may write, and the server takes a reply.
func (a *app) replyAllowed() bool {
	return a.tokenWrites() && a.on("conversation_reply") && a.deps.Gateway != nil
}

// replyWrites is the reply among the writes through a dialog (write.go).
func (a *app) replyWrites() ticketWrites {
	return ticketWrites{
		kind: gateway.Reply, name: "reply", ops: a.replies, busy: uitext.ReplyBusy,
		clearing: func(op *ticketOp) bool { return a.clarifying(op.clarifiers) || a.notReadBack(op) },
		done: func(op *ticketOp, r gateway.WriteResult) (present.Inline, tea.Cmd) {
			delete(a.drafts, op.ticket)
			return uitext.Fill(uitext.ReplyDone, op.called()), a.afterReply(op, &r)
		},
		unclear: func(op *ticketOp) tea.Cmd { return a.afterReply(op, nil) },
		// Whether anybody is left to write to, or the conversation is still
		// the person's, is what it says itself.
		refused: func(op *ticketOp) tea.Cmd { return a.readHeadAgain(op.ticket, false) },
		held: func(op *ticketOp) (present.Inline, present.Style) {
			if a.clarifying(op.clarifiers) {
				return uitext.Inline(uitext.ReplyUnclearReading), present.NoticeWaiting
			}
			if a.notReadBack(op) {
				return uitext.Inline(uitext.ReplyUnclearNotRead), present.NoticeProblem
			}
			return uitext.Inline(uitext.ReplyUnclear), present.NoticeProblem
		},
		why: func(end writeEnd, r gateway.WriteResult) present.Inline {
			return notDone(notDoneWords{uitext.ReplyNotSent, uitext.ReplyRateLimited, uitext.ReplyForbidden, uitext.NotFoundRemoved}, end, r.Answer)
		},
		notDone: uitext.ReplyNotDone, unclearNotice: uitext.ReplyUnclearNotice,
	}
}

// notReadBack: the pane has the conversation of op, but not as the server has it
// now. It cannot say whether a reply with an unknown end is there.
func (a *app) notReadBack(op *ticketOp) bool {
	return a.conversation != nil && a.conversation.id == op.ticket && !a.conversation.posts.holds()
}

// replyTarget is the conversation k would write in right now: the one in the
// focused pane, once its head says that it takes one, while no reply of it is
// out.
func (m Model) replyTarget() (DialogTarget, bool) {
	a := m.app
	if a == nil || a.expired || a.messages == nil || m.mode != Navigate || m.focus != view.Object || !a.replyAllowed() {
		return DialogTarget{}, false
	}
	d := m.shownConversation()
	if d == nil || d.head.record.State != api.ConversationOpen || a.replyWrites().blocks(d.id) {
		return DialogTarget{}, false
	}
	return DialogTarget{Ticket: d.id, Organisation: d.head.key.Organisation, Title: a.conversationName(d.head.record.ConversationHead)}, true
}

// noReply is what stands in k's place where the conversation takes no message,
// empty where it does, or where k would not be offered anyway.
func (a *app) noReply(d *conversationDetail) present.Inline {
	switch {
	case !a.replyAllowed() || !d.head.known || d.head.record.State == api.ConversationOpen:
		return present.Inline{}
	case d.head.record.State == api.ConversationAlone:
		return uitext.Inline(uitext.NoReplyAlone)
	}
	return uitext.Inline(uitext.NoReply)
}

// pressReply is k on a conversation: the box with the conversation's draft in
// it. What the person has seen is taken here; behind the box more may come.
func (m Model) pressReply() Model {
	t, ok := m.replyTarget()
	if !ok {
		return m
	}
	a := m.app
	seen, _ := a.newestSeen(a.conversation)
	return m.openDialog(a.textDialog(uitext.ReplyAction, t, func(s Submission) tea.Cmd {
		return a.sendOnTicket(a.replyWrites(), s, gateway.WriteTicket{Value: s.Values[0], Seen: seen.ID, Position: seen.Position})
	}))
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
// seen.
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
		read, issued := a.issuedBy(func() tea.Cmd {
			var reads []tea.Cmd
			if newer {
				reads = append(reads, a.readPosts(d))
			}
			if unclear || over || between {
				reads = append(reads, a.readHeadAgain(op.ticket, over))
			}
			return tea.Batch(reads...)
		})
		op.clarifiers = issued
		cmds = append(cmds, read)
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
