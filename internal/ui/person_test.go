package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lalabase/lalabase-cli/internal/api"
	"github.com/lalabase/lalabase-cli/internal/cache"
	"github.com/lalabase/lalabase-cli/internal/gateway"
	"github.com/lalabase/lalabase-cli/internal/queue"
	"github.com/lalabase/lalabase-cli/internal/transport"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
)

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
	if h.m.focus != view.Object || !strings.Contains(h.paneText(), "Department: Design") {
		t.Fatalf("the row's facts are not there meanwhile: focus %d\n%s", h.m.focus, h.paneText())
	}
	if got := h.paneNotice(); got == "" {
		t.Fatal("the pane does not say it loads")
	}
	h.drive(open)
	want := "Anna Albers\nMember \u00b7 Nordlicht GmbH, S\u00fcdwind AG\n\n" +
		"Function: Head of design (Nordlicht GmbH)\nCompany: Nordlicht GmbH\n" +
		"Email: anna@nordlicht.example (Nordlicht GmbH)\nEmail: anna@suedwind.example (S\u00fcdwind AG)\nPhone: +49 30 5550100\n" +
		"Store: Kiefernweg 3 (Nordlicht GmbH)\nLast contact: 4 Jan (meeting) in S\u00fcdwind AG\n\n" +
		"Notes from Nordlicht GmbH\nPrefers the morning.\nSpeaks French.\n\nNotes from S\u00fcdwind AG\nMet in Leipzig."
	if got := h.paneText(); got != want || h.paneNotice() != "" {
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
	if got := h.paneText(); got != "Anna Albers\nMember \u00b7 Nordlicht GmbH\n\nEmail: a@b.example\nLast contact: 4 Jan (meeting)" {
		t.Fatalf("%s", got)
	}
}

// A name the organisations hold differently is a value as any other: each
// stands with the organisations that hold it. One they share the head says.
func TestANameThatDiffersShowsEachOne(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	row := peopleRows()[0]
	row.LastContact = nil
	h.f.setPerson(func(string) transport.Answer {
		return objectAnswer(map[string]any{"data": cardOf(row, []any{
			personField("name", "", true, map[string][]string{"Anna Albers": {orgA}, "Anna M\u00fcller": {orgB}}, "Anna Albers", "Anna M\u00fcller"),
		})})
	})
	h.drive(h.press("enter"))
	want := "Anna Albers\nMember \u00b7 Nordlicht GmbH, S\u00fcdwind AG\n\n" +
		"Name: Anna Albers (Nordlicht GmbH)\nName: Anna M\u00fcller (S\u00fcdwind AG)"
	if got := h.paneText(); got != want {
		t.Fatalf("%s", got)
	}
}

// Every field the server leaves to the client has its label, a label of
// nothing but spaces is none, and a detail without a label stands under its
// key, or as a detail when the key says nothing either.
func TestEveryFieldOfACardIsNamed(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	row := peopleRows()[1]
	only := []string{orgA}
	h.f.setPerson(func(string) transport.Answer {
		return objectAnswer(map[string]any{"data": cardOf(row, []any{
			personField("salutation", "", false, map[string][]string{"Dr.": only}, "Dr."),
			personField("function", "", false, map[string][]string{"Lead": only}, "Lead"),
			personField("department", "", false, map[string][]string{"Design": only}, "Design"),
			personField("company", "", false, map[string][]string{"Nordlicht": only}, "Nordlicht"),
			personField("email", "", false, map[string][]string{"b@n.example": only}, "b@n.example"),
			personField("phone", " \u200b", false, map[string][]string{"+49 1": only}, "+49 1"),
			personField("detail:room", "", false, map[string][]string{"3": only}, "3"),
			personField("detail:", "", false, map[string][]string{"x": only}, "x"),
		})})
	})
	h.press("down")
	h.drive(h.press("enter"))
	want := "Bert\nContact \u00b7 Nordlicht GmbH\n\nSalutation: Dr.\nFunction: Lead\nDepartment: Design\nCompany: Nordlicht\n" +
		"Email: b@n.example\nPhone: +49 1\nroom: 3\nDetail: x"
	if got := h.paneText(); got != want {
		t.Fatalf("%q", got)
	}
}

// Each organisation that holds a value is named once, an id of none that knows
// the person not at all; notes with nothing readable in them have no heading.
func TestACardNamesEachHolderOnce(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	row := peopleRows()[0]
	row.LastContact = nil
	h.f.setPerson(func(string) transport.Answer {
		return objectAnswer(map[string]any{"data": cardOf(row, []any{
			personField("email", "", true, map[string][]string{"a@n.example": {orgA, orgA, website}, "a@both.example": {orgA, orgB}}, "a@n.example", "a@both.example"),
		}, "  \n \u202e ", "Met in Leipzig.")})
	})
	h.drive(h.press("enter"))
	want := "Anna Albers\nMember \u00b7 Nordlicht GmbH, S\u00fcdwind AG\n\n" +
		"Email: a@n.example (Nordlicht GmbH)\nEmail: a@both.example (Nordlicht GmbH, S\u00fcdwind AG)\n\n" +
		"Notes from S\u00fcdwind AG\nMet in Leipzig."
	if got := h.paneText(); got != want {
		t.Fatalf("%q", got)
	}
}

// A card in memory is shown only for the person it is of: one of another
// person under the key, or one that does not read, is forgotten.
func TestACardInMemoryOfAnotherPersonIsForgotten(t *testing.T) {
	t.Parallel()

	for name, payload := range map[string]any{
		"another person": map[string]any{"data": cardOf(peopleRows()[0], nil)},
		"not a card":     map[string]any{"data": map[string]any{"id": personID(orgA, 2)}},
	} {
		h := newRESTHarness(t).openedPeople()
		a := h.m.app
		k := a.personKey(personID(orgA, 2))
		a.store.Apply(k, cache.Replace, objectAnswer(payload).Payload, h.now)
		h.press("down")
		if _, kept := a.store.Get(k); kept || (a.person != nil && a.person.known) || !strings.HasPrefix(h.paneText(), "Bert\n") {
			t.Errorf("%s: kept %v, %+v\n%s", name, kept, a.person, h.paneText())
		}
	}
}

// A card the server no longer has leaves the pane to the row and says so; a
// page of people removed takes the card with it.
func TestARemovedCardLeavesTheRow(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	h.drive(h.press("enter"))
	if !strings.Contains(h.paneText(), "Kiefernweg 3") {
		t.Fatalf("%s", h.paneText())
	}
	h.f.setPerson(func(string) transport.Answer { return restNotFound() })
	h.drive(h.press("R"))
	if got := h.paneText(); strings.Contains(got, "Kiefernweg 3") || !strings.Contains(got, "Department: Design") || h.paneNotice() == "" {
		t.Fatalf("%q\n%s", h.paneNotice(), got)
	}
	h.press("esc")
	h.f.setPeople(func(api.PeopleQuery) transport.Answer { return restNotFound() })
	h.drive(h.press("R"))
	if a := h.m.app; a.people == nil || len(a.people.rows) != 0 || a.person != nil {
		t.Fatalf("%+v %+v", a.people, a.person)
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
	text := h.paneText()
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
	if got := h.f.personReads(); len(got) != 3 || !strings.Contains(h.paneText(), "Kiefernweg 3") {
		t.Fatalf("read %q\n%s", got, h.paneText())
	}
}

// A card that cannot be read leaves the list and the row's facts, says so, and
// is read again by R alone.
func TestAPersonThatFailsIsReadAgainOnlyByR(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	h.f.setPerson(func(string) transport.Answer { return restNotFound() })
	h.drive(h.press("enter"))
	if got := h.paneNotice(); got == "" || !strings.Contains(h.paneText(), "Department: Design") || len(h.m.app.people.rows) != 25 {
		t.Fatalf("%q\n%s", got, h.paneText())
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
	if len(h.f.personReads()) != 2 || len(h.f.peopleReads()) != lists || !strings.Contains(h.paneText(), "Kiefernweg 3") {
		t.Fatalf("read %q, %d lists\n%s", h.f.personReads(), len(h.f.peopleReads()), h.paneText())
	}
	h.f.setPerson(func(string) transport.Answer { return failing(transport.Temporary, 503) })
	h.drive(h.press("R"))
	if got := h.paneNotice(); got != "Possibly stale" || !strings.Contains(h.paneText(), "Kiefernweg 3") {
		t.Fatalf("%q\n%s", got, h.paneText())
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
	if got := h.paneText(); !strings.HasPrefix(got, "Bert\n") || h.m.app.person != nil {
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
	if got := h.f.personReads(); len(got) != 0 || !strings.Contains(h.paneText(), "Department: Design") || h.paneNotice() != "" {
		t.Fatalf("read %q\n%s", got, h.paneText())
	}
}
