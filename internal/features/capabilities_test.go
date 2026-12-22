package features

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/contract"
	"github.com/gboyke/lalabase-cli/internal/transport"
)

// K0: a feature can name the REST capabilities (GET /api/v1/me, since the
// core's R0) its REST way needs. A server that lists them all gets the
// REST way; one without capabilities, or without one of them, the MCP
// way, as long as both exist. The mechanics are tested with features of
// the tests' own; K1 names them for the ticket view.

// contractCapabilities are the capabilities of the recorded /me.
func contractCapabilities(t *testing.T) []string {
	t.Helper()
	file, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data struct {
			Capabilities []string `json:"capabilities"`
		} `json:"data"`
	}
	if err := json.Unmarshal(file.Contract.REST["GET /api/v1/me"]["ok"].Response.Body, &body); err != nil || len(body.Data.Capabilities) == 0 {
		t.Fatalf("the recorded /me names no capabilities: %v", err)
	}
	return body.Data.Capabilities
}

// testFeatures stand for features K1 switches: a comment, which writes,
// and the inbox, which reads.
var testFeatures = []Feature{
	{Name: "comment", Spec: api.CommentSpec, Capabilities: []string{"posts.create", "idempotency", "error_codes"}},
	{Name: "inbox", Spec: api.NotificationsSpec, Capabilities: []string{"notifications.list", "error_codes"}},
	{Name: "knowledge_search", Spec: api.KnowledgeSpec},
}

func TestAFeatureTakesTheRESTWayWhenTheServerListsItsCapabilities(t *testing.T) {
	tools, _ := contractTools(t)
	caps := contractCapabilities(t)
	without := func(name string) []string {
		return slices.DeleteFunc(slices.Clone(caps), func(c string) bool { return c == name })
	}
	withoutTool := func(name string) []transport.Tool {
		return slices.DeleteFunc(slices.Clone(tools), func(tool transport.Tool) bool { return tool.Name == name })
	}
	cases := []struct {
		name  string
		tools []transport.Tool
		caps  []string
		want  map[string]Way // a feature not named here is off
	}{
		{"every capability", tools, caps, map[string]Way{"comment": REST, "inbox": REST, "knowledge_search": MCP}},
		{"a server before R0 (no capabilities)", tools, nil, map[string]Way{"comment": MCP, "inbox": MCP, "knowledge_search": MCP}},
		{"an empty list", tools, []string{}, map[string]Way{"comment": MCP, "inbox": MCP, "knowledge_search": MCP}},
		{"one capability missing", tools, without("posts.create"), map[string]Way{"comment": MCP, "inbox": REST, "knowledge_search": MCP}},
		{"a feature of the API missing", tools, without("error_codes"), map[string]Way{"comment": MCP, "inbox": MCP, "knowledge_search": MCP}},
		{"the tool missing, REST there", withoutTool("post_comment"), caps, map[string]Way{"comment": REST, "inbox": REST, "knowledge_search": MCP}},
		{"the tool missing, no capabilities", withoutTool("post_comment"), nil, map[string]Way{"inbox": MCP, "knowledge_search": MCP}},
	}
	for _, tc := range cases {
		report := detect(testFeatures, contractServer, tc.tools, tc.caps)
		for _, f := range testFeatures {
			want, on := tc.want[f.Name]
			if report.Enabled[f.Name] != on {
				t.Errorf("%s: %s on %v, want %v (missing %v)", tc.name, f.Name, report.Enabled[f.Name], on, report.Missing[f.Name])
				continue
			}
			if on && report.Via[f.Name] != want {
				t.Errorf("%s: %s via %v, want %v", tc.name, f.Name, report.Via[f.Name], want)
			}
			if _, has := report.Via[f.Name]; !on && has {
				t.Errorf("%s: %s is off and has a way", tc.name, f.Name)
			}
		}
	}
	// A feature off on both ways names what each lacks.
	report := detect(testFeatures, contractServer, withoutTool("post_comment"), without("posts.create"))
	if missing := report.Missing["comment"]; !slices.Contains(missing, "tool post_comment") || !slices.Contains(missing, "capability posts.create") {
		t.Fatalf("missing %v", missing)
	}
}

// meCapabilities reads the capabilities of a recorded /me kept beside the
// tests.
func meCapabilities(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var recorded struct {
		Body struct {
			Data struct {
				APIVersion   string   `json:"api_version"`
				Capabilities []string `json:"capabilities"`
			} `json:"data"`
		} `json:"body"`
	}
	if err := json.Unmarshal(raw, &recorded); err != nil || len(recorded.Body.Data.Capabilities) == 0 {
		t.Fatalf("%s: %v", path, err)
	}
	return recorded.Body.Data.Capabilities
}

// ticketView are the five features K1 switches: the list, its search, the
// ticket, its pages and its texts whole.
var ticketView = []string{"tickets", "tickets_search", "ticket", "ticket_posts_paged", "ticket_full_text"}

// ownWay are the other features that name capabilities, each with a test of
// its own: the booking (K6), the comment (K3a), the meetings, the meeting and
// how many an organisation has (K7a, K7b, K7e), the conversations, the conversation, its read mark and a reply
// (N1 to N4), the people and one of them (P1, P2).
var ownWay = []string{bookFeature, commentFeature, meetingsFeature, meetingFeature, organisationMeetingsFeature, conversationsFeature, conversationFeature, conversationReadFeature, conversationReplyFeature, peopleFeature, personFeature}

// K1: a server that lists the capabilities of the core's R1 gets the
// ticket view over REST, feature by feature; one before R1 (its /me of
// API 1.2.0 recorded beside the tests) or before R0 (no capabilities)
// keeps the tools. Every other feature takes the tools whatever the
// server lists, but the two writes with a test of their own.
func TestTheTicketViewTakesTheRESTWayWithTheCapabilitiesOfR1(t *testing.T) {
	tools, _ := contractTools(t)
	caps := contractCapabilities(t)
	without := func(names ...string) []string {
		return slices.DeleteFunc(slices.Clone(caps), func(c string) bool { return slices.Contains(names, c) })
	}
	viewTools := func(tools []transport.Tool) []transport.Tool {
		return slices.DeleteFunc(slices.Clone(tools), func(tool transport.Tool) bool {
			return tool.Name == "list_tickets" || tool.Name == "get_ticket"
		})
	}
	rest := func(names ...string) map[string]Way {
		out := map[string]Way{}
		for _, name := range names {
			out[name] = REST
		}
		return out
	}
	cases := []struct {
		name  string
		tools []transport.Tool
		caps  []string
		rest  map[string]Way // the features over REST; every other one is on over MCP
		off   []string
	}{
		{"the contract's /me (API 1.30.1)", tools, caps, rest(ticketView...), nil},
		{"a /me of API 1.2.0, before R1", tools, meCapabilities(t, "testdata/me_1.2.0.json"), nil, nil},
		{"no capabilities, before R0", tools, nil, nil, nil},
		{"without tickets.paging", tools, without("tickets.paging"), nil, nil},
		{"without posts.show", tools, without("posts.show"), rest("tickets", "tickets_search", "ticket", "ticket_posts_paged"), nil},
		{"without tickets.list", tools, without("tickets.list"), rest("ticket", "ticket_posts_paged", "ticket_full_text"), nil},
		{"without tickets.show", tools, without("tickets.show"), rest("tickets", "tickets_search"), nil},
		// R1's number route is not needed: the client opens tickets by id.
		{"without tickets.by_number", tools, without("tickets.by_number"), rest(ticketView...), nil},
		{"the tools gone, the capabilities there", viewTools(tools), caps, rest(ticketView...), nil},
		{"the tools gone, no capabilities", viewTools(tools), nil, nil, ticketView},
	}
	for _, tc := range cases {
		report := Detect(contractServer, tc.tools, tc.caps)
		for _, f := range All {
			if slices.Contains(ownWay, f.Name) {
				continue // each has a test of its own below
			}
			off := slices.Contains(tc.off, f.Name)
			if report.Enabled[f.Name] == off {
				t.Errorf("%s: %s on %v (missing %v)", tc.name, f.Name, report.Enabled[f.Name], report.Missing[f.Name])
				continue
			}
			want := MCP
			if w, ok := tc.rest[f.Name]; ok {
				want = w
			}
			if !off && report.Via[f.Name] != want {
				t.Errorf("%s: %s via %v, want %v", tc.name, f.Name, report.Via[f.Name], want)
			}
		}
	}
}

// bookFeature is the feature of a booking (K6).
const bookFeature = "time_book"

// K6: a booking has the REST way alone. The capability turns it on and
// nothing else does: the tool create_time_session stands in every server's
// list, and the client never used it. A server without the capability has
// no booking, and the report says what it lacks.
func TestABookingTakesTheRESTWayAlone(t *testing.T) {
	tools, _ := contractTools(t)
	if !slices.ContainsFunc(tools, func(tool transport.Tool) bool { return tool.Name == "create_time_session" }) {
		t.Fatal("the contract no longer lists create_time_session: this test proves nothing then")
	}
	caps := contractCapabilities(t)
	on := Detect(contractServer, tools, caps)
	if !on.Enabled[bookFeature] || on.Via[bookFeature] != REST || len(on.Missing[bookFeature]) != 0 {
		t.Fatalf("on %v via %v, missing %v", on.Enabled[bookFeature], on.Via[bookFeature], on.Missing[bookFeature])
	}
	without := slices.DeleteFunc(slices.Clone(caps), func(c string) bool { return c == "time_sessions.book" })
	for name, listed := range map[string][]string{"without the capability": without, "no capabilities, before R0": nil} {
		report := Detect(contractServer, tools, listed)
		if _, way := report.Via[bookFeature]; report.Enabled[bookFeature] || way {
			t.Errorf("%s: on %v via %v", name, report.Enabled[bookFeature], report.Via[bookFeature])
		}
		if !slices.Equal(report.Missing[bookFeature], []string{"capability time_sessions.book"}) {
			t.Errorf("%s: missing %v", name, report.Missing[bookFeature])
		}
	}
}

// meetingsFeature is the feature of a project's meetings (K7a).
const meetingsFeature = "meetings"

// K7a: a project's meetings have the REST way alone, as a booking: no tool
// reads them. meetings.list turns them on (the search is part of the
// list); a server without it, or before R0, has no meetings, and keeps
// every other feature.
func TestMeetingsTakeTheRESTWayAlone(t *testing.T) {
	tools, _ := contractTools(t)
	caps := contractCapabilities(t)
	on := Detect(contractServer, tools, caps)
	if !on.Enabled[meetingsFeature] || on.Via[meetingsFeature] != REST || len(on.Missing[meetingsFeature]) != 0 {
		t.Fatalf("on %v via %v, missing %v", on.Enabled[meetingsFeature], on.Via[meetingsFeature], on.Missing[meetingsFeature])
	}
	without := slices.DeleteFunc(slices.Clone(caps), func(c string) bool { return c == "meetings.list" })
	for name, listed := range map[string][]string{"without the capability": without, "no capabilities, before R0": nil} {
		report := Detect(contractServer, tools, listed)
		if _, way := report.Via[meetingsFeature]; report.Enabled[meetingsFeature] || way {
			t.Errorf("%s: on %v via %v", name, report.Enabled[meetingsFeature], report.Via[meetingsFeature])
		}
		if !slices.Equal(report.Missing[meetingsFeature], []string{"capability meetings.list"}) {
			t.Errorf("%s: missing %v", name, report.Missing[meetingsFeature])
		}
		for _, other := range []string{"inbox", "tickets", "ticket"} {
			if !report.Enabled[other] {
				t.Errorf("%s: %s is off", name, other)
			}
		}
	}
	// meetings.show alone turns nothing on: the list is what K7a reads.
	if report := Detect(contractServer, tools, []string{"meetings.show"}); report.Enabled[meetingsFeature] {
		t.Error("meetings.show alone turned the meetings on")
	}
}

// meetingFeature is the feature of one meeting, whole (K7b).
const meetingFeature = "meeting"

// K7b: one meeting has the REST way alone; meetings.show turns it on, and
// a server without it keeps the list.
func TestOneMeetingTakesTheRESTWayAlone(t *testing.T) {
	tools, _ := contractTools(t)
	caps := contractCapabilities(t)
	if on := Detect(contractServer, tools, caps); !on.Enabled[meetingFeature] || on.Via[meetingFeature] != REST {
		t.Fatalf("on %v via %v, missing %v", on.Enabled[meetingFeature], on.Via[meetingFeature], on.Missing[meetingFeature])
	}
	without := slices.DeleteFunc(slices.Clone(caps), func(c string) bool { return c == "meetings.show" })
	report := Detect(contractServer, tools, without)
	if report.Enabled[meetingFeature] || !report.Enabled[meetingsFeature] {
		t.Fatalf("meeting %v, meetings %v", report.Enabled[meetingFeature], report.Enabled[meetingsFeature])
	}
	if !slices.Equal(report.Missing[meetingFeature], []string{"capability meetings.show"}) {
		t.Fatalf("missing %v", report.Missing[meetingFeature])
	}
}

// conversationsFeature is the feature of the person's conversations (N1).
const conversationsFeature = "conversations"

// conversationFeature is the feature of one conversation in the pane (N2).
const conversationFeature = "conversation"

// N2: one conversation needs its two reads; the list stays on without them.
func TestAConversationNeedsBothItsReads(t *testing.T) {
	tools, _ := contractTools(t)
	caps := contractCapabilities(t)
	if on := Detect(contractServer, tools, caps); !on.Enabled[conversationFeature] || on.Via[conversationFeature] != REST {
		t.Fatalf("on %v via %v", on.Enabled[conversationFeature], on.Via[conversationFeature])
	}
	for _, capability := range []string{"conversations.show", "conversations.posts"} {
		listed := slices.DeleteFunc(slices.Clone(caps), func(c string) bool { return c == capability })
		report := Detect(contractServer, tools, listed)
		if report.Enabled[conversationFeature] || !report.Enabled[conversationsFeature] || !slices.Equal(report.Missing[conversationFeature], []string{"capability " + capability}) {
			t.Errorf("without %s: on %v, missing %v", capability, report.Enabled[conversationFeature], report.Missing[conversationFeature])
		}
	}
}

// The features of the read mark (N3) and of a reply (N4).
const (
	conversationReadFeature  = "conversation_read"
	conversationReplyFeature = "conversation_reply"
)

// N3, N4: without the read mark or a reply a conversation is read as before,
// and neither needs the other.
func TestEveryWriteOnAConversationIsAFeatureOfItsOwn(t *testing.T) {
	tools, _ := contractTools(t)
	caps := contractCapabilities(t)
	writes := map[string]string{conversationReadFeature: "conversations.read", conversationReplyFeature: "conversations.post"}
	for feature, capability := range writes {
		if on := Detect(contractServer, tools, caps); !on.Enabled[feature] || on.Via[feature] != REST {
			t.Fatalf("%s: on %v via %v", feature, on.Enabled[feature], on.Via[feature])
		}
		report := Detect(contractServer, tools, slices.DeleteFunc(slices.Clone(caps), func(c string) bool { return c == capability }))
		for name := range writes {
			if report.Enabled[name] != (name != feature) {
				t.Errorf("without %s: %s on %v", capability, name, report.Enabled[name])
			}
		}
		if !report.Enabled[conversationFeature] {
			t.Errorf("without %s: no conversation", capability)
		}
	}
}

// N1: conversations have the REST way alone; conversations.list turns the
// list on, and nothing of theirs without it. A server before API 1.18
// keeps everything else.
func TestConversationsTakeTheRESTWayAlone(t *testing.T) {
	tools, _ := contractTools(t)
	caps := contractCapabilities(t)
	if on := Detect(contractServer, tools, caps); !on.Enabled[conversationsFeature] || on.Via[conversationsFeature] != REST {
		t.Fatalf("on %v via %v, missing %v", on.Enabled[conversationsFeature], on.Via[conversationsFeature], on.Missing[conversationsFeature])
	}
	without := slices.DeleteFunc(slices.Clone(caps), func(c string) bool { return c == "conversations.list" })
	for name, listed := range map[string][]string{"without the capability": without, "no capabilities, before R0": nil} {
		report := Detect(contractServer, tools, listed)
		if report.Enabled[conversationsFeature] || !report.Enabled["inbox"] || !slices.Equal(report.Missing[conversationsFeature], []string{"capability conversations.list"}) {
			t.Errorf("%s: on %v, missing %v", name, report.Enabled[conversationsFeature], report.Missing[conversationsFeature])
		}
	}
}

// A list and its search are one read: they need the same capabilities,
// or a search would go over REST while the list stays on the tools.
// Likewise a ticket and its pages.
func TestTheReadsOfOneRequestNeedTheSameCapabilities(t *testing.T) {
	need := map[string][]string{}
	for _, f := range All {
		need[f.Name] = slices.Sorted(slices.Values(f.Capabilities))
	}
	for _, pair := range [][2]string{{"tickets", "tickets_search"}, {"ticket", "ticket_posts_paged"}} {
		if !slices.Equal(need[pair[0]], need[pair[1]]) {
			t.Errorf("%s needs %v, %s %v", pair[0], need[pair[0]], pair[1], need[pair[1]])
		}
	}
	// The texts whole need what the ticket needs, and one comment's route.
	for _, c := range need["ticket"] {
		if !slices.Contains(need["ticket_full_text"], c) {
			t.Errorf("ticket_full_text lacks %s", c)
		}
	}
	if !slices.Contains(need["ticket_full_text"], "posts.show") {
		t.Error("ticket_full_text does not need posts.show")
	}
}

// Every capability a feature names is one the contract's /me lists: a
// misspelt one would keep the feature on the tools for good.
func TestEveryCapabilityAFeatureNamesIsRecorded(t *testing.T) {
	caps := contractCapabilities(t)
	for _, f := range All {
		for _, c := range f.Capabilities {
			if !slices.Contains(caps, c) {
				t.Errorf("%s names %s, which the contract's /me does not list", f.Name, c)
			}
		}
	}
}

// The capabilities of a server change nothing for a feature without them:
// the report with and without them is the same.
func TestCapabilitiesChangeNothingForTheOtherFeatures(t *testing.T) {
	tools, _ := contractTools(t)
	a := Detect(contractServer, tools, contractCapabilities(t))
	b := Detect(contractServer, tools, nil)
	for _, f := range All {
		if slices.Contains(ticketView, f.Name) || slices.Contains(ownWay, f.Name) {
			if len(f.Capabilities) == 0 {
				t.Errorf("%s names no capability", f.Name)
			}
			continue
		}
		if len(f.Capabilities) > 0 {
			t.Errorf("%s names capabilities %v and is in neither ticketView nor ownWay", f.Name, f.Capabilities)
		}
		if a.Enabled[f.Name] != b.Enabled[f.Name] || a.Via[f.Name] != b.Via[f.Name] || !slices.Equal(a.Missing[f.Name], b.Missing[f.Name]) {
			t.Errorf("%s differs: %v/%v/%v and %v/%v/%v", f.Name, a.Enabled[f.Name], a.Via[f.Name], a.Missing[f.Name], b.Enabled[f.Name], b.Via[f.Name], b.Missing[f.Name])
		}
	}
}

// commentFeature is the feature of a comment in plain text (K3a).
const commentFeature = "comment_plain"

// K3a: a comment takes REST when /me lists posts.plain, whatever the tools
// say; without it the tool, once its schema has format; without both there is
// none: escaping the text here would be a second copy of the server's
// converter.
func TestACommentTakesRESTOrTheToolWithItsFormat(t *testing.T) {
	tools, _ := contractTools(t)
	caps := contractCapabilities(t)
	noPlain := slices.DeleteFunc(slices.Clone(caps), func(c string) bool { return c == "posts.plain" })
	noTool := slices.DeleteFunc(slices.Clone(tools), func(tool transport.Tool) bool { return tool.Name == "post_comment" })
	for _, tc := range []struct {
		name  string
		tools []transport.Tool
		caps  []string
		on    bool
		via   Way
	}{
		{"posts.plain and the tool", tools, caps, true, REST},
		{"posts.plain, the tool gone", noTool, caps, true, REST},
		{"the tool, no posts.plain", tools, noPlain, true, MCP},
		{"neither", noTool, noPlain, false, MCP},
	} {
		report := Detect(contractServer, tc.tools, tc.caps)
		if report.Enabled[commentFeature] != tc.on || report.Via[commentFeature] != tc.via {
			t.Errorf("%s: on %v via %v (missing %v)", tc.name, report.Enabled[commentFeature], report.Via[commentFeature], report.Missing[commentFeature])
		}
	}
}

// organisationMeetingsFeature is how many meetings an organisation has (K7e).
const organisationMeetingsFeature = "organisation_meetings"

// K7e: how many meetings an organisation has is a feature of its own: a server
// before API 1.28 keeps the meetings of a project.
func TestTheMeetingsOfAnOrganisationTakeTheRESTWayAlone(t *testing.T) {
	const feature, capability = organisationMeetingsFeature, "organisation_meetings.list"
	tools, _ := contractTools(t)
	caps := contractCapabilities(t)
	if on := Detect(contractServer, tools, caps); !on.Enabled[feature] || on.Via[feature] != REST {
		t.Fatalf("on %v via %v, missing %v", on.Enabled[feature], on.Via[feature], on.Missing[feature])
	}
	report := Detect(contractServer, tools, slices.DeleteFunc(slices.Clone(caps), func(c string) bool { return c == capability }))
	if report.Enabled[feature] || !report.Enabled[meetingsFeature] || !slices.Equal(report.Missing[feature], []string{"capability " + capability}) {
		t.Fatalf("on %v, meetings %v, missing %v", report.Enabled[feature], report.Enabled[meetingsFeature], report.Missing[feature])
	}
}

// peopleFeature is the feature of the people of all organisations (P1),
// personFeature that of the card of one (P2).
const (
	peopleFeature = "people"
	personFeature = "person"
)

// P1: the people have the REST way alone; a server before API 1.19 keeps
// everything else.
func TestThePeopleTakeTheRESTWayAlone(t *testing.T) {
	tools, _ := contractTools(t)
	caps := contractCapabilities(t)
	if on := Detect(contractServer, tools, caps); !on.Enabled[peopleFeature] || on.Via[peopleFeature] != REST {
		t.Fatalf("on %v via %v, missing %v", on.Enabled[peopleFeature], on.Via[peopleFeature], on.Missing[peopleFeature])
	}
	report := Detect(contractServer, tools, slices.DeleteFunc(slices.Clone(caps), func(c string) bool { return c == "all_people.list" }))
	if report.Enabled[peopleFeature] || !report.Enabled["inbox"] || !slices.Equal(report.Missing[peopleFeature], []string{"capability all_people.list"}) {
		t.Fatalf("on %v, missing %v", report.Enabled[peopleFeature], report.Missing[peopleFeature])
	}
}

// P2: the card of a person has the REST way alone; without it the list stays.
func TestThePersonTakesTheRESTWayAlone(t *testing.T) {
	tools, _ := contractTools(t)
	caps := contractCapabilities(t)
	if on := Detect(contractServer, tools, caps); !on.Enabled[personFeature] || on.Via[personFeature] != REST {
		t.Fatalf("on %v via %v, missing %v", on.Enabled[personFeature], on.Via[personFeature], on.Missing[personFeature])
	}
	report := Detect(contractServer, tools, slices.DeleteFunc(slices.Clone(caps), func(c string) bool { return c == "all_people.show" }))
	if report.Enabled[personFeature] || !report.Enabled[peopleFeature] || !slices.Equal(report.Missing[personFeature], []string{"capability all_people.show"}) {
		t.Fatalf("on %v, people %v, missing %v", report.Enabled[personFeature], report.Enabled[peopleFeature], report.Missing[personFeature])
	}
}
