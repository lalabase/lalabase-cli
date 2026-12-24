// Package features decides which features a server supports, from its
// tools/list: a feature is on when its tool is there and the tool's input
// schema declares every argument the feature sends. The server's version is
// shown and compared with the version the client was tested against, but it
// never switches anything on or off: S1 extends existing tools, so a tool name
// or a version number alone says nothing.
//
// Since K0 a feature may name the REST capabilities its REST way needs, as
// GET /api/v1/me lists them (the core's R0). A server that lists them all
// gets the REST way; any other, the MCP way, while both exist. A server
// without capabilities (before R0) keeps every feature it had. K1 names
// them for the ticket view (the core's R1), K3a for a comment in plain text
// (the core's R3a). K6 adds a feature with the REST way alone, the booking
// of time: it has no tool, so a server that does not list its capability has
// no such feature; K7a a second, a project's meetings (the core's R8).
// Every other feature has the MCP way alone.
package features

import (
	"slices"
	"strconv"
	"strings"

	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/transport"
)

// MinTestedServerVersion is the MCP surface the client was tested against:
// the version of the contract copy in internal/contract, server slices S1,
// S2, S2b and S6 included (0.13.0 adds the people tools, which the client
// does not use, 0.13.1 the bound of an idempotency key, far above this
// client's keys, 0.14.0 the files of a comment, a field no feature waits
// for, 0.15.0 and 0.16.0 the tools list_organisations, list_projects and
// create_meeting, which the client does not use, 0.17.0 get_meeting, which
// Claude Code calls beside a meeting, not the client, 0.18.0 get_glossary,
// which the client does not use, 0.19.0 the field arrived_at of an inbox row
// and the argument arrived_since, 0.19.1 an empty available_statuses for a
// caller who does not read the project's tickets, 0.20.0 what a client is
// told about a tool before it calls one, and 0.21.0 the field line of an
// inbox row and a plainer message in the one the client shows; no feature
// waits for any of these).
const MinTestedServerVersion = "0.21.0"

// Feature is one thing the client offers, and what it needs from the server.
type Feature struct {
	Name string
	// Spec is the adapter the feature runs; its Args must be declared. A
	// spec without a tool is a feature with the REST way alone.
	Spec api.Spec
	// ExtraArgs are arguments the feature needs beyond the adapter's base set.
	ExtraArgs []string
	// Since names the server slice that brings the feature, through an
	// argument of a tool the contract had (ExtraArgs) or a tool of its own;
	// empty for one the contract has had from the start.
	Since string
	// Capabilities are the REST capabilities its REST way needs, every
	// one of them ("posts.create", "idempotency"); empty for a feature
	// that has the MCP way alone.
	Capabilities []string
}

// Way is how a feature that is on reaches the server.
type Way int

const (
	// MCP: the feature's tool (Feature.Spec).
	MCP Way = iota
	// REST: the endpoints its capabilities name.
	REST
)

func (w Way) String() string {
	if w == REST {
		return "rest"
	}
	return "mcp"
}

// The REST capabilities of the ticket view (K1). tickets.list and
// tickets.show came with the core's R0; tickets.paging is R1's, which
// brought the list's meta.available_statuses and the ticket as a page: a
// server with R0 alone keeps the tools, its list has no status catalogue
// and its ticket no counts. A list and its search are one read, as are a
// ticket and its pages: each pair needs the same. The texts whole need
// one comment's route beside the pages.
var (
	listREST   = []string{"tickets.list", "tickets.paging"}
	ticketREST = []string{"tickets.show", "tickets.paging"}
	wholeREST  = []string{"tickets.show", "tickets.paging", "posts.show"}
)

// All features, in the order the interface offers them.
var All = []Feature{
	{Name: "inbox", Spec: api.NotificationsSpec},
	{Name: "mark_read", Spec: api.MarkReadSpec},
	{Name: "tickets", Spec: api.TicketsSpec, Capabilities: listREST},
	{Name: "tickets_search", Spec: api.TicketsSpec, ExtraArgs: []string{"q"}, Capabilities: listREST},
	{Name: "ticket", Spec: api.TicketSpec, Capabilities: ticketREST},
	{Name: "comment", Spec: api.CommentSpec},
	{Name: "knowledge_search", Spec: api.KnowledgeSpec},
	{Name: "inbox_by_organisation", Spec: api.NotificationsSpec, ExtraArgs: []string{"organisation_id"}, Since: "S1"},
	{Name: "ticket_posts_paged", Spec: api.TicketSpec, ExtraArgs: []string{"posts_page", "posts_per_page", "posts_order", "attachments_page"}, Since: "S1", Capabilities: ticketREST},
	{Name: "ticket_full_text", Spec: api.TicketSpec, ExtraArgs: []string{"full_text", "post_id"}, Since: "S1", Capabilities: wholeREST},
	// C2: the writes on a ticket. ticket_update needs the whole tool, every
	// argument its spec declares (a server with half of it keeps it off);
	// comment_plain needs format on top of the base feature comment, or,
	// since K3a and first, the REST capability that takes post[format].
	{Name: "ticket_update", Spec: api.UpdateTicketSpec, Since: "S2"},
	{Name: "comment_plain", Spec: api.CommentSpec, ExtraArgs: []string{"format"}, Since: "S2b", Capabilities: []string{"posts.plain"}},
	// S6: the time the person booked on a ticket, in its meta bar.
	{Name: "booked_time", Spec: api.BookedTimeSpec, Since: "S6"},
	// K6: booking time on a ticket, the first write over REST.
	{Name: "time_book", Spec: api.BookTimeSpec, Since: "R6", Capabilities: []string{"time_sessions.book"}},
	// K7a: a project's meetings, read only, the REST way alone; the search
	// is part of the list.
	{Name: "meetings", Spec: api.MeetingsRESTSpec, Since: "R8", Capabilities: []string{"meetings.list"}},
	// K7b: one meeting, whole, in the object pane; without it the pane
	// shows the row's facts as in K7a.
	{Name: "meeting", Spec: api.MeetingRESTSpec, Since: "R8", Capabilities: []string{"meetings.show"}},
	// K7e: how many meetings an organisation has, for its entry of the
	// chooser; without it the entry says nothing of it.
	{Name: "organisation_meetings", Spec: api.OrganisationMeetingsRESTSpec, Since: "API 1.28", Capabilities: []string{"organisation_meetings.list"}},
	// N1: the person's conversations, the REST way alone.
	{Name: "conversations", Spec: api.ConversationsRESTSpec, Since: "API 1.18", Capabilities: []string{"conversations.list"}},
	// N2: one conversation and its posts in the object pane; without it the
	// pane shows the row's facts as in N1.
	{Name: "conversation", Spec: api.ConversationRESTSpec, Since: "API 1.18", Capabilities: []string{"conversations.show", "conversations.posts"}},
	// N3: the read mark follows what the pane shows; without it the unread
	// counts stay.
	{Name: "conversation_read", Spec: api.MarkConversationSpec, Since: "API 1.18", Capabilities: []string{"conversations.read"}},
	// N4: a reply; without it k does nothing there.
	{Name: "conversation_reply", Spec: api.PostToConversationSpec, Since: "API 1.18", Capabilities: []string{"conversations.post"}},
	// P1: the people of all organisations, read only, the REST way alone.
	{Name: "people", Spec: api.PeopleRESTSpec, Since: "API 1.19", Capabilities: []string{"all_people.list"}},
	// P2: the card of one person in the object pane; without it the pane shows
	// what the row says as in P1.
	{Name: "person", Spec: api.PersonRESTSpec, Since: "API 1.19", Capabilities: []string{"all_people.show"}},
}

// Report is what one server supports.
type Report struct {
	Server transport.ServerInfo
	// Enabled says, per feature name, whether it is on.
	Enabled map[string]bool
	// Via says, per feature that is on, the way it takes.
	Via map[string]Way
	// Missing says, per feature that is off, what is missing
	// ("tool post_comment", "list_tickets: argument q").
	Missing map[string][]string
	// Unused are tools no feature uses: a notice that the server is newer,
	// never a reason to switch something off.
	Unused []string
	// BelowTested: the server's version is older than MinTestedServerVersion,
	// or it names none the client can read. A notice; the schemas decide.
	BelowTested bool
}

// Detect checks every feature against the tools a server lists and the
// REST capabilities its /me names (nil for a server that names none).
func Detect(server transport.ServerInfo, tools []transport.Tool, capabilities []string) Report {
	return detect(All, server, tools, capabilities)
}

func detect(all []Feature, server transport.ServerInfo, tools []transport.Tool, capabilities []string) Report {
	byName := map[string]transport.Tool{}
	for _, tool := range tools {
		byName[tool.Name] = tool
	}
	report := Report{Server: server, Enabled: map[string]bool{}, Via: map[string]Way{}, Missing: map[string][]string{}}
	used := map[string]bool{}
	for _, f := range all {
		used[f.Spec.Tool] = true
		restMissing := lacking(f.Capabilities, capabilities)
		if len(f.Capabilities) > 0 && len(restMissing) == 0 {
			report.Enabled[f.Name], report.Via[f.Name] = true, REST
			continue
		}
		if f.Spec.Tool == "" {
			// The REST way alone (K6): no tool stands in for it.
			report.Missing[f.Name] = restMissing
			continue
		}
		missing := toolMissing(f, byName)
		if len(missing) == 0 {
			report.Enabled[f.Name], report.Via[f.Name] = true, MCP
			continue
		}
		report.Missing[f.Name] = append(missing, restMissing...)
	}
	for _, tool := range tools {
		if !used[tool.Name] {
			report.Unused = append(report.Unused, tool.Name)
		}
	}
	report.BelowTested = olderThan(server.Version, MinTestedServerVersion)
	return report
}

// toolMissing says what the feature's MCP way lacks: its tool, or an
// argument the tool's schema does not declare.
func toolMissing(f Feature, byName map[string]transport.Tool) []string {
	tool, ok := byName[f.Spec.Tool]
	if !ok {
		return []string{"tool " + f.Spec.Tool}
	}
	props := tool.Properties()
	var missing []string
	for _, arg := range append(slices.Clone(f.Spec.Args), f.ExtraArgs...) {
		if _, ok := props[arg]; !ok {
			missing = append(missing, f.Spec.Tool+": argument "+arg)
		}
	}
	return missing
}

// lacking names the capabilities of need the server does not list.
func lacking(need, listed []string) []string {
	var out []string
	for _, c := range need {
		if !slices.Contains(listed, c) {
			out = append(out, "capability "+c)
		}
	}
	return out
}

// olderThan compares "major.minor.patch" versions; a pre-release suffix is
// ignored, a missing patch counts as 0. A version that cannot be read counts
// as older: the client cannot say it was tested against it.
func olderThan(version, minimum string) bool {
	v, ok := parse(version)
	if !ok {
		return true
	}
	m, _ := parse(minimum)
	return slices.Compare(v, m) < 0
}

func parse(version string) ([]int, bool) {
	core, _, _ := strings.Cut(version, "-")
	parts := strings.Split(core, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return nil, false
	}
	out := make([]int, 3)
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, false
		}
		out[i] = n
	}
	return out, true
}
