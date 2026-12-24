package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/transport"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
)

// K7a: a project's meetings in the harness. Website has 30 (two pages),
// newest first, #2 without a duration and #3 by a creator who is gone;
// Intern none; Handbuch three, one with a title that tries to reach the
// terminal; Archiv the empty list of a reader without the meetings area.
// Another project is out of reach.

func (f *fakes) MeetingsRESTAnswer(ctx context.Context, q api.MeetingQuery) transport.Answer {
	f.mu.Lock()
	f.meetingQueries = append(f.meetingQueries, q)
	answer, held := f.meetings, f.gateMeetings
	f.mu.Unlock()
	if !f.hold(ctx, held) {
		return transport.Answer{Class: transport.Canceled, Message: "canceled"}
	}
	return answer(q)
}

func (f *fakes) OrganisationMeetingsRESTAnswer(_ context.Context, org string, _, _ int) transport.Answer {
	f.mu.Lock()
	f.totalReads = append(f.totalReads, org)
	answer := f.meetingTotals
	f.mu.Unlock()
	return answer(org)
}

// setMeetingTotals sets how many meetings the organisations have; one it does
// not name is not found.
func (f *fakes) setMeetingTotals(totals map[string]int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.meetingTotals = func(org string) transport.Answer {
		n, ok := totals[org]
		if !ok {
			return restNotFound()
		}
		return meetingTotal(n)
	}
}

// meetingTotal is the answer of an organisation with n meetings.
func meetingTotal(n int) transport.Answer {
	return objectAnswer(map[string]any{"data": []any{}, "meta": map[string]any{"page": 1, "per_page": 1, "total": n}})
}

// takeTotalReads are the organisations asked for how many meetings they have,
// since the last call.
func (f *fakes) takeTotalReads() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.totalReads
	f.totalReads = nil
	return out
}

// defaultMeetingTotals: A has those of its projects, B none.
func defaultMeetingTotals(org string) transport.Answer {
	if org == orgA {
		return meetingTotal(len(meetingRows(website)) + len(meetingRows(handbuch)))
	}
	return meetingTotal(0)
}

func (f *fakes) meetingReads() []api.MeetingQuery {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.meetingQueries)
}

func (f *fakes) setMeetings(fn func(q api.MeetingQuery) transport.Answer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.meetings = fn
}

// hostileTitle is a meeting title with a terminal sequence in it.
const hostileTitle = "Plan \x1b[31mred\x1b[0m \u202eevil"

// meetingID is the id of meeting n of a project.
func meetingID(project string, n int) string {
	return idOf(700000 + 1000*slices.Index([]string{website, intern, handbuch, archiv}, project) + n)
}

// meetingRows are a project's meetings, newest first: meeting n took
// place n days before the 31st of January 2026.
func meetingRows(project string) []api.MeetingRow {
	count := map[string]int{website: 30, handbuch: 3}[project]
	rows := make([]api.MeetingRow, 0, count)
	for n := 1; n <= count; n++ {
		r := api.MeetingRow{
			ID: meetingID(project, n), ProjectID: project, Title: fmt.Sprintf("Meeting %d", n),
			OccurredAt: time.Date(2026, 1, 31-n, 9, 0, 0, 0, time.UTC).Format(time.RFC3339),
		}
		minutes, name := 30+n, "Anna Albers"
		r.DurationMinutes, r.Creator.ID, r.Creator.Name = &minutes, idOf(11), &name
		switch n {
		case 2:
			r.DurationMinutes = nil
		case 3:
			r.Creator.Name = nil
		}
		if project == handbuch && n == 1 {
			r.Title = hostileTitle
		}
		rows = append(rows, r)
	}
	return rows
}

// defaultMeetings answers a page of a project's meetings, with its search
// on the titles; a project the harness does not know is out of reach.
func defaultMeetings(q api.MeetingQuery) transport.Answer {
	if !slices.Contains([]string{website, intern, handbuch, archiv}, q.ProjectID) {
		return restNotFound()
	}
	rows := meetingRows(q.ProjectID)
	if q.Q != "" {
		rows = slices.DeleteFunc(rows, func(r api.MeetingRow) bool {
			return !strings.Contains(strings.ToLower(r.Title), strings.ToLower(q.Q))
		})
	}
	page, per := max(1, q.Page), q.PerPage
	if per == 0 {
		per = 10
	}
	from := min(len(rows), (page-1)*per)
	return objectAnswer(map[string]any{
		"data": rows[from:min(len(rows), from+per)],
		"meta": map[string]any{"page": page, "per_page": per, "total": len(rows)},
	})
}

// chooseMeetings highlights the meetings entry of an organisation and
// opens it: the projects list.
func (h *harness) chooseMeetings(org string) tea.Cmd {
	h.t.Helper()
	h.m.focus = view.Navigation
	h.m.app.highlight, h.m.app.highlightSection = org, sectionMeetings
	return h.press("enter")
}

// openMeetings runs the start of a session whose server lists the
// meetings and opens the meetings of a project of A.
func (h *harness) openMeetings(project string) {
	h.t.Helper()
	h.start()
	h.drive(h.chooseMeetings(orgA))
	h.drive(h.openProject(project))
}

// meetingLines are the rows of the meetings list as text: primary,
// trailing and secondary, one line each.
func (h *harness) meetingLines() []string {
	var out []string
	for _, r := range h.m.listColumn().Rows {
		out = append(out, r.Primary.String()+" | "+r.Trailing.String()+" | "+r.Secondary.String())
	}
	return out
}

// K7b: one meeting, whole. Website #1 has all three sections, #2 notes
// alone, #3 nothing written but blanks; Handbuch #2 a transcript that tries to reach
// the terminal; Handbuch #3 is out of reach, though it is listed.

func (f *fakes) MeetingRESTAnswer(ctx context.Context, id string) transport.Answer {
	f.mu.Lock()
	f.meetingIDs = append(f.meetingIDs, id)
	answer, held := f.meeting, f.gateMeeting
	f.mu.Unlock()
	if !f.hold(ctx, held) {
		return transport.Answer{Class: transport.Canceled, Message: "canceled"}
	}
	return answer(id)
}

func (f *fakes) meetingShows() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.meetingIDs)
}

func (f *fakes) setMeeting(fn func(id string) transport.Answer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.meeting = fn
}

// hostileTranscript is a transcript with terminal sequences in it.
const hostileTranscript = "Anna: \x1b]52;c;cGF3bmVk\x07copied \x1b[2Jcleared \u202egone"

// fullMeeting is a listed meeting, whole, with the texts given ("" for
// none).
func fullMeeting(r api.MeetingRow, summary, notes, transcript string) map[string]any {
	opt := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	return map[string]any{"data": map[string]any{
		"id": r.ID, "project_id": r.ProjectID, "title": r.Title, "occurred_at": r.OccurredAt,
		"duration_minutes": r.DurationMinutes, "creator": map[string]any{"id": r.Creator.ID, "name": r.Creator.Name},
		"participants":      []map[string]any{{"display_name": "Anna Albers"}, {"display_name": nil}},
		"generated_summary": summary, "notes": opt(notes), "transcript": opt(transcript),
		"updated_at": r.OccurredAt, "path": "/org/x/projects/" + r.ProjectID + "/meetings/" + r.ID,
	}}
}

// defaultMeeting answers a listed meeting whole; any other is out of reach.
func defaultMeeting(id string) transport.Answer {
	for _, project := range []string{website, handbuch} {
		for n, r := range meetingRows(project) {
			if r.ID != id {
				continue
			}
			switch {
			case project == handbuch && n+1 == 3:
				return restNotFound()
			case project == handbuch && n+1 == 2:
				return objectAnswer(fullMeeting(r, "", "", hostileTranscript))
			case n+1 == 1 && project == website:
				return objectAnswer(fullMeeting(r, "**Ergebnis:** Start im März.", "Termin im März halten.", "Anna: Wir starten im März.\nErika: Gut."))
			case n+1 == 2:
				return objectAnswer(fullMeeting(r, "", "Nur Notizen.", ""))
			case n+1 == 3:
				// A summary of blanks is nothing written.
				return objectAnswer(fullMeeting(r, " \n\t ", "", ""))
			default:
				return objectAnswer(fullMeeting(r, "Summary of "+r.Title, "", "Anna: "+r.Title))
			}
		}
	}
	return restNotFound()
}
