package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/gboyke/lalabase-cli/internal/gateway"
	"github.com/gboyke/lalabase-cli/internal/queue"
	"github.com/gboyke/lalabase-cli/internal/transport"
	"github.com/gboyke/lalabase-cli/internal/ui/view"
)

func (h *harness) personText() string { return h.m.objectColumn().Text.String() }

// P2: Enter reads the whole card and brings the focus to it: every value, with
// the organisations that hold it only where they differ, the last contact, then
// the notes of each organisation.
func TestEnterShowsEverythingKnownOfAPerson(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	if !h.offers(OpenList) || len(h.f.personReads()) != 0 {
		t.Fatalf("Enter offered %v, read %q", h.offers(OpenList), h.f.personReads())
	}
	open := h.press("enter")
	if h.m.focus != view.Object || !strings.Contains(h.personText(), "Department: Design") {
		t.Fatalf("the row's facts are not there meanwhile: focus %d\n%s", h.m.focus, h.personText())
	}
	if got := h.m.objectColumn().Notice.String(); got == "" {
		t.Fatal("the pane does not say it loads")
	}
	h.drive(open)
	want := "Anna Albers\nMember \u00b7 Nordlicht GmbH, S\u00fcdwind AG\n\n" +
		"Function: Head of design (Nordlicht GmbH)\nCompany: Nordlicht GmbH\n" +
		"Email: anna@nordlicht.example (Nordlicht GmbH)\nEmail: anna@suedwind.example (S\u00fcdwind AG)\nPhone: +49 30 5550100\n" +
		"Store: Kiefernweg 3 (Nordlicht GmbH)\nLast contact: 4 Jan (meeting) in S\u00fcdwind AG\n\n" +
		"Notes from Nordlicht GmbH\nPrefers the morning.\nSpeaks French.\n\nNotes from S\u00fcdwind AG\nMet in Leipzig."
	if got := h.personText(); got != want || h.m.objectColumn().Notice.String() != "" {
		t.Fatalf("the pane says\n%s", got)
	}
	if got := h.f.personReads(); !slices.Equal(got, []string{personID(orgA, 1)}) {
		t.Fatalf("read %q", got)
	}
	// The pane scrolls, Esc goes back to the row, and a second Enter shows the
	// card from its top without a read.
	h.drive(h.feed(tea.WindowSizeMsg{Width: 60, Height: 14})...)
	h.press("pgdown")
	if h.m.app.people.offset == 0 {
		t.Fatal("the card does not scroll")
	}
	h.press("esc")
	if h.m.focus != view.List || h.m.app.people.selected != personID(orgA, 1) {
		t.Fatalf("Esc: focus %d, %s", h.m.focus, h.m.app.people.selected)
	}
	h.drive(h.press("enter"))
	if h.m.app.people.offset != 0 || len(h.f.personReads()) != 1 {
		t.Fatalf("offset %d, read %q", h.m.app.people.offset, h.f.personReads())
	}
}

// A person of one organisation has no organisation at a value: there is no other.
func TestAPersonOfOneOrganisationNamesItOnce(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	row := peopleRows()[0]
	row.Sources = row.Sources[:1]
	h.f.setPerson(func(string) transport.Answer {
		return objectAnswer(map[string]any{"data": cardOf(row, []any{personField("email", "", true, map[string][]string{"a@b.example": {orgA}}, "a@b.example")})})
	})
	h.drive(h.press("enter"))
	if got := h.personText(); got != "Anna Albers\nMember \u00b7 Nordlicht GmbH\n\nEmail: a@b.example\nLast contact: 4 Jan (meeting)" {
		t.Fatalf("%s", got)
	}
}

// What is known of a person is foreign: nothing of it reaches the terminal but
// its words. A field of a newer server stands under its key, one without a
// readable value is left out.
func TestACardCannotReachTheTerminal(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	h.press("down")
	h.press("down")
	h.drive(h.press("enter"))
	text := h.personText()
	for _, want := range []string{"Room 3", "pronouns: they", "Notes from S\u00fcdwind AG", "second line"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%q", want, text)
		}
	}
	if strings.ContainsAny(text, "\x1b\u202e") || strings.Contains(text, "fax:") {
		t.Fatalf("%q", text)
	}
}

// Without the focus the card is read after the pause, once, as a preview; the
// arrow into the pane does not wait for it, and joins one on the wire.
func TestAPersonIsPreviewedAfterThePause(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	h.drive(h.press("down"))
	if got := h.f.personReads(); len(got) != 0 {
		t.Fatalf("read before the pause: %q", got)
	}
	h.previewDue()
	if got := h.f.personReads(); !slices.Equal(got, []string{personID(orgA, 2)}) || h.m.focus != view.List || !h.m.app.person.known {
		t.Fatalf("read %q, focus %d", got, h.m.focus)
	}
	// Back to a person read already: from memory at once, and one reload.
	h.drive(h.press("up"))
	h.drive(h.press("down"))
	if d := h.m.app.person; d == nil || !d.known || !d.cached {
		t.Fatalf("%+v", d)
	}
	h.previewDue()
	h.previewDue()
	if got := h.f.personReads(); len(got) != 2 {
		t.Fatalf("read %q", got)
	}

	gate := make(chan struct{})
	h.f.gate, h.f.gatePerson = gate, true
	h.drive(h.press("up"))
	a := h.m.app
	preview := h.feed(gateway.Due{Session: a.session, Token: a.previewToken})
	if len(preview) != 1 {
		t.Fatalf("%d preview commands", len(preview))
	}
	held := h.background(preview[0])
	open := h.press("right")
	users := 0
	for _, w := range a.waiters {
		if w.ticket.Area == gateway.Person && w.ticket.Priority == queue.User {
			users++
		}
	}
	if h.m.focus != view.Object || users != 1 || open == nil {
		t.Fatalf("focus %d, %d waiters of the person", h.m.focus, users)
	}
	opened := h.background(open)
	// Both callers must have joined before the gate opens: one that joins
	// after the read landed starts a read of its own.
	var share string
	for _, w := range a.waiters {
		if w.ticket.Area == gateway.Person && w.ticket.Priority == queue.User {
			share = w.ticket.ShareKey()
		}
	}
	h.waitFor("the card on the wire, shared", func() bool {
		return len(h.f.personReads()) == 3 && h.q.Sharers(share) == 2
	})
	close(gate)
	h.feed(h.receive(held), h.receive(opened))
	if got := h.f.personReads(); len(got) != 3 || !strings.Contains(h.personText(), "Kiefernweg 3") {
		t.Fatalf("read %q\n%s", got, h.personText())
	}
}

// A card that cannot be read leaves the list and the row's facts, says so, and
// is read again by R alone.
func TestAPersonThatFailsIsReadAgainOnlyByR(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	h.f.setPerson(func(string) transport.Answer { return restNotFound() })
	h.drive(h.press("enter"))
	if got := h.m.objectColumn().Notice.String(); got == "" || !strings.Contains(h.personText(), "Department: Design") || len(h.m.app.people.rows) != 25 {
		t.Fatalf("%q\n%s", got, h.personText())
	}
	for i := range 3 {
		h.drive(h.feed(tea.WindowSizeMsg{Width: 120 + i, Height: 24})...)
		h.drive(h.press("right"))
	}
	lists := len(h.f.peopleReads())
	if got := h.f.personReads(); len(got) != 1 {
		t.Fatalf("%d reads after resizes and arrows", len(got))
	}
	h.f.setPerson(defaultPerson)
	again := h.press("R")
	if h.offers(Refresh) {
		t.Fatal("R offered while the card is read")
	}
	h.drive(again)
	if len(h.f.personReads()) != 2 || len(h.f.peopleReads()) != lists || !strings.Contains(h.personText(), "Kiefernweg 3") {
		t.Fatalf("read %q, %d lists\n%s", h.f.personReads(), len(h.f.peopleReads()), h.personText())
	}
	h.f.setPerson(func(string) transport.Answer { return failing(transport.Temporary, 503) })
	h.drive(h.press("R"))
	if got := h.m.objectColumn().Notice.String(); got != "Possibly stale" || !strings.Contains(h.personText(), "Kiefernweg 3") {
		t.Fatalf("%q\n%s", got, h.personText())
	}
}

// A late card of another person changes nothing, and leaving the people cancels
// what is out.
func TestALateCardShowsNobodyElse(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	late := h.press("enter")
	h.press("esc")
	h.press("down")
	h.drive(late)
	if got := h.personText(); !strings.HasPrefix(got, "Bert\n") || h.m.app.person != nil {
		t.Fatalf("%+v\n%s", h.m.app.person, got)
	}
	late = h.press("enter")
	h.press("esc")
	h.press("esc")
	h.drive(h.choose(orgA), late)
	if h.m.app.people != nil || h.m.app.person != nil {
		t.Fatal("a late card brought the people back")
	}
}

// A server that lists the people and shows no card keeps the row's facts:
// nothing is read, and Enter is not offered.
func TestAServerWithoutTheCardShowsTheRow(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t)
	h.setToken(h.d.me.Token.ReadOnly, "all_people.show")
	h.openedPeople()
	if h.offers(OpenList) {
		t.Fatal("Enter offered")
	}
	h.drive(h.press("enter"))
	h.drive(h.press("right"))
	if got := h.f.personReads(); len(got) != 0 || !strings.Contains(h.personText(), "Department: Design") || h.m.objectColumn().Notice.String() != "" {
		t.Fatalf("read %q\n%s", got, h.personText())
	}
}
