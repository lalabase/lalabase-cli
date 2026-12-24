package ui

import (
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/gateway"
	"github.com/lalabase/lalabase-cli/internal/present"
	"github.com/lalabase/lalabase-cli/internal/textentry"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
	"github.com/lalabase/lalabase-cli/internal/uitext"
)

// The field of the next message (N10) stands at the foot of a conversation, as
// in the web app: always there where the person may write, and it has the keys
// as soon as the pane has the focus. A key then writes, so what a letter does
// elsewhere has a key with Ctrl here. Enter sends, as in the web app; a new line
// is Shift-Enter, or Ctrl-J in a terminal that reports no Shift with Enter.
//
// The field has the keys before the conversation was read: who opens one and
// writes at once must not press q with the first letter. What it sends waits for
// that read.
//
// A text on its way leaves the field at once, so the next one can be written. It
// comes back when it was not sent, or when nobody knows, before what was written
// since. The rest is every write's (conversation_reply.go, write.go): one at a
// time, never sent again by itself.
//
// Tab goes from the field to the files of the messages and back to it: while one
// is marked Enter opens it, and the field shows no caret. A letter goes back to
// the field.
//
// The texts are kept per conversation, in memory alone, until the session ends.

// composer is the field of one conversation.
type composer struct {
	entry *textentry.Entry
	// sent is the text on its way, as it was written.
	sent string
	// refusal is why the last one was not sent, until the next is or the field
	// is empty; cut that the last thing put in did not fit, until the next key.
	refusal, cut present.Inline
}

const (
	// messageLimit is what a message takes, in runes (owner, 2026-12-22): it is a
	// message, not a document. The server has no limit of its own.
	messageLimit = 1000
	// composerFrom is the height of a terminal that has room for the field
	// beside the conversation; a lower one shows the conversation alone, with
	// the keys it has elsewhere. Below composerNarrow columns the help takes so
	// many lines that the field needs composerNarrowFrom rows.
	composerFrom, composerNarrow, composerNarrowFrom = 12, 40, 16
	// composerLines is the most the field takes, composerNoteLines what is said
	// above it.
	composerLines, composerNoteLines = 6, 3
	// samePress: an Enter this soon after a text came into sight that the person
	// did not just write is not about it. One that was left in the field shows
	// with the Enter that opened the conversation, which may be held or bounce;
	// one that comes back meets the Enter of somebody who waited for it to go.
	// Each such Enter starts the time again.
	samePress = 700 * time.Millisecond
)

func newComposer() *composer { return &composer{entry: textentry.New(messageLimit, true)} }

// composerOf is the field of a conversation, made when there is none yet.
func (a *app) composerOf(id string) *composer {
	c := a.composers[id]
	if c == nil {
		c = newComposer()
		a.composers[id] = c
	}
	return c
}

// fieldPlace is the conversation in the pane where a field may stand, nil for
// none: a server or a token that takes no message, a terminal too low. Its keys
// are the field's while the pane has the focus, whether the field stands or not,
// so they do not change under the fingers of who writes when the conversation
// turns out to take no message, or its last letter is deleted there.
func (m Model) fieldPlace() *conversationDetail {
	a := m.app
	if a == nil || a.expired || a.messages == nil || !m.fieldFits() || !a.replyAllowed() {
		return nil
	}
	return a.conversation
}

// composed is the conversation in the pane whose field stands there, nil for
// none: no field place, and a conversation known to take no message, unless a
// text was written before that was known.
func (m Model) composed() *conversationDetail {
	d := m.fieldPlace()
	if d == nil || m.app.noReply(d).String() != "" && m.app.composers[d.id].empty() {
		return nil
	}
	return d
}

// fieldFits: the terminal has room for the field and the conversation.
func (m Model) fieldFits() bool {
	return m.height >= composerNarrowFrom || m.height >= composerFrom && m.width >= composerNarrow
}

// empty: nothing is written in the field and nothing of it is on its way.
func (c *composer) empty() bool { return c == nil || c.entry.Value() == "" && c.sent == "" }

// composing: the field has the keys, also where it stands no more
// (fieldPlace); there a letter does nothing.
func (m Model) composing() bool {
	return m.mode == Navigate && m.focus == view.Object && m.fieldPlace() != nil
}

// keyMode is the mode a key is read in: the field's while it has the keys, which
// is no state of its own, so it comes and goes with the focus.
func (m Model) keyMode() Mode {
	if m.composing() {
		return Compose
	}
	return m.mode
}

// composeBindings are the actions of the field. Where it is too narrow to show
// anything the way out acts alone.
func (m Model) composeBindings(small bool) []binding {
	a := m.app
	interrupt := binding{Interrupt, uitext.InterruptKey, uitext.InterruptHelp}
	back := binding{Back, uitext.EscapeKey, uitext.ListHelp}
	if a.openedFromInbox() {
		back.help = uitext.InboxHelp
	}
	if small {
		return []binding{back, interrupt}
	}
	enter := binding{Submit, uitext.EnterKey, uitext.SendHelp}
	if m.fileMarkShown() {
		enter.help = uitext.OpenFileHelp
	}
	line := binding{InsertText, uitext.CtrlJKey, uitext.NewLineHelp}
	if m.shiftEnter {
		line.key = uitext.ShiftEnterKey
	}
	out := []binding{enter, line, back}
	if m.composed() == nil {
		// No field: nothing to write or send, a marked file still to open.
		out = []binding{back}
		if m.fileMarkShown() {
			out = []binding{enter, back}
		}
	}
	if d := m.shownConversation(); d != nil {
		if a.deps.Launcher != nil && d.hasFiles() {
			out = append(out, binding{NextArea, uitext.TabKey, uitext.NextFileHelp})
		}
		out = append(out, binding{Up, uitext.UpDownKey, uitext.ScrollHelp}, binding{PageUp, uitext.CtrlPageKey, uitext.PageScrollHelp})
	}
	out = append(append(append(out, m.pageBinding()...), m.refreshBinding()...), interrupt)
	out = m.withoutIdleScroll(out)
	// The caret's keys act unnamed, as in a dialog; the arrows also where there
	// is nothing to scroll.
	for _, kind := range []Action{Up, Left, LineStart, LineEnd, DeleteBack, DeleteForward} {
		out = append(out, binding{kind, uitext.Unlisted, uitext.Unlisted})
	}
	return out
}

// fileMarked: Tab stands on a file, and Enter would open it.
func (m Model) fileMarked() bool {
	_, _, ok := m.fileTarget()
	return ok
}

// fileMarkShown: a file of the conversation in the pane has the mark, so Enter is
// about it and not the text, also while the launcher is busy and cannot open it
// yet (fileMarked).
func (m Model) fileMarkShown() bool {
	d := m.shownConversation()
	if d == nil {
		return false
	}
	_, ok := d.markedFile()
	return ok
}

// composeKey is a key the bindings let through while the field has them. What is
// not the field's is the pane's, as ever.
func (m Model) composeKey(action keyAction) (Model, tea.Cmd) {
	a := m.app
	d := a.conversation
	c := a.composerOf(d.id)
	c.cut = present.Inline{}
	entered := a.entered
	a.entered = time.Time{}
	switch action.Kind {
	case Submit:
		if m.fileMarkShown() {
			if m.fileMarked() {
				return m.sessionKey(OpenList)
			}
			// The launcher is busy: the file waits, and the text does not go
			// in its place.
			return m, nil
		}
		if now := a.now(); now.Sub(entered) < samePress {
			a.entered = now
			return m, nil
		}
		return m, m.sendReply(d, c)
	case InsertText:
		m.write(action.Text)
	case DeleteBack:
		c.entry.Backspace()
	case DeleteForward:
		c.entry.Delete()
	case LineStart:
		c.entry.Home()
	case LineEnd:
		c.entry.End()
	case Right:
		c.entry.Right()
	case Left:
		if c.entry.Value() == "" {
			// Nothing to move in: the arrow is the panes'.
			return m.sessionKey(Left)
		}
		c.entry.Left()
	case Up, Down:
		// Through the text's lines first, then through the conversation.
		delta := 1
		if action.Kind == Up {
			delta = -1
		}
		if !c.entry.Reaches(delta) {
			return m.sessionKey(action.Kind)
		}
		c.entry.Move(delta)
	default:
		return m.sessionKey(action.Kind)
	}
	if c.entry.Value() == "" {
		c.refusal = present.Inline{}
	}
	return m, nil
}

// write puts text into the field, typed or pasted; a file marked is marked no
// more, for the person went on writing.
func (m Model) write(text string) {
	d := m.app.conversation
	c := m.app.composerOf(d.id)
	d.file, m.app.entered = talkFile{}, time.Time{}
	c.cut = present.Inline{}
	if c.entry.Insert(text) {
		c.cut = uitext.Fill(uitext.DialogCut, uitext.Inline(uitext.CommentText).String(), messageLimit)
	}
}

// sendReply is Enter in the field: the text goes, plain, with the newest message
// the person has seen. An empty field sends nothing and says nothing.
func (m Model) sendReply(d *conversationDetail, c *composer) tea.Cmd {
	a := m.app
	text := withoutBlankEdges(c.entry.Value())
	if text == "" {
		return nil
	}
	w := a.replyWrites()
	switch op := a.replies[d.id]; {
	case w.blocks(d.id):
		if !op.unclear {
			c.refusal = uitext.Inline(w.busy)
		}
		// Else the field says already what is not clear.
		return nil
	case m.shownConversation() == nil || !d.head.known:
		c.refusal = uitext.Inline(uitext.ReplyNotYet)
		return nil
	case d.head.record.State != api.ConversationOpen:
		c.refusal = a.noReply(d)
		return nil
	}
	// Only a text that came back before another one is longer (giveBack).
	if n := utf8.RuneCountInString(text); n > messageLimit {
		c.refusal = uitext.Fill(uitext.ReplyTooLong, n, messageLimit)
		return nil
	}
	c.sent, c.refusal, c.entry = c.entry.Value(), present.Inline{}, textentry.New(messageLimit, true)
	seen, _ := a.newestSeen(d)
	target := DialogTarget{Ticket: d.id, Organisation: d.head.key.Organisation, Title: a.conversationName(d.head.record.ConversationHead)}
	return a.sendOnTicket(w, Submission{Target: target}, gateway.WriteTicket{Value: text, Seen: seen.ID, Position: seen.Position})
}

// giveBack puts a text that was not sent, or of which nobody knows, back into
// its field, before what was written since, and says whether the field is in
// sight to say why.
func (m Model) giveBack(op *ticketOp, why present.Inline) bool {
	a := m.app
	c := a.composerOf(op.ticket)
	c.refusal = why
	if text := c.sent; text != "" {
		if c.entry.Value() != "" {
			text += "\n"
		}
		c.sent = ""
		c.entry.PutBack(text)
		a.entered = a.now()
	}
	d := m.composed()
	return d != nil && d.id == op.ticket && m.objectVisible()
}

// composerNote is what the field says above its text. A refusal stands before
// what is unclear of the last reply: an unclear one leaves none (giveBack), and
// while it holds Enter refuses nothing, so one there came from an Enter after
// the read back and says why that text did not go.
func (a *app) composerNote(id string, c *composer) (present.Inline, present.Style) {
	op := a.replies[id]
	switch {
	case c.cut.String() != "":
		return c.cut, present.NoticeProblem
	case c.refusal.String() != "":
		return c.refusal, present.NoticeProblem
	case op != nil && op.unclear && (!op.readBack || c.entry.Value() != ""):
		return a.replyWrites().held(op)
	case op != nil && !op.unclear:
		return uitext.Inline(uitext.DialogSending), present.NoticeWaiting
	}
	return present.Inline{}, present.Plain
}

// composerFoot is the field at the foot of the pane, nil without one: what it
// has to say, then its text, or what it is for while it is empty.
func (m Model) composerFoot() []present.MetaLine {
	d := m.composed()
	if d == nil {
		return nil
	}
	a := m.app
	c := a.composers[d.id]
	if c == nil {
		c = newComposer()
	}
	var foot []present.MetaLine
	if text, style := a.composerNote(d.id, c); text.String() != "" {
		for _, line := range view.Fold(text.String(), m.composerWidth(), composerNoteLines, m.widthMethod) {
			foot = append(foot, present.MetaLine{Text: present.NewInline(line), Style: style})
		}
	}
	caret := " "
	if m.composing() && !m.fileMarkShown() {
		caret = uitext.Inline(uitext.DialogCaret).String()
	}
	if c.entry.Value() == "" {
		return append(foot, present.MetaLine{Lead: present.NewInline(caret), Text: uitext.Inline(uitext.ComposerHint), Style: present.Faint})
	}
	for _, line := range c.entry.Lines(caret, uitext.Inline(uitext.Ellipsis).String()) {
		foot = append(foot, present.MetaLine{Text: present.NewInline(line)})
	}
	return foot
}

func (m Model) composerWidth() int {
	g, _ := m.objectLayout()
	return view.InnerWidth(g, view.Object)
}

// fitComposer tells the field the room it has, after whatever the step changed:
// the terminal, the focus, the text. It grows with its text up to a part of the
// terminal's height, which alone decides that: the help's lines may not, for the
// field decides what the help says.
func (m Model) fitComposer() {
	if d := m.composed(); d != nil {
		m.app.composerOf(d.id).entry.Size(m.composerWidth(), max(1, min(composerLines, (m.height-8)/4)), m.widthMethod)
	}
}
