package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
)

// The ways into a conversation from elsewhere (N5).
//
// An inbox row about a conversation is a door: Enter opens the conversation
// itself, not the row's details, which would say no more than the row. It opens
// in the messages, of the same organisation or of all as the inbox, so every key
// of a conversation is there; Esc goes back to the inbox as long as the focus
// stays in the pane. The list beside it is read as at any opening of the
// messages, at its first page, where a conversation with news stands.

// linkedConversation is the selected inbox row when it is about a conversation
// the pane can open: the row names it, the server lists and reads them, and the
// token reaches all of the row's organisation, without which it reads none
// there.
func (a *app) linkedConversation() (api.Notification, bool) {
	n, ok := a.selectedNotification()
	if !ok || n.Notifiable == nil || n.Notifiable.Type != api.SubjectConversation || n.Notifiable.ID == "" ||
		!a.conversationOn() || !a.canOpen(a.active.org, sectionMessages) || a.partlyReached(n.Organisation.ID) {
		return api.Notification{}, false
	}
	return n, true
}

// openLinkedConversation is Enter on such a row. The row says that something
// was written, so both parts are read whatever the memory holds of them.
func (m Model) openLinkedConversation(n api.Notification) (Model, tea.Cmd) {
	a, id := m.app, n.Notifiable.ID
	org := a.active.org
	a.rememberedMessages[org] = position{page: 1}
	m, list := m.openMessages(org)
	a.messages.selected = id // the page in memory may not have it yet
	d := a.selectedConversation()
	if d == nil {
		d = a.holdConversation(api.ConversationHead{ID: id, Organisation: n.Organisation})
	}
	m.focus, d.fromInbox = view.Object, true
	return m, tea.Batch(a.refreshConversation(), list)
}

// openedFromInbox: the conversation in the pane came from its inbox row, so Esc
// goes back there.
func (a *app) openedFromInbox() bool { return a.conversation != nil && a.conversation.fromInbox }
