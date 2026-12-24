package gateway

import (
	"strconv"
	"sync/atomic"
	"time"

	"github.com/lalabase/lalabase-cli/internal/cache"
	"github.com/lalabase/lalabase-cli/internal/features"
	"github.com/lalabase/lalabase-cli/internal/queue"
	"github.com/lalabase/lalabase-cli/internal/transport"
)

// Area is a part of the selection with a generation of its own.
type Area uint8

const (
	Organisations Area = iota // the list of organisations and their counts
	Inbox                     // the inbox of one organisation or of all, one page
	Projects                  // the projects of one organisation (C1c)
	Tickets                   // the tickets of one project: one page, one search (C1c)
	Detail                    // the ticket in the object pane, previewed or opened (C1c)
	// Expansion is the one text of the ticket read whole (C1d): the
	// description or one comment. Closing it moves the area, so a late
	// answer cannot open it again; the pages stay as they are.
	Expansion
	// Titles are the tickets of the agents whose titles the session does
	// not hold (C9b), read once each beside what the person looks at:
	// leaving the ticket in the pane does not cancel them.
	Titles
	// Time is the time the person booked on the ticket in the pane (S6):
	// leaving the ticket moves the area, so a late answer of another
	// ticket's time cannot reach the pane.
	Time
	// Meetings are the meetings of one project (K7a): one page, one search.
	Meetings
	// Meeting is the meeting in the object pane (K7b), previewed or
	// opened, as Detail is for a ticket.
	Meeting
	// FindPages are the other pages of comments the find in the ticket
	// reads (F2), one after the other, under the pane's own keys: a new
	// find, its end or another ticket moves the area, so a late page
	// changes nothing.
	FindPages
	// Conversations are the person's conversations (N1): one page, of one
	// organisation or of all.
	Conversations
	// Conversation is the conversation in the object pane (N2): what it is
	// and its posts, two reads that come and go together.
	Conversation
	// People are the people of all organisations (P1): one page, one search.
	People
	// Person is the person in the object pane (P2), previewed or opened, as
	// Meeting is for a meeting.
	Person
	areas
)

// Waiter is one consumer of a read (a preview, an open).
type Waiter uint64

// Gens are the generations a ticket was issued in.
type Gens struct{ Session, Area uint64 }

// Ticket describes one waiter's read. It does not change after Begin.
type Ticket struct {
	Scope    uint64 // the scope that issued it, unique in the process
	Waiter   Waiter
	Area     Area
	Key      cache.Key
	Gens     Gens
	Epoch    uint64 // of Key.Resource()
	Priority queue.Priority
	// Way is how the read reaches the server (K1): the scope's route for
	// the key when the ticket was issued.
	Way features.Way
}

// ShareKey is the key two waiters share a request under: the data, the
// scope, the session, the resource's epoch and the way. Waiter and
// selection generation are not part of it, so a preview and an open of the
// same page send one request. The scope is: the queue outlives a scope,
// and a new scope starts its epochs at zero. The way is: a request of one
// way is no answer to a waiter of the other.
func (t Ticket) ShareKey() string {
	return t.Key.String() + "|" + strconv.FormatUint(t.Scope, 10) + "|" + strconv.FormatUint(t.Gens.Session, 10) + "|" + strconv.FormatUint(t.Epoch, 10) + "|" + t.Way.String()
}

// scopes numbers the scopes of the process.
var scopes atomic.Uint64

// waiters numbers the tickets of the process: a result of another scope
// (an ended session) can never name a waiter of this one.
var waiters atomic.Uint64

// Scope decides which results may still be accepted. The root model owns it
// and changes it only in its update step. Generations and epochs only grow:
// returning to an organisation gives a new generation, and epochs live apart
// from cache entries, so evicting an entry forgets no invalidation.
type Scope struct {
	id      uint64
	ns      cache.Namespace
	session uint64
	area    [areas]uint64
	epochs  map[cache.Key]uint64
	// removed holds, per resource, the request whose answer removed it
	// last: the other waiters of that request carry the same answer, not an
	// older one.
	removed map[cache.Key]queue.Flight
	pending map[Waiter]Ticket
	// routes are the ways of the ticket view's reads (Route).
	routes Routes
}

// NewScope starts a session for a confirmed identity.
func NewScope(ns cache.Namespace) *Scope {
	return &Scope{id: scopes.Add(1), ns: ns, epochs: map[cache.Key]uint64{}, removed: map[cache.Key]queue.Flight{}, pending: map[Waiter]Ticket{}}
}

// Begin issues a ticket for a new waiter.
func (s *Scope) Begin(area Area, key cache.Key, prio queue.Priority) Ticket {
	t := Ticket{Scope: s.id, Waiter: Waiter(waiters.Add(1)), Area: area, Key: key, Gens: Gens{Session: s.session, Area: s.area[area]},
		Epoch: s.epochs[key.Resource()], Priority: prio, Way: s.routes.way(key)}
	s.pending[t.Waiter] = t
	return t
}

// Move says the selection of an area moved on (another organisation, another
// page). Its waiters are returned, for the caller to cancel. They stay
// pending: their results still arrive (canceled or late) and are refused by
// the generation, a check of its own.
func (s *Scope) Move(area Area) []Waiter {
	s.area[area]++
	var moved []Waiter
	for w, t := range s.pending {
		if t.Area == area && t.Gens.Area != s.area[area] {
			moved = append(moved, w)
		}
	}
	return moved
}

// Leave drops a waiter that gave up.
func (s *Scope) Leave(w Waiter) { delete(s.pending, w) }

// Pending is the number of tickets issued and not yet used up (tests: a
// read that is never answered or left would leak one for the session).
func (s *Scope) Pending() int { return len(s.pending) }

// Invalidate refuses every result for the resource begun before now (a
// write changed it), copies of a removal included.
func (s *Scope) Invalidate(resource cache.Key) {
	res := resource.Resource()
	s.epochs[res]++
	delete(s.removed, res)
}

// EndSession refuses everything begun so far and empties the identity's
// cache (the token is no longer accepted).
func (s *Scope) EndSession(store *cache.Store) {
	s.session++
	store.RemoveNamespace(s.ns)
}

// accept checks a result's ticket, each check on its own: session, waiter
// and data, generation, epoch. A waiter gets one result: its ticket is used
// up by the first result that names it exactly, accepted or not.
//
// After a removal, the copies of its answer (the waiters that shared its
// request) still carry the old epoch; sameAnswer says a result is one of them.
func (s *Scope) accept(t Ticket, sameAnswer bool) bool {
	issued, ok := s.pending[t.Waiter]
	known := ok && issued == t
	if known {
		delete(s.pending, t.Waiter)
	}
	if t.Gens.Session != s.session || t.Key.Namespace() != s.ns {
		return false
	}
	if !known {
		return false
	}
	if t.Gens.Area != s.area[t.Area] {
		return false
	}
	res := t.Key.Resource()
	return t.Epoch == s.epochs[res] || sameAnswer
}

// Promote files an entry the disk cache read (C1e) for the waiter's ticket,
// after the checks every result passes: the session, the waiter, the
// generation of its area, the epoch of its resource. The ticket is used up
// by it. The store takes the entry only when it holds nothing for the key:
// a network answer that landed since wins, and the entry keeps its own
// load time. It reports whether the entry was filed.
func (s *Scope) Promote(store *cache.Store, t Ticket, e cache.Entry) bool {
	if !s.accept(t, false) {
		return false
	}
	return store.Promote(t.Key, e)
}

// Result is what every result of a read carries: the waiter's ticket, the
// answer and the request it came from. The typed results embed the ticket
// and carry the rest beside their decoded value.
type Result struct {
	Ticket
	Answer transport.Answer
	// Flight is the request the answer came from: the waiters that shared
	// one request carry the same flight.
	Flight queue.Flight
}

// Header is the Result itself, so a plain Result is a Received too (a read
// refused before anything was sent).
func (r Result) Header() Result { return r }

// Received is a result of any read, for Receive.
type Received interface{ Header() Result }

// Receive is the one way a result reaches the cache: checked first, then
// filed by the decision its class gives. ok is false for a result that
// must be dropped; then nothing changed. An unauthenticated answer ends the
// session.
func (s *Scope) Receive(store *cache.Store, received Received, now time.Time) (cache.Decision, bool) {
	r := received.Header()
	d := cache.Decide(r.Answer.Class, cache.Read)
	res := r.Key.Resource()
	// A copy of the last removal: a removal from the very request that
	// removed the resource. A share key cannot tell this: two requests under
	// one key are two answers.
	sameAnswer := d == cache.Remove && r.Flight != 0 && r.Flight == s.removed[res]
	if !s.accept(r.Ticket, sameAnswer) {
		return cache.Drop, false
	}
	if r.Answer.Class == transport.Unauthenticated {
		s.EndSession(store)
		return d, true
	}
	if sameAnswer {
		// A copy of a removal already carried out (a waiter that shared its
		// request): it reaches its waiter, not the cache, which may hold a
		// reload begun since. It invalidates nothing again.
		return d, true
	}
	if d != cache.Replace || !besidePage(r.Key) {
		store.Apply(r.Key, d, r.Answer.Payload, now)
	}
	if d == cache.Remove {
		// A removal is an invalidation: an older answer for another page
		// of the resource must not bring back what the server took away.
		s.Invalidate(r.Key)
		s.removed[res] = r.Flight
	}
	return d, true
}
