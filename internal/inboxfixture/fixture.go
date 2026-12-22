// Package inboxfixture is a loopback stand-in for a Lalabase server, for the
// automated and the manual runs of the interface: the start, the inbox and
// (C1c) the projects and tickets, a project's meetings (K7a) and the person's
// conversations (N1, N2). One handler serves both: a PTY test
// mounts it on a test server, the tool tools/inbox-fixture listens on
// 127.0.0.1 for a person at a terminal.
//
// Its answers are derived from the contract copy (the recorded initialize,
// tools/list, /me, projects, a recorded notification, ticket row and ticket
// as the templates of every row), so a client that works against it works
// against the shapes the server really sends. It accepts one synthetic
// token, binds to the loopback address only, reads no profile and no
// environment, and offers nothing but the reads of C1 and the writes of
// C1f, C2 and K6, mark_notification_read (marks.go), update_ticket and
// post_comment (writes.go), a booking of time over REST (bookings.go): the
// other tools are refused, as a scenario to see them refused.
//
// The shipped lalabase does not import it (a source guard holds that).
package inboxfixture

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Token is the one credential the fixture accepts. Synthetic: it opens
// nothing anywhere else.
const Token = "lalabase-inbox-fixture-only" //nolint:gosec // synthetic: it opens nothing anywhere

// Scenario is what the fixture does with the second page of organisation
// A's inbox and of Website's tickets (and, for 401, with ticket #2 and
// every write; for a temporary failure, with page 2 of the comments of
// ticket #6; for vanished, with the newest comment of ticket #6; for 429,
// with the first attempt of every write), and what it does with
// mark_notification_read (C1f, marks.go).
type Scenario string

const (
	// Normal: everything succeeds.
	Normal Scenario = "normal"
	// Older: a 0.7.0 server, before S1: list_notifications without
	// organisation_id, get_ticket without the paging arguments, no
	// update_ticket, post_comment without format.
	Older Scenario = "older"
	// S1Only: a 0.9.0 server, S1 included: no update_ticket, post_comment
	// without format.
	S1Only Scenario = "s1-only"
	// S2Only: a 0.10.0 server, S2 included: post_comment without format.
	S2Only Scenario = "s2-only"
	// Temporary: the first two attempts at page 2 fail with 503.
	Temporary Scenario = "temporary"
	// RateLimited: the first attempt at page 2 is a 429 with a short window.
	RateLimited Scenario = "429"
	// Unauthorized: page 2 answers 401, and so does a read of ticket #2.
	Unauthorized Scenario = "401"
	// Vanished: the newest comment of ticket #6 is still on its page, but
	// read whole (post_id) it is "not found", as for a comment that was
	// made private meanwhile (C1d).
	Vanished Scenario = "vanished"
	// ReadOnly: /me says the token is read-only, and a write is refused as
	// such (C1f).
	ReadOnly Scenario = "read-only"
	// UnknownWrite: /me does not say whether the token may write (a server
	// before MCP 0.7.0).
	UnknownWrite Scenario = "unknown-write"
	// NoMarkRead: tools/list has no mark_notification_read.
	NoMarkRead Scenario = "no-mark-read"
	// Refusals: marking A's row #2 is refused as archived, #3 is not found
	// (deleted meanwhile), #4 is not allowed; on Website's tickets, #2
	// refuses a status and an assignment (value_not_allowed), a title
	// (validation_failed) and a comment (forbidden), #3 a status
	// (no_status_field), #4 every write (forbidden), a booking included,
	// #5 every write as vanished, #7 an assignment (user_not_assignable);
	// every other write succeeds.
	Refusals Scenario = "refusals"
	// Lost: every write is carried out and its answer is lost (the
	// connection closes after the request was read).
	Lost Scenario = "lost"
	// Slow: every write is carried out at once and answered after a pause.
	Slow Scenario = "slow"
	// SlowReads: every inbox read with an organisation filter and every
	// ticket read is answered after a pause (C1e: what the disk cache shows
	// meanwhile); the start and the writes are as in Normal.
	SlowReads Scenario = "slow-reads"
	// Statuses gives Website's tickets several statuses for the grouped
	// list (C11): #1 in progress, #2 resolved, #3 closed, #4 none, the 26
	// others new, more than a page.
	Statuses Scenario = "statuses"
)

// scenarioVersions are the versions the scenarios of older servers name
// in initialize, so the client shows them as older than the tested one,
// as it shows the real thing. Every other scenario names the contract
// copy's.
var scenarioVersions = map[Scenario]string{Older: "0.7.0", S1Only: "0.9.0", S2Only: "0.10.0"}

// Scenarios lists them, for a tool's usage line.
func Scenarios() []Scenario {
	return []Scenario{Normal, Older, S1Only, S2Only, Temporary, RateLimited, Unauthorized, Vanished, ReadOnly, UnknownWrite, NoMarkRead, Refusals, Lost, Slow, SlowReads, Statuses}
}

// ResetAttempts forgets how often each place was tried, so a scenario that
// acts attempt by attempt (Temporary, RateLimited) acts again: a second
// run of the client against the same fixture (C1e).
func (f *Fixture) ResetAttempts() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts = map[string]int{}
}

// The two organisations: A as the contract records it, B synthetic.
const (
	OrgA = "00000000-0000-4000-8000-000000000001"
	OrgB = "00000000-0000-4000-8000-000000000002"
	// RowsA and RowsB are the unread rows of each: two pages for A.
	RowsA = 30
	RowsB = 3
	// RowConversation is A's row about its first conversation (N5).
	RowConversation = 8
)

// Request is one request the fixture saw, for a test's assertions. The
// token never appears in it.
type Request struct {
	Method string
	Path   string
	RPC    string // the JSON-RPC method, for /api/mcp
	Tool   string // the tool of a tools/call
	// Route is the capability of a REST read of the ticket view (K1):
	// tickets.list, tickets.show, tickets.by_number, posts.show; of the
	// meetings, meetings.list, meetings.show and organisation_meetings.list; of
	// the people, all_people.list; of the conversations,
	// conversations.list, conversations.show and conversations.posts; or of a
	// booking (K6), time_sessions.book.
	Route string
	// Args are the tool's arguments, or a REST read's path ids and query
	// under the tools' names, numbers as numbers; for a booking the ticket
	// and what was sent of it, an empty note left out.
	Args   map[string]any
	Status int
}

// Fixture is the handler.
type Fixture struct {
	scenario   Scenario
	initialize json.RawMessage
	tools      []json.RawMessage
	me         json.RawMessage
	orgs       []map[string]any
	rows       map[string][]map[string]any
	// C1c: the recorded projects of A, the ticket row and the ticket the
	// synthetic ones are made from (tickets.go).
	projectList []map[string]any
	ticketRow   map[string]any
	ticketTmpl  map[string]any
	// filePost is the recorded comment with a file (C12).
	filePost map[string]any
	// conversations are the person's, the newest first (N1).
	conversations []map[string]any
	// talks are the same conversations opened, by id (N2).
	talks map[string]*talk

	// dropped names what a scenario took out of tools/list: a tool by its
	// name, an argument as "tool:argument". A dropped tool is unknown to
	// the server, a dropped argument is ignored by it.
	dropped map[string]bool
	// K1 (rest.go): whether /me lists R1's capabilities, and the
	// permissions a REST ticket carries beside its data (the recorded ones).
	r1          bool
	permissions json.RawMessage
	// C2a (writes.go): the people the fixture knows, by id, and the id of
	// the person /me names.
	people map[string]string
	meID   string

	mu       sync.Mutex
	log      []Request
	attempts map[string]int
	// C1f (marks.go), C2a (writes.go): the changes carried out, the keys
	// seen, the result each key answered first with the arguments it was
	// used with, the changes on the tickets and the comments added, the
	// number of the last comment. K6 (bookings.go): the minutes booked per
	// ticket, the number of the last booking, the rows a booking and a
	// comment over REST answer with, as recorded.
	mutations []Mutation
	keys      []string
	results   map[string]storedResult
	edits     map[string]*ticketEdit
	nextPost  int
	booked    map[string]int
	nextBook  int
	bookRow   map[string]any
	postRow   map[string]any
}

// contractFile is the part of the contract copy the fixture reads. It is
// parsed here: internal/contract stays a package only tests import.
type contractFile struct {
	Contract struct {
		MCP struct {
			Initialize struct {
				Response struct {
					Body json.RawMessage `json:"body"`
				} `json:"response"`
			} `json:"initialize"`
			ToolsList struct {
				Response struct {
					Body json.RawMessage `json:"body"`
				} `json:"response"`
			} `json:"tools_list"`
			Calls map[string]map[string]struct {
				Response struct {
					Body json.RawMessage `json:"body"`
				} `json:"response"`
			} `json:"calls"`
		} `json:"mcp"`
		REST map[string]map[string]struct {
			Response struct {
				Status int             `json:"status"`
				Body   json.RawMessage `json:"body"`
			} `json:"response"`
		} `json:"rest"`
	} `json:"contract"`
}

// New builds the fixture of a scenario from the contract copy's bytes.
func New(scenario Scenario, contractJSON []byte, opts ...Option) (*Fixture, error) {
	if !slices.Contains(Scenarios(), scenario) {
		return nil, fmt.Errorf("inbox fixture: unknown scenario %q", string(scenario))
	}
	var file contractFile
	if err := json.Unmarshal(contractJSON, &file); err != nil {
		return nil, fmt.Errorf("inbox fixture: the contract copy does not read: %w", err)
	}
	f := &Fixture{scenario: scenario, attempts: map[string]int{}, rows: map[string][]map[string]any{}, results: map[string]storedResult{}, dropped: map[string]bool{}, edits: map[string]*ticketEdit{}, booked: map[string]int{}}
	var initialize struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(file.Contract.MCP.Initialize.Response.Body, &initialize); err != nil || len(initialize.Result) == 0 {
		return nil, errors.New("inbox fixture: the contract copy records no initialize")
	}
	f.initialize = initialize.Result
	if version, ok := scenarioVersions[scenario]; ok {
		named, err := withServerVersion(f.initialize, version)
		if err != nil {
			return nil, err
		}
		f.initialize = named
	}
	var tools struct {
		Result struct {
			Tools []json.RawMessage `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(file.Contract.MCP.ToolsList.Response.Body, &tools); err != nil || len(tools.Result.Tools) == 0 {
		return nil, errors.New("inbox fixture: the contract copy records no tools/list")
	}
	f.tools = tools.Result.Tools
	if scenario == Older {
		if err := f.dropArgument("list_notifications", "organisation_id"); err != nil {
			return nil, err
		}
		for _, arg := range []string{"posts_page", "posts_per_page", "posts_order", "attachments_page", "full_text", "post_id"} {
			if err := f.dropArgument("get_ticket", arg); err != nil {
				return nil, err
			}
		}
	}
	// What a server before S2 and before S2b lacks (C2a).
	if scenario == Older || scenario == S1Only {
		if err := f.dropTool("update_ticket"); err != nil {
			return nil, err
		}
	}
	if scenario == Older || scenario == S1Only || scenario == S2Only {
		if err := f.dropArgument("post_comment", "format"); err != nil {
			return nil, err
		}
		// A server before S6 (0.12.0) has no booked time either.
		if err := f.dropTool("summarize_time_sessions"); err != nil {
			return nil, err
		}
	}
	if scenario == NoMarkRead {
		if err := f.dropTool("mark_notification_read"); err != nil {
			return nil, err
		}
	}
	meCase := "ok"
	if scenario == ReadOnly {
		meCase = "ok_read_only"
	}
	me, ok := file.Contract.REST["GET /api/v1/me"][meCase]
	if !ok || len(me.Response.Body) == 0 {
		return nil, errors.New("inbox fixture: the contract copy records no /me " + meCase)
	}
	f.me = me.Response.Body
	if scenario == UnknownWrite {
		unknown, err := withoutReadOnly(f.me)
		if err != nil {
			return nil, err
		}
		f.me = unknown
	}
	// K1: the contract's /me lists R1's capabilities; a server before R0
	// lists none.
	f.r1 = true
	if scenario == Older || scenario == S1Only || scenario == S2Only {
		before, err := withoutCapabilities(f.me)
		if err != nil {
			return nil, err
		}
		f.me, f.r1 = before, false
	}
	var show struct {
		Permissions json.RawMessage `json:"permissions"`
	}
	if err := json.Unmarshal(file.Contract.REST["ticket_view"]["show"].Response.Body, &show); err != nil || len(show.Permissions) == 0 {
		return nil, errors.New("inbox fixture: the contract copy records no REST ticket")
	}
	f.permissions = show.Permissions
	var orgs struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(file.Contract.REST["GET /api/v1/organisations"]["ok"].Response.Body, &orgs); err != nil || len(orgs.Data) == 0 {
		return nil, errors.New("inbox fixture: the contract copy records no organisations")
	}
	a := orgs.Data[0]
	if a["id"] != OrgA {
		return nil, fmt.Errorf("inbox fixture: the recorded organisation is %v, not %s", a["id"], OrgA)
	}
	b := map[string]any{}
	for k, v := range a {
		b[k] = v
	}
	b["id"], b["name"], b["subdomain"] = OrgB, "Südwind AG", "suedwind"
	f.orgs = []map[string]any{a, b}
	template, err := recordedRow(file, "list_notifications")
	if err != nil {
		return nil, err
	}
	aboutTalk, err := recordedRow(file, "conversation_notifications")
	if err != nil {
		return nil, err
	}
	// A's rows name the tickets of Website-Relaunch (tickets.go), so the
	// ticket a notification names can be opened (C1f); B has no projects,
	// its rows name tickets the fixture does not have.
	f.rows[OrgA] = synthesise(template, a, 1, RowsA, websiteTicket)
	aboutConversation(f.rows[OrgA][RowConversation-1], aboutTalk)
	f.rows[OrgB] = synthesise(template, b, 101, RowsB, func(number int) (string, string) {
		return fmt.Sprintf("00000000-0000-4000-8000-%012d", 200000+number), fmt.Sprintf("Ticket %d of %s", number, b["name"])
	})
	if f.projectList, f.ticketRow, f.ticketTmpl, err = recordedTickets(file); err != nil {
		return nil, err
	}
	if f.filePost, err = recordedFilePost(file); err != nil {
		return nil, err
	}
	recorded, err := recordedConversations(file)
	if err != nil {
		return nil, err
	}
	f.conversations = conversationRows(recorded)
	if f.talks, err = conversationTalks(file, f.conversations); err != nil {
		return nil, err
	}
	if f.people, f.meID, err = recordedPeople(f.me, f.ticketRow, f.ticketTmpl); err != nil {
		return nil, err
	}
	if f.postRow, err = recordedAnswer(file, "POST /api/v1/tickets/:ticket_id/posts", "plain"); err != nil {
		return nil, err
	}
	if f.bookRow, err = recordedAnswer(file, "POST /api/v1/tickets/:ticket_id/time_sessions", "ok_minutes_text"); err != nil {
		return nil, err
	}
	for _, opt := range opts {
		if err := opt(f); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// websiteTicket is the ticket of Website-Relaunch with the number, by its
// id and title there.
func websiteTicket(number int) (string, string) {
	title := map[int]string{1: "Login bricht ab", 2: "Export als CSV"}[number]
	if title == "" {
		title = fmt.Sprintf("Ticket %d", number)
	}
	return TicketID(ProjectWebsite, number), title
}

// recordedRow is the first notification the contract records in a group: the
// one of a ticket is the template of every synthetic row.
func recordedRow(file contractFile, group string) (map[string]any, error) {
	ex, ok := file.Contract.MCP.Calls[group]["ok"]
	if !ok {
		return nil, errors.New("inbox fixture: the contract copy records no " + group)
	}
	var body struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(ex.Response.Body, &body); err != nil || len(body.Result.Content) == 0 {
		return nil, errors.New("inbox fixture: the recorded " + group + " has no text")
	}
	var page struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(body.Result.Content[0].Text), &page); err != nil || len(page.Data) == 0 {
		return nil, errors.New("inbox fixture: the recorded " + group + " has no row")
	}
	return page.Data[0], nil
}

// synthesise makes n rows for org from the template, numbered from first,
// each naming the ticket ticketOf gives for its number. Deterministic
// variations cover what the interface must fall back on: a row without a
// project, one without a ticket, one without an actor, a deleted actor
// (name null), a ticket without a title. Times are fixed, in UTC.
func synthesise(template, org map[string]any, first, n int, ticketOf func(number int) (id, title string)) []map[string]any {
	var rows []map[string]any
	for i := range n {
		row := map[string]any{}
		for k, v := range template {
			row[k] = v
		}
		number := first + i
		id := fmt.Sprintf("00000000-0000-4000-8000-%012d", 100000+number)
		ticketID, title := ticketOf(number)
		actorName := "Ben Berger"
		row["id"] = id
		row["read"], row["read_at"], row["state"] = false, nil, "queued"
		row["organisation"] = map[string]any{"id": org["id"], "name": org["name"]}
		row["project"] = map[string]any{"id": ProjectWebsite, "name": "Website"}
		row["ticket"] = map[string]any{"id": ticketID, "number": number, "title": title, "project_id": ProjectWebsite}
		row["actor"] = map[string]any{"id": "00000000-0000-4000-8000-000000000012", "name": actorName}
		row["message"] = fmt.Sprintf("Benachrichtigung: %s hat eine Aktion zu #%d %s durchgeführt", actorName, number, title)
		stamp := fmt.Sprintf("2026-01-05T%02d:%02d:00Z", 9+i/60, i%60)
		row["first_event_at"], row["last_event_at"], row["created_at"] = stamp, stamp, stamp
		switch {
		case i%4 == 3:
			row["project"] = nil
		case i%5 == 4:
			row["ticket"] = nil
		case i%7 == 6:
			row["actor"] = nil
		}
		if i == 1 {
			row["actor"] = map[string]any{"id": "00000000-0000-4000-8000-000000000099", "name": nil}
		}
		if i == 2 {
			row["ticket"].(map[string]any)["title"] = ""
		}
		rows = append(rows, row)
	}
	return rows
}

// aboutConversation makes row the recorded one about a conversation, with the id
// and the time it has here.
func aboutConversation(row, recorded map[string]any) {
	for k, v := range recorded {
		if k != "id" && !strings.HasSuffix(k, "_at") {
			row[k] = v
		}
	}
}

// withServerVersion is the recorded initialize with another server
// version.
func withServerVersion(result json.RawMessage, version string) (json.RawMessage, error) {
	var body map[string]any
	if err := json.Unmarshal(result, &body); err != nil {
		return nil, err
	}
	info, _ := body["serverInfo"].(map[string]any)
	if info == nil {
		return nil, errors.New("inbox fixture: the recorded initialize names no server")
	}
	info["version"] = version
	return json.Marshal(body)
}

// dropArgument removes an argument from a tool's input schema.
func (f *Fixture) dropArgument(tool, arg string) error {
	for i, raw := range f.tools {
		var t map[string]any
		if err := json.Unmarshal(raw, &t); err != nil {
			return err
		}
		if t["name"] != tool {
			continue
		}
		schema, _ := t["inputSchema"].(map[string]any)
		props, _ := schema["properties"].(map[string]any)
		delete(props, arg)
		out, err := json.Marshal(t)
		if err != nil {
			return err
		}
		f.tools[i] = out
		f.dropped[tool+":"+arg] = true
		return nil
	}
	return fmt.Errorf("inbox fixture: no tool %s in the contract copy", tool)
}

// Requests is what the fixture saw so far.
func (f *Fixture) Requests() []Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.log)
}

func (f *Fixture) record(r Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, r)
}

// Listen opens the loopback address alone, on a numeric port (0 for one
// the system picks).
func Listen(port int) (net.Listener, error) {
	if port < 0 || port > 65535 {
		return nil, fmt.Errorf("inbox fixture: port %d is not a port", port)
	}
	var lc net.ListenConfig
	return lc.Listen(context.Background(), "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

func (f *Fixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	req := Request{Method: r.Method, Path: r.URL.Path}
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("Authorization") != "Bearer "+Token {
		req.Status = http.StatusUnauthorized
		f.record(req)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/me":
		req.Status = http.StatusOK
		f.record(req)
		_, _ = w.Write(f.me)
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/organisations":
		req.Status = http.StatusOK
		f.record(req)
		out, _ := json.Marshal(map[string]any{"data": f.orgs})
		_, _ = w.Write(out)
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects":
		f.projects(w, r, req)
	case r.Method == http.MethodGet && (strings.HasPrefix(r.URL.Path, "/api/v1/organisations/") || strings.HasPrefix(r.URL.Path, "/api/v1/projects/") || strings.HasPrefix(r.URL.Path, "/api/v1/tickets/") || strings.HasPrefix(r.URL.Path, "/api/v1/meetings/") || strings.HasPrefix(r.URL.Path+"/", "/api/v1/conversations/") || strings.HasPrefix(r.URL.Path+"/", "/api/v1/people/")):
		f.rest(w, r, req)
	case r.Method == http.MethodPost && r.URL.Path == "/api/mcp":
		f.rpc(w, r, req)
	case r.Method == http.MethodPost && ticketWrite(r.URL.Path, "posts") != "":
		f.createComment(w, r, req)
	case r.Method == http.MethodPost && recordWrite(r.URL.Path, "conversations", "read") != "":
		f.markConversation(w, r, req)
	case r.Method == http.MethodPost && recordWrite(r.URL.Path, "conversations", "posts") != "":
		f.replyInConversation(w, r, req)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/v1/tickets/"):
		f.bookTime(w, r, req)
	default:
		// Everything else: not here.
		req.Status = http.StatusNotFound
		f.record(req)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not_found"}`))
	}
}

// maxBody bounds a request body.
const maxBody = 1 << 20

func (f *Fixture) rpc(w http.ResponseWriter, r *http.Request, req Request) {
	var call struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		} `json:"params"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&call); err != nil {
		req.Status = http.StatusBadRequest
		f.record(req)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad_request"}`))
		return
	}
	req.RPC, req.Tool, req.Args = call.Method, call.Params.Name, call.Params.Arguments
	reply := func(status int, result any, rpcError any) {
		req.Status = status
		f.record(req)
		msg := map[string]any{"jsonrpc": "2.0", "id": call.ID}
		if rpcError != nil {
			msg["error"] = rpcError
		} else {
			msg["result"] = result
		}
		out, _ := json.Marshal(msg)
		w.WriteHeader(status)
		_, _ = w.Write(out)
	}
	switch call.Method {
	case "initialize":
		reply(http.StatusOK, f.initialize, nil)
	case "tools/list":
		reply(http.StatusOK, map[string]any{"tools": f.tools}, nil)
	case "tools/call":
		if f.scenario == SlowReads && slowRead(call.Params.Name, call.Params.Arguments) {
			select {
			case <-time.After(slowAnswer):
			case <-r.Context().Done():
				req.Status = 0
				f.record(req)
				return
			}
		}
		if f.dropped[call.Params.Name] {
			// A tool the server does not list: the SDK answers an invalid
			// params error before any tool runs.
			reply(http.StatusOK, nil, map[string]any{"code": -32602, "message": "Unknown tool: " + call.Params.Name})
			return
		}
		switch call.Params.Name {
		case "list_notifications":
			f.notifications(w, call.Params.Arguments, reply, req)
		case "list_tickets":
			f.tickets(w, call.Params.Arguments, reply, req)
		case "get_ticket":
			f.ticket(w, call.Params.Arguments, reply, req)
		case "mark_notification_read":
			f.markRead(w, r, call.Params.Arguments, reply, req)
		case "update_ticket":
			f.updateTicket(w, r, call.Params.Arguments, reply, req)
		case "post_comment":
			f.postComment(w, r, call.Params.Arguments, reply, req)
		case "summarize_time_sessions":
			f.bookedTime(call.Params.Arguments, reply)
		default:
			reply(http.StatusOK, toolError("refused", "not available in the inbox fixture: "+call.Params.Name), nil)
		}
	default:
		reply(http.StatusOK, nil, map[string]any{"code": -32601, "message": "method not found"})
	}
}

// slowRead: the reads SlowReads holds: an inbox page of one organisation
// and a ticket. The global page of the start is not one of them.
func slowRead(tool string, args map[string]any) bool {
	switch tool {
	case "list_notifications":
		org, _ := args["organisation_id"].(string)
		return org != ""
	case "get_ticket":
		return true
	}
	return false
}

// toolError is a tool answer with the machine field, as the server sends it.
func toolError(code, text string) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": true,
		"_meta":   map[string]any{"lalabase/code": code},
	}
}

func toolObject(payload any) map[string]any {
	text, _ := json.Marshal(payload)
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": string(text)}},
		"isError": false,
		"_meta":   map[string]any{"lalabase/kind": "ok"},
	}
}

func (f *Fixture) notifications(w http.ResponseWriter, args map[string]any, reply func(int, any, any), req Request) {
	status, _ := args["status"].(string)
	if status != "" && status != "unread" {
		reply(http.StatusOK, toolError("invalid_input", "the inbox fixture serves unread rows only"), nil)
		return
	}
	if _, ok := args["project_id"]; ok {
		reply(http.StatusOK, toolError("refused", "the inbox fixture has no projects"), nil)
		return
	}
	org, _ := args["organisation_id"].(string)
	if org != "" && f.scenario == Older {
		reply(http.StatusOK, toolError("invalid_input", "unknown argument organisation_id"), nil)
		return
	}
	page, perPage := intArg(args, "page", 1), intArg(args, "per_page", 25)
	if page < 1 || perPage < 1 || perPage > 100 {
		reply(http.StatusOK, toolError("invalid_input", "page or per_page out of range"), nil)
		return
	}
	// The unread rows as they are now: a marked row has left them and the
	// counts (C1f).
	var rows []map[string]any
	counts := map[string]int{}
	f.mu.Lock()
	switch org {
	case "":
		a, b := f.unread(OrgA), f.unread(OrgB)
		rows = append(append(rows, a...), b...)
		counts[OrgA], counts[OrgB] = len(a), len(b)
	case OrgA, OrgB:
		rows = f.unread(org)
		counts[org] = len(rows)
	default:
		f.mu.Unlock()
		reply(http.StatusOK, toolError("not_found", "Organisation not found or not accessible."), nil)
		return
	}
	f.mu.Unlock()
	// The scenario acts on A's page 2, attempt by attempt.
	if org == OrgA && page == 2 && f.scenarioOn(w, "A2", req) {
		return
	}
	from := (page - 1) * perPage
	var data []map[string]any
	if from < len(rows) {
		data = rows[from:min(len(rows), from+perPage)]
	}
	if data == nil {
		data = []map[string]any{}
	}
	var by []map[string]any
	for _, id := range slices.Sorted(mapKeys(counts)) {
		name := "Nordlicht GmbH"
		if id == OrgB {
			name = "Südwind AG"
		}
		by = append(by, map[string]any{"id": id, "name": name, "unread": counts[id]})
	}
	total := 0
	for _, n := range counts {
		total += n
	}
	reply(http.StatusOK, toolObject(map[string]any{
		"data": data,
		"meta": map[string]any{"page": page, "per_page": perPage, "total": total, "unread_total": total, "since": nil, "by_organisation": by},
	}), nil)
}

func mapKeys(m map[string]int) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// intArg reads a JSON number argument.
func intArg(args map[string]any, name string, fallback int) int {
	v, ok := args[name]
	if !ok {
		return fallback
	}
	n, ok := v.(float64)
	if !ok || n != float64(int(n)) {
		return -1
	}
	return int(n)
}

// Describe is one line for a tool's output: the scenario and the address.
func Describe(scenario Scenario, addr net.Addr) string {
	return "inbox fixture: scenario " + string(scenario) + " at http://" + strings.TrimPrefix(addr.String(), "tcp/")
}
