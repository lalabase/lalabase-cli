package ui

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/lalabase/lalabase-cli/internal/agents"
	"github.com/lalabase/lalabase-cli/internal/present"
	"github.com/lalabase/lalabase-cli/internal/ui/view"
	"github.com/lalabase/lalabase-cli/internal/uitext"
)

// C9a: every ticket list reserves two cells for an agent's glyph, and the
// most urgent agent at a ticket gives it.

func (h *harness) rowOf(n int) present.Row {
	h.t.Helper()
	for _, r := range h.m.ticketsColumn().Rows {
		if strings.Contains(r.Primary.String(), "#"+strconv.Itoa(n)+" ") {
			return r
		}
	}
	h.t.Fatalf("no row of #%d", n)
	return present.Row{}
}

func TestEveryStateHasItsGlyphInTheList(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		state agents.State
		glyph string
		style present.Style
	}{
		{agents.WaitingForApproval, "!", present.AgentApproval},
		{agents.WaitingForYou, "A", present.AgentWaiting},
		{agents.Lost, "✕", present.AgentLost},
		{agents.Working, "⠋", present.AgentWorking},
		{agents.Starting, "⠂", present.AgentStarting},
		{agents.Ended, "✓", present.AgentEnded},
	} {
		h := newHarness(t)
		h.openTickets(website)
		h.m.app.agents.list = []agents.Agent{agentOn(6, c.state, h.now)}
		r := h.rowOf(6)
		if !r.Marked || r.Mark.String() != c.glyph || r.MarkStyle != c.style {
			t.Errorf("state %d: %+v", c.state, r)
		}
		if other := h.rowOf(7); !other.Marked || other.Mark.String() != "" {
			t.Errorf("a ticket without an agent: %+v", other)
		}
	}
}

// The spinner's frame is the reads' count.
func TestTheWorkingGlyphIsTheSpinnersFrame(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.openTickets(website)
	h.m.app.agents.list = []agents.Agent{agentOn(6, agents.Working, h.now)}
	seen := map[string]bool{}
	for i := range len(spinner) + 1 {
		h.m.app.agents.frame = i
		seen[h.rowOf(6).Mark.String()] = true
	}
	if len(seen) != len(spinner) {
		t.Fatalf("frames %v", seen)
	}
}

// Every glyph is one cell wide, by either way of counting widths.
func TestTheGlyphsAreOneCellWide(t *testing.T) {
	t.Parallel()

	glyphs := append([]string(nil), spinner...)
	for s, l := range agentLooks {
		if s != agents.Working {
			glyphs = append(glyphs, l.glyph)
		}
	}
	for _, g := range glyphs {
		for _, method := range []ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
			if w := method.StringWidth(g); w != 1 {
				t.Errorf("%q is %d cells wide", g, w)
			}
		}
	}
}

// Every state of internal/agents has a look: a glyph, a tone and a word
// (a state added there without one would show as an empty, plain cell).
func TestEveryStateHasALook(t *testing.T) {
	t.Parallel()

	a := &app{}
	for s := agents.WaitingForApproval; s <= agents.Ended; s++ {
		l, ok := agentLooks[s]
		if !ok || a.look(s).glyph == "" || l.style == present.Plain || uitext.Inline(l.word).String() == "" {
			t.Errorf("state %d: %+v, in the table %v", s, a.look(s), ok)
		}
	}
	if len(agentLooks) != int(agents.Ended)+1 {
		t.Fatalf("%d looks", len(agentLooks))
	}
}

// In one, two and three columns every line is as wide as the terminal,
// with an agent and without, and the glyph stands before the number.
func TestTheColumnFitsEveryLayout(t *testing.T) {
	t.Parallel()

	glyphBeforeSix := regexp.MustCompile("A +#6 ")
	for _, width := range []int{60, 100, 160} {
		for _, list := range [][]agents.Agent{nil, {}} {
			h := newHarness(t)
			h.openTickets(website)
			h.m.width = width
			if list != nil {
				list = []agents.Agent{agentOn(6, agents.WaitingForYou, h.now)}
			}
			h.m.app.agents.list = list
			want := map[int]int{60: 1, 100: 2, 160: 3}[width]
			if g := h.m.geometry(); g.Columns != want || h.m.focus != view.List {
				t.Fatalf("width %d: %d columns, focus %v", width, g.Columns, h.m.focus)
			}
			screen := ansi.Strip(h.m.View().Content)
			g := h.m.geometry()
			lines := strings.Split(screen, "\n")
			top := 2 + g.NoticeHeight
			for i := top; i < top+g.BodyHeight; i++ {
				// The panes' lines: the header, the path and the help are
				// as long as their text.
				if w := ansi.WcWidth.StringWidth(lines[i]); w != width {
					t.Errorf("width %d, line %d is %d cells: %q", width, i, w, lines[i])
				}
			}
			if got := glyphBeforeSix.MatchString(screen); got != (list != nil) {
				t.Errorf("width %d, agent %v: glyph before #6 %v\n%s", width, list != nil, got, screen)
			}
		}
	}
}

// An agent that waits for the person breathes: its A moves through the
// tones one read at a time, never from full to dim at once, and a breath
// takes six seconds of reads. The other states keep their tone.
func TestAWaitingAgentPulsesWithTheReads(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.withWatcher(agentIn(1, orgA, 6, agents.WaitingForYou, h.now))
	h.start()
	a := h.m.app
	if want := int(6 * time.Second / agentsEvery); len(waitPulse) != want {
		t.Fatalf("a breath of %d reads, want %d", len(waitPulse), want)
	}
	seen := map[present.Style]bool{}
	for i := range waitPulse {
		a.agents.frame = i
		l := a.look(agents.WaitingForYou)
		next := waitPulse[(i+1)%len(waitPulse)]
		if l.glyph != "A" {
			t.Fatalf("glyph %q", l.glyph)
		}
		if (l.style == present.AgentWaiting && next == present.AgentWaitingDim) || (l.style == present.AgentWaitingDim && next == present.AgentWaiting) {
			t.Fatalf("a jump at read %d", i)
		}
		seen[l.style] = true
		if got := a.look(agents.WaitingForApproval).style; got != present.AgentApproval {
			t.Fatalf("the approval's tone moved: %v", got)
		}
	}
	if len(seen) != 3 {
		t.Fatalf("tones %v", seen)
	}
	before := a.agents.frame
	ref := a.agents.ref + 1
	a.agents.ref, a.agents.reading = ref, true
	a.receiveAgents(agents.Snapshot{Ref: ref, Agents: a.agents.list})
	if a.agents.frame != before+1 {
		t.Fatalf("a read did not move the pulse: frame %d", a.agents.frame)
	}
}
