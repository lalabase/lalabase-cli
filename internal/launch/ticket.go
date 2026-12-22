package launch

// Ticket is the address of the ticket shown when the key was pressed: its
// project, its id and its number, as the server sent them. They are checked
// before they go anywhere (checkTicket); nothing else of the ticket is
// handed over. Org is its organisation, which only the agent's record
// keeps (C9a): without it the launch goes on without one.
type Ticket struct {
	Org, Project, ID string
	Number           int
}

// FileKind says what a file hangs on, and so where its address is
// (fileAddress). It is the client's own, set where a file is selected, never
// read from an answer. The zero value is no kind: a file without one opens
// nothing.
type FileKind uint8

const (
	// TicketFile hangs on the ticket (C10), CommentFile on a comment (C12),
	// MessageFile on a message of a conversation (N5).
	TicketFile FileKind = iota + 1
	CommentFile
	MessageFile
)

// File is a file of a ticket, of one of its comments or of a message: its
// kind, its id as the server sent it, and its name, which only the notice
// shows. The name is foreign and never part of an address (fileAddress). Post
// is the message a MessageFile hangs on, whose conversation is the ID of the
// Ticket it is opened with; the other kinds are found without one.
type File struct {
	Kind           FileKind
	Post, ID, Name string
}

// PageKind says what a page in the core shows, and so where its address is
// (pageAddress). Like FileKind it is the client's own, set where w is pressed,
// never read from an answer; the zero value opens nothing.
type PageKind uint8

const (
	// TicketPage is a ticket's page, MeetingPage a meeting's,
	// ConversationPage a conversation's (N5).
	TicketPage PageKind = iota + 1
	MeetingPage
	ConversationPage
)

// Page is what the pane shows, for w: its kind, its organisation, its project
// and its id as the server sent them. They are checked before they become an
// address (pageAddress), which for a conversation takes no project. Number is a
// ticket's, for the notice alone, 0 for the others; it is no part of the
// address.
type Page struct {
	Kind             PageKind
	Org, Project, ID string
	Number           int
}
