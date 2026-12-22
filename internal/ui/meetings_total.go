package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/cache"
	"github.com/gboyke/lalabase-cli/internal/gateway"
	"github.com/gboyke/lalabase-cli/internal/queue"
)

// How many meetings an organisation has (K7e), for its entry of the chooser:
// one without any is faint, as an entry without an unread row is. The number
// itself is not shown: the numbers there are what waits to be read.
//
// The server says it per organisation, so the client asks one after the other,
// as background work: a person with many organisations sends no burst at the
// start, and the row the cursor rests on gets its preview between two of them.
// Past meetingTotalsAtOnce the rest takes the other background work's budget,
// so a long directory leaves the previews theirs. They are asked when the directory and the capabilities are there, whichever
// comes last, and again with every read of the directory (R in the chooser).

// meetingTotalsAtOnce is a third of the previews' budget (queue.PreviewBudget).
const meetingTotalsAtOnce = 10

func (a *app) meetingTotalsOn() bool { return a.meetingsOn() && a.on("organisation_meetings") }

func (a *app) meetingTotalKey(org string) cache.Key {
	k := a.ns.Key(api.OrganisationMeetingsRESTSpec.Name)
	k.Organisation, k.Page, k.PerPage = org, 1, gateway.OrganisationMeetingsSize
	return k
}

// startMeetingTotals asks every organisation of the directory. While a read of
// an earlier round is out its answer goes on with this one.
func (a *app) startMeetingTotals() tea.Cmd {
	if !a.meetingTotalsOn() || a.steps[stepOrganisations].state != ready {
		return nil
	}
	a.meetingAsks = nil
	for _, o := range a.directory {
		a.meetingAsks = append(a.meetingAsks, o.ID)
	}
	return a.nextMeetingTotal()
}

// nextMeetingTotal asks the next organisation, one at a time.
func (a *app) nextMeetingTotal() tea.Cmd {
	if len(a.meetingAsks) == 0 || a.waitersFor(forMeetingTotal) > 0 {
		return nil
	}
	prio := queue.Preview
	if len(a.directory)-len(a.meetingAsks) >= meetingTotalsAtOnce {
		prio = queue.Background
	}
	org := a.meetingAsks[0]
	a.meetingAsks = a.meetingAsks[1:]
	return a.issue(gateway.Organisations, a.meetingTotalKey(org), forMeetingTotal, prio)
}

// waitersFor counts the reads out for a purpose.
func (a *app) waitersFor(p purpose) int {
	n := 0
	for _, w := range a.waiters {
		if w.purpose == p {
			n++
		}
	}
	return n
}

// receiveMeetingTotal takes one answer and asks on, whatever it was: an
// organisation that fails holds up no other and keeps what was known of it,
// one the server no longer finds is unknown.
func (m Model) receiveMeetingTotal(r gateway.OrganisationMeetingsResult) (Model, tea.Cmd) {
	a := m.app
	d, ok := m.receive(r)
	if a == nil || a.expired {
		return m, nil
	}
	if ok {
		switch d {
		case cache.Replace:
			a.setMeetingTotal(r.Key.Organisation, count{known: true, value: r.Total, seq: uint64(r.Flight)})
		case cache.Remove:
			a.setMeetingTotal(r.Key.Organisation, count{seq: uint64(r.Flight)})
		}
	}
	return m, a.nextMeetingTotal()
}

// setMeetingTotal: an older answer changes nothing a newer one said.
func (a *app) setMeetingTotal(org string, c count) {
	if c.seq > a.meetingTotals[org].seq {
		a.meetingTotals[org] = c
	}
}

// withoutMeetings: the organisation is known to have none.
func (a *app) withoutMeetings(org string) bool {
	c := a.meetingTotals[org]
	return c.known && c.value == 0
}
