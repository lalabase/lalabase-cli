package launch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lalabase/lalabase-cli/internal/worker"
)

// C10: Enter on a file of the ticket opens it in the browser, on the
// core's file proxy, at an address built here from the profile's server
// and two checked ids. No string of a server's answer becomes an address.
// C12: a comment's file too; the word of the path comes from the file's
// kind, the client's own, never from an answer. N5: a message's file, whose
// door is below its message and its conversation: four checked ids.

const (
	fileOrg = "00000000-0000-4000-8000-000000000001"
	fileDoc = "00000000-0000-4000-8000-000000000002"
	// A conversation and a message in it.
	fileTalk = "00000000-0000-4000-8000-000000000005"
	filePost = "00000000-0000-4000-8000-000000000006"
)

// ticketFile is a file of the ticket with nothing else to it, messageFile one
// of a message of fileTalk.
var (
	ticketFile  = File{Kind: TicketFile, ID: fileDoc}
	messageFile = File{Kind: MessageFile, Post: filePost, ID: fileDoc}
)

func TestFileAddressIsBuiltFromTheServerAndTheIDs(t *testing.T) {
	for _, tc := range []struct{ server, want string }{
		{"https://app.example.com", "https://app.example.com/org/" + fileOrg + "/files/ticket_document/" + fileDoc},
		{"https://app.example.com/", "https://app.example.com/org/" + fileOrg + "/files/ticket_document/" + fileDoc},
		{"https://app.example.com:8443/base/", "https://app.example.com:8443/base/org/" + fileOrg + "/files/ticket_document/" + fileDoc},
		{"http://localhost:3000", "http://localhost:3000/org/" + fileOrg + "/files/ticket_document/" + fileDoc},
	} {
		got, ok := fileAddress(tc.server, Ticket{Org: fileOrg}, ticketFile)
		if !ok || got != tc.want {
			t.Fatalf("%s: %q, %v", tc.server, got, ok)
		}
	}
}

func TestACommentsFileHasItsOwnWordInTheAddress(t *testing.T) {
	for _, tc := range []struct{ server, want string }{
		{"https://app.example.com", "https://app.example.com/org/" + fileOrg + "/files/post_document/" + fileDoc},
		{"https://app.example.com:8443/base/", "https://app.example.com:8443/base/org/" + fileOrg + "/files/post_document/" + fileDoc},
		{"http://localhost:3000", "http://localhost:3000/org/" + fileOrg + "/files/post_document/" + fileDoc},
	} {
		got, ok := fileAddress(tc.server, Ticket{Org: fileOrg}, File{Kind: CommentFile, ID: fileDoc})
		if !ok || got != tc.want {
			t.Fatalf("%s: %q, %v", tc.server, got, ok)
		}
	}
}

// A message's file has no address of its own: it is reached below its message
// and its conversation, so the core asks who reads them first.
func TestAMessagesFileIsBelowItsMessageAndItsConversation(t *testing.T) {
	for _, tc := range []struct{ server, base string }{
		{"https://app.example.com", "https://app.example.com"},
		{"https://app.example.com:8443/base/", "https://app.example.com:8443/base"},
		{"http://localhost:3000", "http://localhost:3000"},
	} {
		want := tc.base + "/org/" + fileOrg + "/conversations/" + fileTalk + "/posts/" + filePost + "/files/" + fileDoc
		if got, ok := fileAddress(tc.server, Ticket{Org: fileOrg, ID: fileTalk}, messageFile); !ok || got != want {
			t.Fatalf("%s: %q, %v", tc.server, got, ok)
		}
	}
}

func TestFileAddressRefusesAKindItDoesNotKnow(t *testing.T) {
	for _, kind := range []FileKind{0, MessageFile + 1, 255} {
		if got, ok := fileAddress("https://app.example.com", Ticket{Org: fileOrg, ID: fileTalk}, File{Kind: kind, Post: filePost, ID: fileDoc}); ok {
			t.Fatalf("kind %d gave %q", kind, got)
		}
	}
}

func TestFileAddressRefuses(t *testing.T) {
	bad := []string{"", "a", "..", "../..", "a/b", "a%2fb", "a\nb", "a b", "a?b", "a#b", fileDoc + "/", fileDoc + "\n", " " + fileDoc, "-" + fileDoc[1:] + "/x"}
	for _, id := range bad {
		for _, kind := range []FileKind{TicketFile, CommentFile, MessageFile} {
			good := File{Kind: kind, Post: filePost, ID: fileDoc}
			if got, ok := fileAddress("https://app.example.com", Ticket{Org: fileOrg, ID: fileTalk}, File{Kind: kind, Post: filePost, ID: id}); ok {
				t.Fatalf("document %q gave %q", id, got)
			}
			if got, ok := fileAddress("https://app.example.com", Ticket{Org: id, ID: fileTalk}, good); ok {
				t.Fatalf("organisation %q gave %q", id, got)
			}
		}
		if got, ok := fileAddress("https://app.example.com", Ticket{Org: fileOrg, ID: id}, messageFile); ok {
			t.Fatalf("conversation %q gave %q", id, got)
		}
		if got, ok := fileAddress("https://app.example.com", Ticket{Org: fileOrg, ID: fileTalk}, File{Kind: MessageFile, Post: id, ID: fileDoc}); ok {
			t.Fatalf("message %q gave %q", id, got)
		}
	}
	for _, server := range []string{"", "file:///etc", "javascript:alert(1)", "ftp://example.com", "x-app://open", "example.com", "HTTPS://", "https://", "http://"} {
		for _, f := range []File{{Kind: CommentFile, ID: fileDoc}, messageFile} {
			if got, ok := fileAddress(server, Ticket{Org: fileOrg, ID: fileTalk}, f); ok {
				t.Fatalf("server %q gave %q", server, got)
			}
		}
	}
}

type openCall struct {
	path string
	args []string
}

// openLauncher is a launcher whose opener is a fake.
func openLauncher(t *testing.T, cfg Config, err error) (*Launcher, *[]openCall) {
	t.Helper()
	cfg.Supervisor = worker.New(t.Context())
	if cfg.Server == "" {
		cfg.Server = "https://app.example.com"
	}
	cfg.Token = "secret-token"
	l := New(cfg)
	calls := &[]openCall{}
	l.opener = func() (string, bool) { return "/bin/opener", true }
	l.runOpener = func(_ context.Context, path string, args []string) error {
		*calls = append(*calls, openCall{path, args})
		return err
	}
	return l, calls
}

func openDone(t *testing.T, l *Launcher, f File) Done {
	t.Helper()
	return openDoneFor(t, l, Ticket{Org: fileOrg, ID: "tid", Number: 4}, f)
}

// openDoneFor is openDone with the ticket, or the conversation, it is for.
func openDoneFor(t *testing.T, l *Launcher, ticket Ticket, f File) Done {
	t.Helper()
	done := make(chan Done, 1)
	go func() {
		d, _ := l.OpenFile(7, ticket, f)().(Done)
		done <- d
	}()
	select {
	case d := <-done:
		return d
	case <-time.After(10 * time.Second):
		t.Fatal("no answer")
	}
	return Done{}
}

func TestOpenFileStartsTheOpenerWithOneArgument(t *testing.T) {
	l, calls := openLauncher(t, Config{}, nil)
	d := openDone(t, l, File{Kind: TicketFile, ID: fileDoc, Name: "shot.png"})
	if d.Kind != FileOpened || d.Action != OpenFileAction || d.Ref != 7 || d.Detail != "shot.png" || d.Ticket.ID != "tid" {
		t.Fatalf("done = %+v", d)
	}
	want := "https://app.example.com/org/" + fileOrg + "/files/ticket_document/" + fileDoc
	if len(*calls) != 1 || (*calls)[0].path != "/bin/opener" || len((*calls)[0].args) != 1 || (*calls)[0].args[0] != want {
		t.Fatalf("calls = %+v", *calls)
	}
	if strings.Contains(strings.Join((*calls)[0].args, " "), "secret-token") {
		t.Fatal("the token is in the arguments")
	}
}

func TestOpenFileHandsTheOpenerACommentsFile(t *testing.T) {
	l, calls := openLauncher(t, Config{}, nil)
	d := openDone(t, l, File{Kind: CommentFile, ID: fileDoc, Name: "shot.png"})
	if d.Kind != FileOpened || d.Detail != "shot.png" {
		t.Fatalf("done = %+v", d)
	}
	want := "https://app.example.com/org/" + fileOrg + "/files/post_document/" + fileDoc
	if len(*calls) != 1 || len((*calls)[0].args) != 1 || (*calls)[0].args[0] != want {
		t.Fatalf("calls = %+v", *calls)
	}
	if strings.Contains((*calls)[0].args[0], "secret-token") {
		t.Fatal("the token is in the address")
	}
}

func TestOpenFileHandsTheOpenerAMessagesFile(t *testing.T) {
	l, calls := openLauncher(t, Config{}, nil)
	talk := Ticket{Org: fileOrg, ID: fileTalk}
	d := openDoneFor(t, l, talk, File{Kind: MessageFile, Post: filePost, ID: fileDoc, Name: "offer.pdf"})
	if d.Kind != FileOpened || d.Action != OpenFileAction || d.Ref != 7 || d.Detail != "offer.pdf" || d.Ticket != talk {
		t.Fatalf("done = %+v", d)
	}
	want := "https://app.example.com/org/" + fileOrg + "/conversations/" + fileTalk + "/posts/" + filePost + "/files/" + fileDoc
	if len(*calls) != 1 || (*calls)[0].path != "/bin/opener" || len((*calls)[0].args) != 1 || (*calls)[0].args[0] != want {
		t.Fatalf("calls = %+v", *calls)
	}
}

func TestOpenFileNameNeverReachesTheAddress(t *testing.T) {
	l, calls := openLauncher(t, Config{}, nil)
	openDone(t, l, File{Kind: TicketFile, ID: fileDoc, Name: "evil.command"})
	if strings.Contains((*calls)[0].args[0], "evil") {
		t.Fatalf("args = %v", (*calls)[0].args)
	}
}

func TestOpenFileWithABadIDStartsNothing(t *testing.T) {
	l, calls := openLauncher(t, Config{}, nil)
	// The conversation is a good one: the file's id alone is bad.
	talk := Ticket{Org: fileOrg, ID: fileTalk}
	for _, kind := range []FileKind{TicketFile, CommentFile, MessageFile} {
		if d := openDoneFor(t, l, talk, File{Kind: kind, Post: filePost, ID: "../x"}); d.Kind != NotHandedOver || d.Action != OpenFileAction {
			t.Fatalf("done = %+v", d)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("calls = %+v", *calls)
	}
}

func TestOpenFileWithoutAKnownKindStartsNothing(t *testing.T) {
	l, calls := openLauncher(t, Config{}, nil)
	for _, kind := range []FileKind{0, MessageFile + 1} {
		if d := openDone(t, l, File{Kind: kind, ID: fileDoc}); d.Kind != NotHandedOver {
			t.Fatalf("done = %+v", d)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("calls = %+v", *calls)
	}
}

func TestOpenFileOverSSHStartsNothing(t *testing.T) {
	l, calls := openLauncher(t, Config{Remote: true}, nil)
	if d := openDone(t, l, ticketFile); d.Kind != NoOpener {
		t.Fatalf("done = %+v", d)
	}
	if len(*calls) != 0 {
		t.Fatalf("calls = %+v", *calls)
	}
}

func TestOpenFileWithoutAnOpener(t *testing.T) {
	l, calls := openLauncher(t, Config{}, nil)
	l.opener = func() (string, bool) { return "", false }
	if d := openDone(t, l, ticketFile); d.Kind != NoOpener {
		t.Fatalf("done = %+v", d)
	}
	if len(*calls) != 0 {
		t.Fatalf("calls = %+v", *calls)
	}
}

func TestOpenFileWhoseOpenerFails(t *testing.T) {
	l, _ := openLauncher(t, Config{}, errors.New("exit status 1"))
	if d := openDone(t, l, ticketFile); d.Kind != OpenFailed {
		t.Fatalf("done = %+v", d)
	}
}

// A program that does not end in time may still have opened the browser
// (xdg-open waits for it where no desktop runs): that is no failure.
func TestOpenFileHasADeadline(t *testing.T) {
	l, _ := openLauncher(t, Config{}, nil)
	l.deadline = time.Millisecond
	l.runOpener = func(ctx context.Context, _ string, _ []string) error {
		<-ctx.Done()
		return ctx.Err()
	}
	if d := openDone(t, l, ticketFile); d.Kind != NoAnswer {
		t.Fatalf("done = %+v", d)
	}
}

func TestOpenFileEndedWithTheSession(t *testing.T) {
	l, _ := openLauncher(t, Config{}, nil)
	ctx, cancel := context.WithCancel(t.Context())
	l.cfg.Supervisor = worker.New(ctx)
	l.runOpener = func(ctx context.Context, _ string, _ []string) error {
		cancel()
		<-ctx.Done()
		return ctx.Err()
	}
	if d := l.openFile(1, Ticket{Org: fileOrg}, ticketFile); d.Kind != Canceled {
		t.Fatalf("done = %+v", d)
	}
}

func TestOpenerPathIsAbsolute(t *testing.T) {
	l := &Launcher{lookPath: func(string) (string, error) { return "relative/xdg-open", nil }}
	if path, ok := l.findOpener(); ok && !strings.HasPrefix(path, "/") {
		t.Fatalf("path = %q", path)
	}
}

// An opener that leaves the browser running behind it has done its work
// (xdg-open through gio, with no browser open yet): its output is nobody's,
// and no pipe may hold the answer back or be closed under the browser.
func TestAnOpenerThatLeavesAProgramBehindHasOpened(t *testing.T) {
	stub := filepath.Join(t.TempDir(), "opener")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nsleep 8 &\nexit 0\n"), 0o700); err != nil { //nolint:gosec // a test program
		t.Fatal(err)
	}
	l, _ := openLauncher(t, Config{}, nil)
	l.runOpener = New(l.cfg).runOpener
	l.opener = func() (string, bool) { return stub, true }
	if d := openDone(t, l, ticketFile); d.Kind != FileOpened {
		t.Fatalf("done = %+v", d)
	}
}
