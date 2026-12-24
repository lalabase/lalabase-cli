package ui

import (
	"slices"

	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/launch"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
)

// The files of a conversation's messages (N5). The pane has no cursor: its keys
// scroll. Tab puts a mark on a file, the one a ticket's files have, and Enter
// opens the marked one in the browser. Nothing is marked until then.

// talkFile names a file of a conversation: the message it hangs on and its own
// id. The zero value is none.
type talkFile struct{ post, id string }

// talkFilePlace is a file that can be opened and the line of the pane's text it
// stands on.
type talkFilePlace struct {
	talkFile
	line int
}

// hasFiles: a message held has a file that can be opened (addPost: one with an
// id, a system entry has none). It is asked for every frame, so it copies
// nothing.
func (d *conversationDetail) hasFiles() bool {
	return slices.ContainsFunc(d.posts.page.Data, func(p api.ConversationPost) bool {
		return p.Kind != api.PostSystem && slices.ContainsFunc(p.Files, func(f api.Attachment) bool { return f.ID != nil && *f.ID != "" })
	})
}

// markedFile is the one answer to which file is marked, what the mark shows and
// Enter opens: from the posts held, so none once the file is not among them.
func (d *conversationDetail) markedFile() (launch.File, bool) {
	if d.file == (talkFile{}) {
		return launch.File{}, false
	}
	i := slices.IndexFunc(d.posts.page.Data, func(p api.ConversationPost) bool { return p.ID == d.file.post })
	if i < 0 {
		return launch.File{}, false
	}
	for _, f := range selectable(d.posts.page.Data[i].Files) {
		if *f.ID == d.file.id {
			return launch.File{Kind: launch.MessageFile, Post: d.file.post, ID: *f.ID, Name: f.Filename}, true
		}
	}
	return launch.File{}, false
}

// nextFile is Tab: the file after the marked one, round those held, by way of
// the field of the next message where one stands (N10); without a mark, or once
// the person scrolled it out of sight, the first one from the top of the pane
// on, or the last one above it. The pane moves only to bring the
// file into sight, with what was written above it.
func (m Model) nextFile() Model {
	d := m.shownConversation()
	if d == nil {
		return m
	}
	top := m.paneTop()
	files := d.wrap.files
	if len(files) == 0 {
		return m
	}
	at := slices.IndexFunc(files, func(f talkFilePlace) bool { return f.talkFile == d.file })
	if at == len(files)-1 && !d.markLeft && m.composing() && m.composed() != nil {
		d.file = talkFile{}
		return m
	}
	if at >= 0 && !d.markLeft {
		at = (at + 1) % len(files)
	} else if at = slices.IndexFunc(files, func(f talkFilePlace) bool { return f.line >= top }); at < 0 {
		at = len(files) - 1
	}
	d.file = files[at].talkFile
	// The mark may wrap a line anew, and Enter take one for the help.
	top, end := m.linesInSight()
	if line := d.wrap.files[at].line; line < top || line >= end {
		m.scrollObject(m.geometry(), line-(end-top)/2-top)
	}
	d.markLeft = false
	return m
}

// markInSight: the conversation's pane shows the line of the marked file.
func (m Model) markInSight() bool {
	top, end := m.linesInSight()
	d := m.app.conversation
	return slices.ContainsFunc(d.wrap.files, func(f talkFilePlace) bool { return f.talkFile == d.file && f.line >= top && f.line < end })
}

// linesInSight are the lines of its text the object pane shows, from the first
// up to the one after the last.
func (m Model) linesInSight() (top, end int) {
	top = m.paneTop()
	return top, top + view.Capacity(m.objectColumn(), m.geometry())
}
