// Package uitext holds every text of the interface, in English, in one
// place. A text reaches the screen only as a present value, so a mislabelled
// foreign string in the catalogue could still not bypass the cleaning.
package uitext

import (
	"fmt"

	"github.com/gboyke/lalabase-cli/internal/present"
)

// ID names a text. uint16: the catalogue passed 255 texts with C9c.
type ID uint16

const (
	App ID = iota
	DefaultProfile
	NotLoaded
	NoData
	NoItem
	Navigation
	List
	Object
	Chooser
	Organisation
	TooSmall
	Ellipsis
	QuitKey
	QuitHelp
	InterruptKey
	InterruptHelp
	FocusKey
	FocusHelp
	EnterKey
	EnterHelp
	EscapeKey
	EscapeHelp
	TTYError
	ProfileFlagError
	LocaleError
	ProfileError
	RunError
	// C1b-2: organisations, counters and the unread notifications. The code
	// says inbox, as the server's programs do; a person reads Notifications,
	// the web app's word.
	Organisations
	Inbox
	Details
	AllOrganisations
	UnknownCount
	CountValue
	VerifyingIdentity
	CanWriteYes
	CanWriteNo
	CanWriteUnknown
	UnknownUser
	UnnamedOrganisation
	IdentityFailed
	CapabilitiesFailed
	OrganisationsFailed
	CountsFailed
	UnexpectedResponse
	RefusedWith
	ServerUnreachable
	SessionExpired
	BelowTested
	InboxUnsupported
	FilterUnavailable
	RateLimited
	LoadingOrganisations
	ReadingCapabilities
	Loading
	Refreshing
	Cached
	CachedStale
	PossiblyStale
	NoUnread
	NoneOnPage
	NoOrganisations
	PageOf
	NotFoundRemoved
	NoMessage
	UnknownActor
	NoProject
	UnnamedProject
	NoTicket
	UntitledTicket
	TimeUnknown
	TicketNumber
	LabelMessage
	LabelActor
	LabelOrganisation
	LabelProject
	LabelTicket
	LabelEvent
	LabelNotification
	LabelState
	LabelLastEvent
	StateUnread
	StateRead
	UpDownKey
	HighlightHelp
	SelectHelp
	OpenHelp
	DetailsHelp
	PageKey
	PageHelp
	PrevPageKey
	PrevPageHelp
	NextPageKey
	NextPageHelp
	RefreshKey
	RefreshHelp
	RetryHelp
	PageUpDownKey
	ScrollHelp
	PageScrollHelp
	MoveHelp
	CloseHelp
	OrganisationsHelp
	InboxHelp
	// C1c: the tickets section.
	Tickets
	Projects
	Ticket
	TicketsUnsupported
	TicketUnsupported
	NoProjects
	NoTickets
	NoMatches
	NoneOnTicketPage
	Archived
	NoStatus
	Unassigned
	NoDescription
	NoComments
	NoAttachments
	NoText
	Private
	UnnamedFile
	CommentsPaged
	CommentsFirst
	CommentsAll
	AttachmentsPaged
	AttachmentsFirst
	AttachmentsAll
	MetaAssigned
	MetaUnassigned
	MetaCreator
	MetaUpdated
	SearchFor
	SearchLine
	Caret
	ListShrank
	GroupKey
	GroupHelp
	FoldHelp
	GroupedMode
	ChronologicalMode
	ModeShown
	GroupFolded
	GroupFoldedMark
	GroupOpenMark
	GroupRest
	GroupNone
	OpenTicketsHelp
	OpenTicketHelp
	TicketsHelp
	ProjectsHelp
	ListHelp
	BackHelp
	SearchKey
	SearchHelp
	CancelHelp
	BackspaceKey
	DeleteHelp
	// C1d: the ticket's sections, pages, order and expansion.
	Description
	WholeText
	NewestFirst
	OldestFirst
	TextShortened
	// K1: a text longer than the pane shows (REST sends every text whole).
	TextCut
	CommentUnavailable
	LoadingWholeText
	LoadingPage
	PageNotLoaded
	ActiveArea
	SelectedComment
	TypeUnknown
	SizeUnknown
	SizeBytes
	SizeKiB
	SizeMiB
	SizeGiB
	TextAvailable
	TextUnsupported
	TextUnavailable
	TextEmpty
	TextStatusUnknown
	TabKey
	NextAreaHelp
	OrderKey
	ExpandKey
	ExpandHelp
	CollapseHelp
	CommentHelp
	FileHelp
	OpenFileHelp
	// N5: Tab in a conversation.
	NextFileHelp
	// C12: a comment's files.
	CommentOrFileHelp
	FileNotListed
	FilesNotListed
	// C1f: mark as read, and the ticket opened from a notification.
	MarkReadKey
	MarkReadHelp
	OpenLinkedTicketHelp
	NotificationHelp
	LabelMarkRead
	Marking
	Marked
	MarkRefused
	MarkNotSent
	MarkRateLimited
	MarkUnknownRefreshing
	MarkUnknown
	WritePermissionUnknown
	ReadOnlyToken
	MarkUnsupported
	MarkingShort
	MarkedShort
	NotMarkedShort
	UnknownShort
	NotificationUnread
	NotificationRead
	// C1e: the disk cache.
	DiskUnavailable
	DiskBusy
	SessionExpiredDiskKept
	// C7: Claude Code beside the ticket.
	LaunchKey
	LaunchHelp
	Launching
	LaunchOpened
	LaunchEnded
	LaunchEndedError
	LaunchNotHandedOver
	LaunchNoFolder
	LaunchNotADirectory
	LaunchBadFolder
	LaunchNoFiles
	LaunchNoClaude
	LaunchNoPermission
	LaunchSessionGone
	LaunchNoAnswer
	LaunchFailed
	// Agents in tmux: tmux could not start the agent's session.
	LaunchTmuxFailed
	// Right from the agents' list into the ticket.
	RightKey
	IntoTicketHelp
	// C9a: a launch whose agent's state cannot be shown.
	LaunchUntracked
	OpeningFile
	FileOpened
	FileNoOpener
	FileNotHandedOver
	FileOpenFailed
	FileNoAnswer
	// w: the page of the ticket, the meeting or the conversation shown, in
	// the browser.
	OpenPageKey
	OpenPageHelp
	OpeningTicketPage
	OpeningMeetingPage
	OpeningConversationPage
	TicketPageOpened
	MeetingPageOpened
	ConversationPageOpened
	PageNotHandedOver
	// C9a: the agent's line in the ticket's head, its states' words and
	// the age of a state.
	AgentLine
	AgentApproval
	AgentWaiting
	AgentLost
	AgentWorking
	AgentStarting
	AgentEnded
	AgeSeconds
	AgeMinutes
	AgeHours
	AgeDays
	// L2: the layout after the design review.
	PathStep
	PathDetail
	You
	BarStatus
	BarProject
	BarPeople
	BarUpdated
	// C9b: the agents across the organisations.
	Agents
	AgentsKey
	AgentsHelp
	BarAgent
	AgentMeta
	// C9c: d removes an ended or lost agent; what became of it, and of a
	// seen mark that could not be written.
	RemoveAgentKey
	RemoveAgentHelp
	EndAgentHelp
	EndAgentAction
	EndAgentText
	AgentRemoved
	AgentNotRemoved
	AgentNotSeen
	AgentsTooMany
	// S6: the meta bar's label of the person's time on a ticket, and the
	// same in the head's line of facts.
	BarBooked
	BarKeys
	MetaBooked
	// C9c: x jumps to an agent's pane or starts it again; the hints of
	// the ticket's head and what came of either.
	JumpHelp
	AgainHelp
	AgentHintJump
	AgentHintAgain
	AgentHintRemove
	AgentHintEnd
	Jumping
	Jumped
	JumpPaneGone
	JumpNoPane
	JumpFailed
	StartingAgain
	LaunchResumed
	AgentLostPane
	AgainNotStarted
	AgentNotSettled
	// M1: the dialog.
	DialogTitle
	DialogTitleNamed
	DialogCaret
	DialogSending
	DialogRefused
	DialogCut
	DialogRequired
	BookKey
	BookHelp
	BookAction
	BookSendHelp
	BookDuration
	BookDurationHint
	BookNote
	BookDone
	BookNotBooked
	BookNotSent
	BookRateLimited
	BookForbidden
	BookGone
	BookBusy
	BookUnclearReading
	BookUnclearRead
	BookUnclear
	BookUnclearNotice
	AddCommentKey
	AddCommentHelp
	CommentAction
	CommentText
	CommentHint
	CommentDone
	CommentNotPosted
	CommentNotSent
	CommentRateLimited
	CommentForbidden
	CommentBusy
	CommentUnclearReading
	CommentUnclear
	CommentUnclearNotice
	SendKey
	SendHelp
	NextFieldHelp
	NewLineHelp
	// Unlisted is the help of a key that acts but is not named in the
	// help line (internal/ui drops it there).
	Unlisted
	// K7a: a project's meetings, the chooser's entry, the list and the
	// facts of its row.
	Meetings
	Meeting
	OpenMeetingsHelp
	MeetingsHelp
	NoMeetings
	NoMeetingMatches
	NoneOnMeetingPage
	UntitledMeeting
	UnknownCreator
	LabelTitle
	LabelDate
	LabelDuration
	LabelCreator
	NoDuration
	// K7b: the meeting in the object pane, its sections and its facts.
	MeetingSummary
	MeetingNotes
	MeetingTranscript
	NothingWritten
	BarDate
	BarDuration
	BarParticipants
	UnknownParticipant
	MetaParticipants
	// F1: the find in the meeting's pane: its line, its keys, where it
	// stands.
	FindLine
	FindHelp
	HitKey
	HitHelp
	EndFindHelp
	FindPlace
	FindFromTop
	FindFromBottom
	FindNoMatch
	FindFound
	FindReading
	FindPageFailed
	FindPagesFailed
	FindSearched
	// N1: the person's conversations, the chooser's entry, the list and the
	// facts of its row.
	Messages
	Conversation
	OpenMessagesHelp
	MessagesHelp
	NoConversations
	NoneOnConversationPage
	NoConversationsReach
	UntitledConversation
	OwnMessage
	OneFile
	FileCount
	// N2: the conversation in the object pane, and its system entries.
	NoMessages
	OlderMessages
	OlderKey
	OlderCtrlKey
	OlderLoading
	OlderFailed
	NewMessages
	NewMessage
	NewBelow
	// N3: why a conversation was not marked as read.
	ReadNotSent
	ReadRateLimited
	ReadRefused
	ReadForbidden
	ReadUnknown
	// N4: a reply, and what stands where a conversation takes none.
	ReplyDone
	ReplyNotDone
	ReplyNotSent
	ReplyRateLimited
	ReplyForbidden
	ReplyBusy
	ReplyUnclearReading
	ReplyUnclearNotRead
	ReplyUnclear
	ReplyUnclearNotice
	// N10: the field of the next message, and its keys.
	ComposerHint
	ReplySending
	ReplyNotYet
	ReplyTooLong
	ShiftEnterKey
	CtrlJKey
	CtrlPageKey
	CtrlRKey
	CtrlOKey
	NoReplyAlone
	NoReply
	FileTakenBack
	FilesTakenBack
	EntryAdded
	EntryRemoved
	EntryAccepted
	EntryEnded
	EntrySuccessor
	EntryOther
	// P1: the people of all organisations, the chooser's entry, the list and
	// the facts of a person.
	People
	Person
	OpenPeopleHelp
	PeopleHelp
	NoPeople
	NoPeopleShown
	NoPersonMatches
	NoneOnPeoplePage
	UnnamedPerson
	KindMember
	KindContact
	KnownIn
	KnownInMore
	LabelFunction
	LabelDepartment
	LabelCompany
	LabelLastContact
	// P2: the card of a person.
	LabelSalutation
	LabelEmail
	LabelPhone
	LabelDetail
	NotesFrom
	LastContactOf
	ContactMeeting
	ContactTicket
	count
)

func Inline(id ID) present.Inline { return present.NewInline(english[id]) }
func Body(id ID) present.Body     { return present.NewBody(english[id]) }

// Fill fills a template's placeholders (%s, %d) and cleans the result like
// every other text: an argument is foreign as often as not.
func Fill(id ID, args ...any) present.Inline {
	return present.NewInline(fmt.Sprintf(english[id], args...))
}

var english = map[ID]string{
	App: "lalabase", DefaultProfile: "default", NotLoaded: "Not loaded",
	NoData: "No data loaded", NoItem: "No item opened", Navigation: "Navigation",
	List: "List", Object: "Object", Chooser: "Choose organisation and section",
	Organisation: "Organisation", TooSmall: "Terminal too small. Resize to at least 50x12.", Ellipsis: "…",
	QuitKey: "q", QuitHelp: "quit", InterruptKey: "ctrl+c", InterruptHelp: "interrupt",
	FocusKey: "left/right", FocusHelp: "focus", EnterKey: "enter", EnterHelp: "list",
	EscapeKey: "esc", EscapeHelp: "back",
	TTYError:         "lalabase: interactive mode requires terminals on stdin and stdout. Run 'lalabase help'.",
	ProfileFlagError: "lalabase: interactive mode supports only --profile default.",
	LocaleError:      "lalabase: interactive mode requires a UTF-8 locale. Check LC_ALL, LC_CTYPE and LANG.",
	ProfileError:     "lalabase: cannot load the default profile. Run 'lalabase auth import', or check the configuration and its permissions.",
	RunError:         "lalabase: terminal interface failed.",

	Organisations: "Organisations", Inbox: "Notifications", Details: "Details",
	AllOrganisations: "All organisations", UnknownCount: "?", CountValue: "%d",
	VerifyingIdentity: "Verifying identity…",
	CanWriteYes:       "Token can write: yes", CanWriteNo: "Token can write: no", CanWriteUnknown: "Token can write: unknown",
	UnknownUser: "Unknown user", UnnamedOrganisation: "Unnamed organisation",
	IdentityFailed:       "Cannot verify identity. R retry.",
	CapabilitiesFailed:   "Cannot read server capabilities. R retry.",
	OrganisationsFailed:  "Cannot load organisations. R retry.",
	CountsFailed:         "Cannot load unread counts. R retry.",
	UnexpectedResponse:   "Unexpected server response: %s",
	RefusedWith:          "Refused: %s",
	ServerUnreachable:    "Could not reach the server. R retry.",
	SessionExpired:       "Session expired. Restart lalabase.",
	BelowTested:          "Server %s is older than the tested %s; its schemas decide what works.",
	InboxUnsupported:     "Notifications are not supported by this server.",
	FilterUnavailable:    "Showing the first page only; organisation filtering is unavailable.",
	RateLimited:          "Rate limited until %s",
	LoadingOrganisations: "Loading organisations…", ReadingCapabilities: "Reading server capabilities…",
	Loading: "Loading…", Refreshing: "Refreshing…",
	Cached: "Cached", CachedStale: "Cached, possibly stale", PossiblyStale: "Possibly stale",
	NoUnread: "No unread notifications.", NoneOnPage: "No notifications on this page.",
	NoOrganisations: "No organisations.", PageOf: "page %d of %d",
	NotFoundRemoved: "Not found or no longer accessible.",
	NoMessage:       "No message", UnknownActor: "Unknown actor", NoProject: "No project", UnnamedProject: "Unnamed project",
	NoTicket: "No ticket", UntitledTicket: "Untitled ticket", TimeUnknown: "Time unknown", TicketNumber: "#%d",
	LabelMessage: "Message", LabelActor: "Actor", LabelOrganisation: "Organisation", LabelProject: "Project",
	LabelTicket: "Ticket", LabelEvent: "Event", LabelNotification: "Notification", LabelState: "State",
	LabelLastEvent: "Last event", StateUnread: "unread", StateRead: "read",
	UpDownKey: "up/down", HighlightHelp: "highlight", SelectHelp: "select", OpenHelp: "open notifications", DetailsHelp: "details",
	PageKey: "[/]", PageHelp: "page", PrevPageKey: "[", PrevPageHelp: "prev page", NextPageKey: "]", NextPageHelp: "next page", RefreshKey: "R", RefreshHelp: "refresh", RetryHelp: "retry",
	PageUpDownKey: "u/space", ScrollHelp: "scroll", PageScrollHelp: "page", MoveHelp: "move", CloseHelp: "close",
	OrganisationsHelp: "organisations", InboxHelp: "notifications",

	Tickets: "Tickets", Projects: "Projects", Ticket: "Ticket",
	TicketsUnsupported: "Tickets are not supported by this server.",
	TicketUnsupported:  "Ticket details are not supported by this server.",
	NoProjects:         "No projects.", NoTickets: "No tickets.", NoMatches: "No tickets match the search.",
	NoneOnTicketPage: "No tickets on this page.",
	Archived:         "archived", NoStatus: "No status", Unassigned: "Unassigned",
	NoDescription: "No description", NoComments: "No comments", NoAttachments: "No attachments",
	NoText: "No text", Private: "private", UnnamedFile: "Unnamed file",
	CommentsPaged:    "Comments · %s · page %d of %d · %d readable comments",
	CommentsFirst:    "Comments · oldest first · first %d of %d comments",
	CommentsAll:      "Comments · oldest first · %d comments",
	AttachmentsPaged: "Attachments · page %d of %d · %d in all",
	AttachmentsFirst: "Attachments · first %d of %d",
	AttachmentsAll:   "Attachments · %d",
	MetaAssigned:     "assigned %s", MetaUnassigned: "unassigned", MetaCreator: "created by %s", MetaUpdated: "updated %s",
	SearchFor: "search %q", SearchLine: "Search: ", Caret: "_",
	ListShrank: "The list shrank again. R refresh.",
	GroupKey:   "g", GroupHelp: "group", FoldHelp: "fold",
	GroupedMode: "grouped", ChronologicalMode: "chronological", ModeShown: "[%s]",
	GroupFolded: "folded", GroupFoldedMark: "\u25b8", GroupOpenMark: "\u25be",
	GroupRest:       "%d more without a listed status \u00b7 g chronological",
	GroupNone:       "This project has no statuses to group by.",
	OpenTicketsHelp: "open tickets", OpenTicketHelp: "open", TicketsHelp: "tickets", ProjectsHelp: "projects",
	ListHelp: "list", BackHelp: "back",
	SearchKey: "/", SearchHelp: "search", CancelHelp: "cancel", BackspaceKey: "backspace", DeleteHelp: "delete",

	Description: "Description", WholeText: "whole text", NewestFirst: "newest first", OldestFirst: "oldest first",
	TextShortened: "Text shortened by server", TextCut: "Text shortened for this view", CommentUnavailable: "Comment unavailable",
	LoadingWholeText: "Loading the whole text…", LoadingPage: "Loading this page…",
	PageNotLoaded: "This page did not load. R retry.",
	ActiveArea:    "» ", SelectedComment: "> ",
	TypeUnknown: "type unknown", SizeUnknown: "size unknown",
	SizeBytes: "%d B", SizeKiB: "%.1f KiB", SizeMiB: "%.1f MiB", SizeGiB: "%.1f GiB",
	TextAvailable: "text available", TextUnsupported: "text not supported", TextUnavailable: "text unavailable",
	TextEmpty: "no text", TextStatusUnknown: "text status unknown",
	TabKey: "tab", NextAreaHelp: "next section", OrderKey: "o", ExpandKey: "e", ExpandHelp: "expand",
	CollapseHelp: "collapse", CommentHelp: "comment", FileHelp: "file", OpenFileHelp: "open file", NextFileHelp: "next file",
	CommentOrFileHelp: "comment or file", FileNotListed: "1 file, not listed by this server",
	FilesNotListed: "%d files, not listed by this server",

	MarkReadKey: "r", MarkReadHelp: "mark read", OpenLinkedTicketHelp: "open ticket", NotificationHelp: "notification",
	LabelMarkRead: "Mark as read",
	Marking:       "Marking as read…", Marked: "Marked as read",
	MarkRefused:           "Not marked: %s",
	MarkNotSent:           "Not marked; the server was not reached. r try again",
	MarkRateLimited:       "Not marked; rate limited. r try again",
	MarkUnknownRefreshing: "Result unknown; refreshing", MarkUnknown: "Result unknown",
	WritePermissionUnknown: "Write permission unknown", ReadOnlyToken: "Read-only token",
	MarkUnsupported: "Marking as read is not supported by this server.",
	MarkingShort:    "marking…", MarkedShort: "marked", NotMarkedShort: "not marked", UnknownShort: "unknown",
	NotificationUnread: "unread", NotificationRead: "read",

	DiskUnavailable:        "Disk cache unavailable; using memory only",
	DiskBusy:               "Disk cache in use by another lalabase; using memory only",
	SessionExpiredDiskKept: "Session expired. Restart lalabase. The disk cache could not be cleared; remove it by hand.",
	// C7: the launch says what came of it, or why nothing opened.
	LaunchKey: "x", LaunchHelp: "Claude Code beside",
	Launching:           "Opening Claude Code beside #%d\u2026",
	LaunchOpened:        "Claude Code opened beside #%d",
	LaunchEnded:         "Claude Code ended; back at #%d",
	LaunchEndedError:    "Claude Code ended with an error: %s",
	LaunchNotHandedOver: "This ticket's address cannot be handed over; nothing opened",
	LaunchNoFolder:      "Folder not found: %s",
	LaunchNotADirectory: "Not a folder: %s",
	LaunchBadFolder:     "This folder cannot be typed into a shell: %s",
	LaunchNoFiles:       "No files for Claude Code: %s",
	LaunchNoClaude:      "claude was not found on the PATH",
	LaunchNoPermission:  "macOS does not let this terminal control iTerm: allow it in System Settings > Privacy & Security > Automation",
	LaunchSessionGone:   "iTerm did not find this session; nothing opened",
	LaunchNoAnswer:      "iTerm did not answer within 5 s; a pane may still open. If macOS asks for permission, allow it",
	LaunchUntracked:     "The state of Claude Code beside #%d cannot be shown: %s",
	OpeningFile:         "Opening %s\u2026",
	FileOpened:          "Sent %s to the browser",
	FileNoOpener:        "No browser can be opened here",
	FileNotHandedOver:   "The file's address did not pass its check",
	FileOpenFailed:      "The browser could not be opened",
	FileNoAnswer:        "The browser did not answer in time; it may still open",
	OpenPageKey:         "w", OpenPageHelp: "open in browser",
	OpeningTicketPage: "Opening ticket #%d in the browser\u2026", OpeningMeetingPage: "Opening the meeting in the browser\u2026",
	OpeningConversationPage: "Opening the conversation in the browser\u2026", ConversationPageOpened: "Sent the conversation to the browser",
	TicketPageOpened: "Sent ticket #%d to the browser", MeetingPageOpened: "Sent the meeting to the browser",
	PageNotHandedOver: "The page's address did not pass its check",
	AgentLine:         "Agent %s · for %s",
	AgentApproval:     "waiting for approval", AgentWaiting: "waiting for you", AgentLost: "lost",
	AgentWorking: "working", AgentStarting: "starting", AgentEnded: "ended",
	AgeSeconds: "%d s", AgeMinutes: "%d min", AgeHours: "%d h", AgeDays: "%d d",
	LaunchFailed:     "iTerm could not open a pane",
	LaunchTmuxFailed: "tmux could not start Claude Code",
	RightKey:         "right", IntoTicketHelp: "into ticket",
	// L2: the path in the second line, its places and their details.
	PathStep: " › ", PathDetail: " · ",
	// The mark after the name of the token's own person in a comment.
	You: "(you)",
	// The labels of a ticket's meta bar.
	BarStatus: "Status", BarProject: "Project", BarPeople: "People", BarUpdated: "Updated",
	// C9b: the header's summary and the area's title, the key that opens
	// the agents, the meta bar's label of a ticket's agent and the age of
	// its state after its word there.
	Agents: "Agents", AgentsKey: "A", AgentsHelp: "agents",
	BarAgent: "Agent", AgentMeta: "· %s",
	// C9c: the key that removes an agent, and the notices of its result.
	RemoveAgentKey: "d", RemoveAgentHelp: "remove agent", EndAgentHelp: "end agent",
	EndAgentAction: "End agent", EndAgentText: "This stops its Claude Code session and removes the agent. The conversation stays with Claude Code.",
	AgentRemoved:    "Agent #%d removed.",
	AgentNotRemoved: "Agent #%d could not be removed: %s",
	AgentNotSeen:    "Agent #%d is seen for this run only: %s",
	AgentsTooMany:   "The agents' directory holds too many files to read; the next start cleans it up.",
	// S6: the label of the time the person booked on the ticket.
	BarBooked: "Booked by you", BarKeys: "Actions", MetaBooked: "booked by you %s",
	// C9c: x on an agent.
	JumpHelp: "jump to agent", AgainHelp: "start agent again",
	AgentHintJump: "x jump to it", AgentHintAgain: "x start again", AgentHintRemove: "d remove", AgentHintEnd: "d end",
	Jumping:         "Switching to the agent of #%d\u2026",
	Jumped:          "Switched to the agent of #%d",
	JumpPaneGone:    "The pane of the agent of #%d was not found; it was closed",
	JumpNoPane:      "No pane of the agent of #%d is known in this terminal",
	JumpFailed:      "iTerm did not switch to the agent's pane",
	StartingAgain:   "Starting the agent of #%d again\u2026",
	LaunchResumed:   "Claude Code started again beside #%d",
	AgentLostPane:   "The agent of #%d is lost: its pane is gone",
	AgainNotStarted: "Claude Code did not start again beside #%d; the agent stays",
	AgentNotSettled: "The agents of #%d could not be updated: %s",
	// M1: the box's title, the caret of the active field, what stands in
	// the box's error line, and the keys of a field.
	DialogTitle: "%s · #%d %s", DialogTitleNamed: "%s · %s", DialogCaret: "\u258f",
	DialogSending: "Sending\u2026", DialogRefused: "Not sent", DialogCut: "%s cut at %d characters",
	DialogRequired: "%s is required",
	BookKey:        "b", BookHelp: "book time", BookAction: "Book time", BookSendHelp: "book",
	BookDuration: "Duration", BookDurationHint: "30, 1:30 or 1.5", BookNote: "Note",
	BookDone: "%s booked on #%d", BookNotBooked: "Not booked on #%d: %s",
	BookNotSent: "Not booked; the server was not reached", BookRateLimited: "Not booked; rate limited",
	BookForbidden: "You may not book time on this ticket", BookGone: "This ticket is gone, or no longer yours to see",
	BookBusy:           "A booking of this ticket is still on its way",
	BookUnclearReading: "Not clear whether it was booked; reading the time\u2026",
	BookUnclearRead:    "Not clear whether it was booked. Booked by you now: %s",
	BookUnclear:        "Not clear whether it was booked",
	BookUnclearNotice:  "Not clear whether it was booked on #%d; check the time on the ticket",
	AddCommentKey:      "k", AddCommentHelp: "add comment", CommentAction: "Comment", CommentText: "Text", CommentHint: "Plain text",
	CommentDone: "Comment posted on #%d", CommentNotPosted: "Not posted on #%d: %s",
	CommentNotSent: "Not posted; the server was not reached", CommentRateLimited: "Not posted; rate limited",
	CommentForbidden: "You may not comment on this ticket", CommentBusy: "A comment on this ticket is still on its way",
	CommentUnclearReading: "Not clear whether it was posted; reading the ticket\u2026",
	CommentUnclear:        "Not clear whether it was posted; check the ticket behind this box",
	CommentUnclearNotice:  "Not clear whether it was posted on #%d; check the ticket",
	SendKey:               "ctrl+s", SendHelp: "send", NextFieldHelp: "next field", NewLineHelp: "new line",
	Unlisted: "(not listed)",
	Meetings: "Meetings", Meeting: "Meeting", OpenMeetingsHelp: "open meetings", MeetingsHelp: "meetings",
	NoMeetings: "No meetings.", NoMeetingMatches: "No meetings match the search.", NoneOnMeetingPage: "No meetings on this page.",
	UntitledMeeting: "Untitled meeting", UnknownCreator: "Creator unknown",
	LabelTitle: "Title", LabelDate: "Date", LabelDuration: "Duration", LabelCreator: "Created by", NoDuration: "No duration",
	MeetingSummary: "Summary", MeetingNotes: "Notes", MeetingTranscript: "Transcript",
	NothingWritten: "Nothing written down for this meeting.",
	BarDate:        "Date", BarDuration: "Duration", BarParticipants: "Participants", UnknownParticipant: "Name unknown",
	MetaParticipants: "with %s",
	FindLine:         "Find: ", FindHelp: "find", HitKey: "n/N", HitHelp: "next/prev hit", EndFindHelp: "end find",
	FindPlace: "%d of %d", FindFromTop: "%d of %d, from the top", FindFromBottom: "%d of %d, from the bottom",
	FindNoMatch: "no match",
	FindFound:   "%d found", FindReading: "reading page %d of %d",
	FindPageFailed: "page %d did not load", FindPagesFailed: "%d pages did not load",
	FindSearched: "%d of %d comments searched",
	Messages:     "Messages", Conversation: "Conversation", OpenMessagesHelp: "open messages", MessagesHelp: "messages",
	NoConversations: "No conversations.", NoneOnConversationPage: "No conversations on this page.",
	NoConversationsReach: "No conversations. Where the token reaches only some projects, it reads none.",
	UntitledConversation: "Untitled conversation", OwnMessage: "You", OneFile: "1 file", FileCount: "%d files",
	NoMessages: "No messages.", OlderMessages: "Older messages: %s at the top.",
	OlderKey: "u", OlderCtrlKey: "ctrl+u",
	OlderLoading: "Loading older messages…", OlderFailed: "Older messages failed: %s retries.",
	NewMessages: "%d new", NewMessage: "new", NewBelow: "New messages below.",
	ReadNotSent:     "Not marked as read; the server was not reached. Refresh tries again.",
	ReadRateLimited: "Not marked as read; rate limited. Refresh tries again.",
	ReadRefused:     "Not marked as read: %s", ReadForbidden: "You may not mark this conversation",
	ReadUnknown: "Result of marking as read unknown. Refresh reads again.",
	ReplyDone:   "Reply sent in %s", ReplyNotDone: "Reply not sent in %s: %s",
	ReplyNotSent: "Not sent; the server was not reached", ReplyRateLimited: "Not sent; rate limited",
	ReplyForbidden: "You may not write in this conversation", ReplyBusy: "A reply in this conversation is still on its way",
	ReplyUnclearReading: "Not clear whether it was sent; reading the conversation\u2026",
	ReplyUnclearNotRead: "Not clear whether it was sent; the conversation could not be read. Ctrl+R reads it again.",
	ReplyUnclear:        "Not clear whether it was sent; check the conversation above",
	ReplyUnclearNotice:  "Not clear whether it was sent in %s; check the conversation",
	ComposerHint:        "Write a message\u2026", ReplySending: "Sending\u2026", ReplyNotYet: "Not sent; the conversation is not read yet",
	ReplyTooLong:  "Not sent; %d characters, at most %d",
	ShiftEnterKey: "shift+enter", CtrlJKey: "ctrl+j", CtrlPageKey: "ctrl+u/ctrl+d", CtrlRKey: "ctrl+r", CtrlOKey: "ctrl+o",
	NoReplyAlone:  "No reply possible; nobody else is here.",
	NoReply:       "No reply possible in this conversation.",
	FileTakenBack: "1 file taken back", FilesTakenBack: "%d files taken back",
	EntryAdded: "%s added somebody.", EntryRemoved: "%s removed somebody.",
	EntryAccepted: "%s accepted an invitation and takes part now.", EntryEnded: "Somebody no longer takes part.",
	EntrySuccessor: "A successor joined, agreed by %s.", EntryOther: "The conversation was changed.",
	People: "People", Person: "Person", OpenPeopleHelp: "open people", PeopleHelp: "people",
	NoPeople: "No people yet.", NoPeopleShown: "No people to show. None of your organisations shows its people to this token.",
	NoPersonMatches: "No person matches the search.", NoneOnPeoplePage: "No people on this page.",
	UnnamedPerson: "Unnamed person", KindMember: "Member", KindContact: "Contact",
	KnownIn: "in %s", KnownInMore: "in %s +%d",
	LabelFunction: "Function", LabelDepartment: "Department", LabelCompany: "Company", LabelLastContact: "Last contact",
	LabelSalutation: "Salutation", LabelEmail: "Email", LabelPhone: "Phone", LabelDetail: "Detail", NotesFrom: "Notes from %s",
	LastContactOf: "%s (%s)", ContactMeeting: "meeting", ContactTicket: "ticket",
}
