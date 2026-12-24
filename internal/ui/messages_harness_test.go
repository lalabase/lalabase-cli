package ui

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/contract"
	"github.com/lalabase/lalabase-cli/internal/transport"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
)

// N1: the person's conversations in the harness. A has the four the contract
// records (three of them unread) and 26 older ones made from the first, so
// two pages; B two: one whose title, names and message try to reach the
// terminal, one of files alone with nobody but the person in it.

func (f *fakes) ConversationsRESTAnswer(ctx context.Context, q api.ConversationQuery) transport.Answer {
	f.mu.Lock()
	f.conversationQueries = append(f.conversationQueries, q)
	answer, held := f.conversations, f.gateConversations
	f.mu.Unlock()
	if !f.hold(ctx, held) {
		return transport.Answer{Class: transport.Canceled, Message: "canceled"}
	}
	return answer(q)
}

func (f *fakes) conversationReads() []api.ConversationQuery {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.conversationQueries)
}

func (f *fakes) setConversations(fn func(q api.ConversationQuery) transport.Answer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.conversations = fn
}

// The conversations of the recorded world, by what they are.
const (
	talkOffer    = "00000000-0000-4000-8000-000000000121" // a title, two unread
	talkAlone    = "00000000-0000-4000-8000-000000000122"
	talkUntitled = "00000000-0000-4000-8000-000000000123" // the last word the person's own
	talkRound    = "00000000-0000-4000-8000-000000000124" // an account that is gone
	talkHostile  = "00000000-0000-4000-8000-000000000901" // B's
	talkFiles    = "00000000-0000-4000-8000-000000000902" // B's
)

// What a conversation may hold to reach a terminal: a colour, a copy to the
// clipboard, a cleared screen and a right-to-left override.
const (
	hostileTalk  = "Plan \x1b[31mred\x1b[0m \u202eevil"
	hostileName  = "Mallory \x1b]52;c;cGF3bmVk\x07\u202eeve"
	override     = "\u202e"
	hostileWords = "first \x1b[2Jline\nsecond line"
)

// conversationRows are the conversations of an organisation, newest first.
func conversationRows(t *testing.T, org string) []api.ConversationRow {
	t.Helper()
	file, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	var recorded api.ConversationPage
	if err := json.Unmarshal(file.Contract.REST["GET /api/v1/conversations"]["ok"].Response.Body, &recorded); err != nil {
		t.Fatal(err)
	}
	rows := recorded.Data
	if org == orgB {
		title, name, words := hostileTalk, hostileName, hostileWords
		hostile, files := rows[0], rows[2]
		hostile.ID, hostile.Organisation, hostile.Title, hostile.LastPostAt, hostile.Unread = talkHostile, api.Ref{ID: orgB, Name: "Südwind AG"}, &title, "2026-01-03T09:00:00Z", 1
		hostile.People = []api.Ref{{ID: idOf(66), Name: name}, rows[0].People[1]}
		hostile.LastMessage = &api.LastMessage{Text: &words, Author: &hostile.People[0]}
		files.ID, files.Organisation, files.LastPostAt = talkFiles, hostile.Organisation, "2025-10-01T09:00:00Z"
		files.People = rows[1].People
		files.LastMessage = &api.LastMessage{Own: true, FilesCount: 2}
		return []api.ConversationRow{hostile, files}
	}
	for n := 5; n <= 30; n++ {
		r, title := rows[0], fmt.Sprintf("Conversation %d", n)
		r.ID, r.Title, r.Unread = idOf(720000+n), &title, 0
		r.LastPostAt = time.Date(2025, 12, 31-n, 9, 0, 0, 0, time.UTC).Format(time.RFC3339)
		rows = append(rows, r)
	}
	return rows
}

// answerConversations answers a page as the core does: a page past the end is
// the last one, the counts are those of the organisations asked about, one
// that is not the person's is not found.
func answerConversations(byOrg map[string][]api.ConversationRow) func(q api.ConversationQuery) transport.Answer {
	return func(q api.ConversationQuery) transport.Answer {
		orgs := []string{orgA, orgB}
		if q.OrganisationID != "" {
			orgs = []string{q.OrganisationID}
			if _, ok := byOrg[q.OrganisationID]; !ok {
				return restNotFound()
			}
		}
		var page api.ConversationPage
		page.Data, page.Meta.ByOrganisation = []api.ConversationRow{}, []api.ConversationCount{}
		for _, org := range orgs {
			rows, ok := byOrg[org]
			if !ok {
				continue
			}
			c := api.ConversationCount{Ref: api.Ref{ID: org, Name: "name of " + org}}
			for _, r := range rows {
				if r.Unread > 0 {
					c.Unread++
				}
			}
			page.Data = append(page.Data, rows...)
			page.Meta.ByOrganisation = append(page.Meta.ByOrganisation, c)
			page.Meta.Unread += c.Unread
		}
		slices.SortStableFunc(page.Data, func(a, b api.ConversationRow) int { return cmp.Compare(b.LastPostAt, a.LastPostAt) })
		page.Meta.Total, page.Meta.PerPage = len(page.Data), q.PerPage
		page.Meta.Page = min(max(1, q.Page), lastPage(page.Meta.Total, q.PerPage))
		from := (page.Meta.Page - 1) * q.PerPage
		page.Data = page.Data[from:min(len(page.Data), from+q.PerPage)]
		return objectAnswer(page)
	}
}

// shrinking answers A's conversations as a list that holds fewer at every
// read: the first sizes[0] of rows, then sizes[1], the last size from then on.
// The rows are made on the test's goroutine; the answer runs on the
// gateway's.
func shrinking(rows []api.ConversationRow, sizes ...int) func(q api.ConversationQuery) transport.Answer {
	var mu sync.Mutex
	return func(q api.ConversationQuery) transport.Answer {
		mu.Lock()
		n := sizes[0]
		if len(sizes) > 1 {
			sizes = sizes[1:]
		}
		mu.Unlock()
		return answerConversations(map[string][]api.ConversationRow{orgA: rows[:n]})(q)
	}
}

// newMessagesHarness is a session whose server has conversations and no read
// mark (newReadingHarness has it), so a test of reading counts reads alone.
func newMessagesHarness(t *testing.T) *harness {
	t.Helper()
	h := newRESTHarness(t)
	a, b := conversationRows(t, orgA), conversationRows(t, orgB)
	h.serveConversations(map[string][]api.ConversationRow{orgA: a, orgB: b})
	h.serveTalk(slices.Concat(a, b)...)
	h.setToken(h.d.me.Token.ReadOnly, "conversations.read")
	return h
}

// newFactsHarness is one whose server lists the conversations and reads none:
// the pane shows the facts of the selected row alone (N1).
func newFactsHarness(t *testing.T) *harness {
	t.Helper()
	h := newMessagesHarness(t)
	h.setToken(h.d.me.Token.ReadOnly, "conversations.show", "conversations.read")
	return h
}

func (h *harness) serveConversations(byOrg map[string][]api.ConversationRow) {
	h.t.Helper()
	h.f.setConversations(answerConversations(byOrg))
}

// chooseMessages highlights the messages entry of an organisation ("" for
// all) and opens it.
func (h *harness) chooseMessages(org string) tea.Cmd {
	h.t.Helper()
	h.m.focus = view.Navigation
	h.m.app.highlight, h.m.app.highlightSection = org, sectionMessages
	return h.press("enter")
}

// messageCountShown is the count at the messages entry of an organisation
// ("" for all), as countShown is the inbox's.
func messageCountShown(m Model, org string) string {
	return chooserRow(m, org, sectionMessages).Trailing.String()
}

// openMessages runs the start and opens the messages of an organisation.
func (h *harness) openMessages(org string) {
	h.t.Helper()
	h.start()
	h.drive(h.chooseMessages(org))
}
