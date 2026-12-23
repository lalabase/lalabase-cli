package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/gboyke/lalabase-cli/internal/agents"
	"github.com/gboyke/lalabase-cli/internal/api"
	"github.com/gboyke/lalabase-cli/internal/transport"
	"github.com/gboyke/lalabase-cli/internal/ui/view"
)

// P1: the people of all organisations: an entry under "All organisations" on a
// server that lists them, none for a single organisation and none without.
func TestPeopleStandUnderAllOrganisationsWithTheirCapability(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t)
	h.start()
	var at []string
	for _, e := range h.m.app.entries() {
		if e.section == sectionPeople {
			at = append(at, e.org)
		}
	}
	if !slices.Equal(at, []string{""}) || !h.m.app.canOpen("", sectionPeople) || h.m.app.canOpen(orgA, sectionPeople) {
		t.Fatalf("people at %q", at)
	}
	if row := chooserRow(h.m, "", sectionPeople); !strings.Contains(row.Primary.String(), "People") || row.Trailing.String() != "" {
		t.Fatalf("%+v", row)
	}
	if len(h.f.peopleReads()) != 0 {
		t.Fatal("the start read people nobody asked for")
	}

	old := newRESTHarness(t)
	old.setToken(old.d.me.Token.ReadOnly, "all_people.list")
	old.start()
	if slices.ContainsFunc(old.m.app.entries(), func(e entry) bool { return e.section == sectionPeople }) || old.choosePeople() != nil || old.m.app.people != nil {
		t.Fatal("people without the capability")
	}
}

// The list says who a person is and where they are known; the pane follows the
// row with everything the row holds.
func TestThePeopleShowByNameWithWhatTheyDo(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	if got := h.f.peopleReads(); !slices.Equal(got, []api.PeopleQuery{{Page: 1, PerPage: 25}}) {
		t.Fatalf("read %+v", got)
	}
	lines := h.peopleLines()
	want := []string{
		"Anna Albers | Head of design \u00b7 Nordlicht GmbH \u00b7 in Nordlicht GmbH +1",
		"Bert | Contact \u00b7 in Nordlicht GmbH",
	}
	if len(lines) != 25 || !slices.Equal(lines[:2], want) {
		t.Fatalf("%d rows, %q", len(lines), lines[:2])
	}
	if got := h.m.objectColumn().Text.String(); got != "Anna Albers\nMember \u00b7 Nordlicht GmbH, S\u00fcdwind AG\n\nFunction: Head of design\nDepartment: Design\nCompany: Nordlicht GmbH\nLast contact: 4 Jan (meeting)" {
		t.Fatalf("the pane says\n%s", got)
	}
	h.press("down")
	if got := h.m.objectColumn().Text.String(); got != "Bert\nContact \u00b7 Nordlicht GmbH\n" {
		t.Fatalf("the pane says\n%q", got)
	}
	if path := h.m.context().String(); path != "All organisations \u203a People \u00b7 page 1 of 2" {
		t.Errorf("path %q", path)
	}
	if !chooserRow(h.m, "", sectionPeople).Active {
		t.Error("the entry does not say it is open")
	}
}

// What an organisation wrote about a person is foreign: nothing of it reaches
// the terminal but its words. A kind a newer server brings stands as it came.
func TestAPersonIsCleanedWhereTheyAreShown(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	h.press("down")
	h.press("down")
	text := h.peopleLines()[2] + "\n" + h.m.objectColumn().Text.String()
	if strings.ContainsAny(text, "\x1b\u202e") || !strings.Contains(text, "Mallory") || !strings.Contains(text, "Last contact: 24 Dec 2025 (fax)") {
		t.Fatalf("%q", text)
	}
	nameless := personRow(orgA, 1, "\u202e")
	nameless.Kind, nameless.LastContact = "robot", &api.LastContact{On: "soon", Kind: " "}
	h.f.setPeople(answerPeople([]api.PersonRow{nameless}))
	h.press("esc")
	h.press("esc")
	h.drive(h.press("R"))
	if got := h.m.objectColumn().Text.String(); got != "Unnamed person\nrobot \u00b7 Nordlicht GmbH\n\nLast contact: Time unknown" {
		t.Fatalf("%q", got)
	}
}

// Pages, the search and the way back: every page is one read, the search one
// more, and a return finds the page, the row and the search.
func TestPeoplePagesSearchAndTheRememberedPosition(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	h.drive(h.press("]"))
	if v := h.m.app.people; v.page != 2 || len(v.rows) != 5 || v.selected != personID(orgB, 26) {
		t.Fatalf("page 2: %+v", v)
	}
	if h.press("]") != nil {
		t.Fatal("a page after the last")
	}
	h.press("down")
	h.press("esc")
	h.drive(h.choose(orgA))
	if h.m.app.people != nil {
		t.Fatal("the people stand beside the notifications")
	}
	h.drive(h.choosePeople())
	if v := h.m.app.people; v.page != 2 || v.selected != personID(orgB, 27) {
		t.Fatalf("the return: page %d, %s", v.page, v.selected)
	}
	h.press("/")
	h.typeText("annax")
	h.press("backspace")
	if got := h.m.listColumn().Notice.String(); !strings.Contains(got, "anna") {
		t.Fatalf("search line %q", got)
	}
	h.drive(h.press("enter"))
	if v := h.m.app.people; v.query != "anna" || len(v.rows) != 1 || v.page != 1 || !strings.Contains(h.m.context().String(), "anna") {
		t.Fatalf("%+v, %q", v, h.m.context().String())
	}
	reads := len(h.f.peopleReads())
	// Esc leaves the search as it is, the same one is not sent again.
	h.press("/")
	h.typeText("zz")
	h.press("esc")
	h.press("/")
	h.drive(h.press("enter"))
	if len(h.f.peopleReads()) != reads || h.m.app.people.query != "anna" {
		t.Fatal("a search nobody sent")
	}
	h.press("/")
	h.typeText("zz")
	h.drive(h.press("enter"))
	if got := h.m.listColumn().Notice.String(); got != "No person matches the search." {
		t.Fatalf("no match: %q", got)
	}
}

// Without people the list says why: nobody yet, or no organisation that shows
// its people to the token.
func TestAnEmptyListOfPeopleSaysWhy(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t)
	h.f.setPeople(answerPeople(nil))
	h.openedPeople()
	if got := h.m.listColumn().Notice.String(); got != "No people yet." || h.m.objectColumn().Text.String() != "No item opened" {
		t.Fatalf("%q", got)
	}
	h.f.setPeople(func(q api.PeopleQuery) transport.Answer {
		return objectAnswer(map[string]any{"data": []any{}, "meta": map[string]any{"page": q.Page, "per_page": q.PerPage, "total": 0, "organisations": []any{}}})
	})
	h.drive(h.press("R"))
	if got := h.m.listColumn().Notice.String(); !strings.HasPrefix(got, "No people to show.") {
		t.Fatalf("%q", got)
	}
}

// A page past the end goes to the last one, once; a failed refresh keeps the
// rows and says so; a late answer changes no other list.
func TestPeopleFollowAShrunkListAndAFailure(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t).openedPeople()
	h.drive(h.press("]"))
	h.f.setPeople(answerPeople(peopleRows()[:3]))
	h.drive(h.press("R"))
	if v := h.m.app.people; v.page != 1 || len(v.rows) != 3 || v.loading {
		t.Fatalf("page %d, %d rows", v.page, len(v.rows))
	}
	h.f.setPeople(func(api.PeopleQuery) transport.Answer { return failing(transport.Temporary, 503) })
	h.drive(h.press("R"))
	if v := h.m.app.people; len(v.rows) != 3 || h.m.listColumn().Notice.String() != "Possibly stale" {
		t.Fatalf("%d rows, %q", len(v.rows), h.m.listColumn().Notice.String())
	}
	late := h.press("R")
	h.press("esc")
	h.drive(h.choose(orgA), late)
	if h.m.app.people != nil || h.m.app.active == nil || h.m.focus != view.List {
		t.Fatal("a late page brought the people back")
	}
}

// No person reaches the disk (api.Spec.MemoryOnly), and an ended session holds
// none.
func TestNoPersonOutlivesTheSession(t *testing.T) {
	t.Parallel()

	if !slices.Contains(api.MemoryOnly(), api.PeopleRESTSpec.Name) || !slices.Contains(api.MemoryOnly(), api.PersonRESTSpec.Name) {
		t.Fatal("the people may reach the disk")
	}
	h := newRESTHarness(t).openedPeople()
	h.drive(h.press("enter"))
	h.press("esc")
	h.f.setPeople(func(api.PeopleQuery) transport.Answer { return failing(transport.Unauthenticated, 401) })
	h.drive(h.press("R"))
	if a := h.m.app; !a.expired || a.people != nil || a.person != nil || a.rememberedPeople != (listPosition{}) {
		t.Fatalf("expired %v, %+v", a.expired, a.people)
	}
}

// The agents' list opened from a person's pane goes back to that pane: it
// shows the person still.
func TestThePersonPaneKeepsItsFocusAcrossTheAgents(t *testing.T) {
	t.Parallel()

	h := newRESTHarness(t)
	h.withWatcher(agentIn(1, orgA, 6, agents.Working, h.now))
	h.openedPeople()
	h.press("right")
	h.drive(h.press("A"))
	if h.m.focus != view.Agents {
		t.Fatalf("A: focus %d", h.m.focus)
	}
	h.drive(h.press("esc"))
	if h.m.focus != view.Object || h.m.app.people == nil || h.m.app.people.selected != personID(orgA, 1) {
		t.Fatalf("esc: focus %d", h.m.focus)
	}
}
