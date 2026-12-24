package ui

import (
	"slices"
	"testing"

	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/present"
	"github.com/lalabase/lalabase-cli/internal/queue"
	"github.com/lalabase/lalabase-cli/internal/transport"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
)

// meetingsEntry is the meetings entry of an organisation in the chooser.
func (h *harness) meetingsEntry(org string) present.Row { return chooserRow(h.m, org, sectionMeetings) }

// says fails unless the entry says what is asked: "none" (faint, 0), or
// nothing of the meetings it has.
func (h *harness) says(org, want string) {
	h.t.Helper()
	got := h.meetingsEntry(org)
	if text := got.Trailing.String(); (want == "none") != got.Quiet || (want == "none") != (text == "0") || want == "" && text != "" {
		h.t.Fatalf("%s: %q, faint %v, want %q", org, text, got.Quiet, want)
	}
}

// K7e: the meetings entry of an organisation without a meeting is faint, as its
// other entries are when nothing is there. One that has some says no number:
// the numbers of the chooser are what waits to be read.
func TestAnOrganisationWithoutMeetingsIsFaintInTheChooser(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t)
	h.start()
	if got := h.f.takeTotalReads(); !slices.Equal(got, []string{orgA, orgB}) {
		t.Fatalf("asked for %q", got)
	}
	h.says(orgA, "")
	h.says(orgB, "none")
	// Its other entries go by what waits there, not by the meetings.
	if row := chooserRow(h.m, orgB, sectionTickets); row.Trailing.String() != "" {
		t.Fatalf("the tickets entry says %q", row.Trailing.String())
	}
	// It still opens: a meeting may have come since.
	h.drive(h.chooseMeetings(orgB))
	if p := h.m.app.projects; p == nil || p.org != orgB || p.section != sectionMeetings {
		t.Fatalf("the entry did not open: %+v", p)
	}
}

// Without the capability the entry is as it was, and nothing is asked for.
func TestWithoutItsCapabilityNoMeetingIsCounted(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t)
	h.setToken(h.d.me.Token.ReadOnly, "organisation_meetings.list")
	h.start()
	if got := h.f.takeTotalReads(); len(got) != 0 {
		t.Fatalf("asked for %q", got)
	}
	h.says(orgA, "")
	h.says(orgB, "")
}

// The organisations are asked one after the other, as background work, so a
// row the cursor rests on gets its preview between two of them.
func TestTheOrganisationsAreAskedOneAfterTheOther(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t)
	h.start()
	h.f.takeTotalReads()
	h.m.focus = view.Navigation
	cmd := h.m.app.startMeetingTotals()
	if got := h.m.app.waitersFor(forMeetingTotal); got != 1 {
		t.Fatalf("%d reads out at once", got)
	}
	// The directory once more while one is out: no second chain, and every
	// organisation is asked again.
	if again := h.m.app.startMeetingTotals(); again != nil {
		t.Fatal("a second read beside the first")
	}
	h.drive(cmd)
	if got := h.f.takeTotalReads(); !slices.Equal(got, []string{orgA, orgA, orgB}) {
		t.Fatalf("asked for %q", got)
	}
}

// A long directory leaves the previews their budget: past the first ten the
// organisations are asked as the other background work is.
func TestALongDirectoryLeavesThePreviewsTheirBudget(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t)
	h.start()
	a := h.m.app
	a.directory = nil
	for n := range 12 {
		a.directory = append(a.directory, api.Ref{ID: idOf(500 + n)})
	}
	a.meetingPreviews = 0 // as if this directory had come at the start
	var got []queue.Priority
	a.startMeetingTotals()
	for len(a.waiters) > 0 {
		for id, w := range a.waiters {
			got = append(got, w.ticket.Priority)
			delete(a.waiters, id)
		}
		a.nextMeetingTotal()
	}
	want := append(slices.Repeat([]queue.Priority{queue.Preview}, 10), queue.Background, queue.Background)
	if !slices.Equal(got, want) {
		t.Fatalf("asked as %v", got)
	}
	// R asks again within the other background work's budget alone.
	got = nil
	a.startMeetingTotals()
	for len(a.waiters) > 0 {
		for id, w := range a.waiters {
			got = append(got, w.ticket.Priority)
			delete(a.waiters, id)
		}
		a.nextMeetingTotal()
	}
	if want := slices.Repeat([]queue.Priority{queue.Background}, 12); !slices.Equal(got, want) {
		t.Fatalf("asked again as %v", got)
	}
}

// R in the chooser asks again; an organisation that did not answer keeps what
// was known and holds up no other, one out of reach is unknown again.
func TestRInTheChooserCountsTheMeetingsAgain(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t)
	h.start()
	h.m.focus = view.Navigation
	h.f.setMeetingTotals(map[string]int{orgA: 0, orgB: 2})
	h.drive(h.press("R"))
	h.says(orgA, "none")
	h.says(orgB, "")

	h.f.mu.Lock()
	h.f.meetingTotals = func(org string) transport.Answer {
		if org == orgA {
			return failing(transport.Temporary, 503)
		}
		return defaultMeetingTotals(org)
	}
	h.f.mu.Unlock()
	h.drive(h.press("R"))
	h.says(orgA, "none")
	h.says(orgB, "none")

	h.f.setMeetingTotals(map[string]int{orgB: 0})
	h.drive(h.press("R"))
	h.says(orgA, "")
	h.says(orgB, "none")
}

// A list that shows a meeting says more than an older count: the entry of its
// organisation is not faint beside it.
func TestAMeetingInTheListEndsTheFaintEntry(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t)
	h.f.setMeetingTotals(map[string]int{orgA: 0, orgB: 0})
	h.start()
	h.says(orgA, "none")
	h.drive(h.chooseMeetings(orgA))
	h.drive(h.openProject(intern))
	h.says(orgA, "none")
	h.press("esc")
	h.drive(h.openProject(website))
	h.says(orgA, "")
}

// A project without meetings says nothing of its organisation: another of its
// projects may have some.
func TestAnEmptyProjectLeavesItsOrganisationsCount(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t)
	h.start()
	h.says(orgA, "")
	h.drive(h.chooseMeetings(orgA))
	h.drive(h.openProject(intern))
	if v := h.m.app.meetings; v == nil || v.total != 0 {
		t.Fatalf("the list of %s: %+v", intern, v)
	}
	h.says(orgA, "")
}

// An expired session knows of no meeting.
func TestAnExpiredSessionForgetsTheMeetingTotals(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t)
	h.start()
	h.f.mu.Lock()
	h.f.orgs = func() ([]api.Ref, transport.Answer) { return nil, failing(transport.Unauthenticated, 401) }
	h.f.mu.Unlock()
	h.m.focus = view.Navigation
	h.drive(h.press("R"))
	if a := h.m.app; !a.expired || len(a.meetingTotals) != 0 || len(a.meetingAsks) != 0 || a.meetingPreviews != 0 {
		t.Fatalf("expired %v, %v, %v, %d", a.expired, a.meetingTotals, a.meetingAsks, a.meetingPreviews)
	}
}
