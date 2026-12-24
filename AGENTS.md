# AGENTS.md

Working notes for coding agents in this repository (Claude Code reads this
file through `CLAUDE.md`). The README is the project's front page,
`docs/reference.md` says what the program does in full, `docs/development.md`
how it is built; this file says how to change it
without repeating mistakes the reviews of C0 already found. What is done is
in `git log`.

The plans live in a private repository: `doc/cli_rest_plan.md`
(the current slices) and `doc/terminal_client_plan.md` (design and decisions);
the "As built" sections of finished slices are in
`doc/terminal_client_as_built.md`. Read the section of the slice you work on,
found with `grep -n '^##'`, not the whole file: these files are long, and so
is the reference.

## Check before every push

```sh
scripts/check
```

While working use `scripts/check fast`: `go test -short` from Go's cache runs
the packages a change reaches, without the pseudo-terminals, in seconds. Run
the full check once, before the push, not after every edit.

The CI runs the same plus a 20 s fuzz run of `internal/clean` and `go-licenses`
(see `docs/development.md`). The CI tests on Linux only: code behind
`//go:build darwin` (access lists, file locks, FIFOs, the terminal) is tested
on a Mac before every merge, by running the tests here.

## Map

| Package | Job |
|---|---|
| `cmd/lalabase` | commands; everything a command reads or writes goes through `Env` (tests pass their own) |
| `internal/transport` | REST `/api/v1` and MCP `/api/mcp`; every answer becomes one `Answer` with one `Class` (a REST error by its `code` since K0); REST writes with an `Idempotency-Key` (`Write`); the words of a refusal for showing alone (`RefusalText`, K6) |
| `internal/api` | one adapter per tool or REST reader, each with a `Spec` (`Newer`: fields a newer server sends, since K0); the generic REST write (`write`), `BookTime` its first caller (K6), `PostCommentREST` its second (K3a), the read mark and the reply of a conversation after them (N3, N4); since K1 the REST readers of the ticket view, each spec the tool's fields (under `data`), what they file in the tool's form; a comment's files beside the spec, read leniently (C12) |
| `internal/features` | which features a server has, from `tools/list` and input schemas, and since K0 the REST capabilities of `/api/v1/me` (REST way first, MCP the fallback); since K1 the ticket view's five features name theirs; a feature without a tool has the REST way alone (`time_book`, K6); `comment_plain` takes `posts.plain` first (K3a) |
| `internal/cache` | the decisions on an answer, from its class alone, the memory store they act on, and the journal of its changes the disk replays |
| `internal/diskcache` | the disk cache (C1e): one directory per profile, one lock per run, a replay of the journal, every file checked before it is an entry |
| `internal/privatefs` | the one threat model of the client's private files (the config, its lock, the disk cache, the launch files, the agents' files): owners, modes, the directory chain, macOS access lists, locks; the exclusive create and the bounded directory walk they share |
| `internal/queue` | the one queue every request goes through |
| `internal/gateway` | reads from the queue to the interface: one typed message per waiter, `Scope`, which checks a result before it is cached and (K1) stamps each ticket with its read's way (`Routes`), and the one write path (`Write`, K6's `BookTime` among its kinds, a comment by its ticket's `Way`, K3a, a reply with the message the person had seen, N4), which confirms a success only from the answer |
| `internal/worker` | the supervisor: the only place a goroutine is started, its panics become one fatal error |
| `internal/ui` | the root Bubble Tea model: owns every piece of state, issues reads through the gateway, builds the screen; `view/` renders it and knows nothing else, its colours in `palette.go`; the dialog (M1, `dialog.go`): a mode of its own, its target taken when it opens, its sending state; what a send does is its user's; the booking (K6, `book.go`): `b`, one operation per Enter, the time read again; the comment (K3a, `comment.go`): `k`, the large box, the draft in memory, what a post reads again; the people of all organisations (P1, `people.go`) and the card of one in the pane (P2, `person.go`), read only, in memory alone; `write.go`: what writes share, `placeWrite` the one reading of an answer to a write, and for a write on a ticket (`ticketWrites`) the lock per ticket and kind, the ends and their status line; the grouped list (C11, `groups.go`): one list per status beside the chronological one, its reads apart (`forGroup`); the messages (N1 to N5, N8): the list (`messages.go`), the conversation in the pane and its preview beside the list (`conversation.go`), its read mark (`conversation_read.go`), which `Update` asks for after every message, the state alone saying whether one is due, the field of the next message at its foot (N10, `composer.go`), which has the keys while the pane has the focus (`keyMode`), one text per conversation, and what a send of it does (`conversation_reply.go`), a `ticketWrites` whose ticket is the conversation, the ways into one from elsewhere (N5, `conversation_doors.go`), and its files (`conversation_files.go`): `Tab` marks one, `markedFile` the one answer to which file the mark and Enter mean; the walk through the comments and their files (C12, `ticket_pages.go`): `post` stays the comment, `selectedFile` the one answer to which file the mark and Enter mean, in both sections |
| `internal/textentry` | the buffer of an input field (M1): runes with a caret between two graphemes, a hard limit, everything through `clean.Draft`, lines wrapped and kept in sight; own code, no widget |
| `internal/present` | the display values the views take: opaque, cleaned once, a cast cannot forge one |
| `internal/uitext` | every text of the interface, in English, in one place |
| `internal/terminal` | the UTF-8 locale check before raw mode |
| `internal/inboxfixture` | the loopback stand-in for a server, built from the contract copy, the ticket view on both ways (K1: REST by default, `BeforeR1` the tools), a booking, a comment, a read mark and a reply over REST with state (K6, K3a, N3, N4), comments with files (C12), the people and their cards (P1, P2); `tools/inbox-fixture` serves it for a person |
| `tools/dialog-fixture` | the dialog on a person's terminal, without a server (M1) |
| `internal/profile` | server plus token; the config file, checked through `internal/privatefs` |
| `internal/safefile` | reading files the client does not control |
| `internal/claudecfg` | Lalabase entries in Claude Code's configuration, for `auth import` alone (the launch reads none of it since C7b) |
| `internal/launch` | Claude Code beside the ticket (C7, C7b) and the browser for a file of a ticket, a comment or a message (C10, C12, N5: an address built here, on the core's file proxy or below the message, its words from the file's kind, never from an answer) and for the page of a ticket, a meeting or a conversation (w: the same way, its words from the page's kind, a meeting's path in its answer not read): the folder, the server file's bytes, the arguments, the launch script, the typed line, the AppleScripts; the jump to an agent's pane and the start again through `--resume` (C9c); the only package that starts a child process |
| `internal/launchdir` | the launch files (C7b): one private directory per press beside the disk cache, its files created exclusively, old ones pruned |
| `internal/agents` | the agents x started (C9a): their directory beside the launch files, the launch record, the state `lalabase hook` writes, the reading every 500 ms, lost processes, the seen mark the client alone writes (C9b), the removal of an agent's files and the cleanup at every start (C9c), the lost mark the client writes and the settling after a start (C9c-3) |
| `internal/clean` | making foreign text safe for a terminal, and `Draft`, the one filter of what a person types or pastes |
| `internal/contract` | copy of the core's MCP contract; imported by tests only |
| `internal/sourceguard` | tests over the repository's own files |
| `tools/update-contract` | refreshes the contract copy from a core checkout |

## Rules (each one was a review finding at least once)

1. **Foreign text is cleaned where it is shown**, through `internal/clean`,
   in every mode. Titles, comments, names, file names and server error texts
   are foreign. The transport passes them on raw; cleaning twice or in the
   wrong place hides the one place that matters.
2. **Decide from the `Class`, never from the server's wording.** Unknown text
   from a server is a refusal, never "temporary". An older server (no machine
   field) is recognised only by its exact, complete texts, kept in the
   transport.
3. **One `Spec` is the rule** for feature detection, the runtime check of every
   answer and the contract test. Required fields are present and not null; a
   field that may be null carries `?`. An argument a newer server brings goes
   into `Spec.Optional` and is checked by the feature that sends it, so an
   older server keeps the base feature. Do not add a second check beside the
   spec.
4. **Writes:** an idempotency key from the person's action, refused before
   sending when missing. `Answer.Sent` decides a retry: when it is unclear
   whether the server acted, reload, do not resend. An answer to a write never
   drops the record.
5. **Every request goes through `internal/queue`**, also in `auth` commands.
   Every received 429 pauses, whatever became of its body. A job is retried
   at most once.
6. **One threat model per area, no exceptions.** For the client's own files
   (the config, its lock file, the disk cache, the launch files, the agents' files): another local user without
   root, held in `internal/privatefs` for all of them (`docs/reference.md`, "The
   config's way"). Round 4 of C0c added exceptions (sticky directories, links, root)
   and each one opened the next hole; round 5 replaced them with the one
   model. When a case seems to need an exception, check it against the
   model instead. A new file the client keeps goes through that package,
   not through a check of its own.
7. **Files the client does not control** are read through `internal/safefile`:
   regular file, opened without blocking, size limit, a larger file is an
   error, never cut.
8. **A profile is URL plus token, always together.** Agent commands never read
   the profile `default` or `LALABASE_TOKEN`.
9. **No invisible characters in the repository.** Write them as escapes or
   numbers (`"\u202e"`, `0x202e`). Writing a file can turn escapes into the
   characters themselves; `internal/sourceguard` catches it. A **new
   directory** with code must be added to the list in
   `internal/sourceguard/invisible_test.go`, or that test turns red.
10. **The contract copy is never edited by hand** (a checksum test refuses it).
    Refresh it with `go run ./tools/update-contract -core <core checkout> -ref origin/main`,
    then classify every new recorded case.
11. **Dependencies are permissive** (MIT, Apache-2.0, BSD, ISC, 0BSD), test
    dependencies included, and are named in the README. Before adding one,
    read its license and ask whether the standard library does it.
12. **Goroutines only through `worker.Supervisor.Start`** (the source guard
    allows `go` nowhere else in production code). The queue shares an
    answer, never a decoded value: every waiter decodes its own. A result is
    cached or shown only after `gateway.Scope.Receive` accepted it.
    Where the interface and its work reach, production code imports only
    from the guard's allowlist (`reachableImports`); a new import there is a
    decision about writing and goroutines, not a fix for a red guard. The
    five packages that keep the client's files (`internal/diskcache`,
    `internal/privatefs`, `internal/safefile`, `internal/launchdir`,
    `internal/agents`) have their file calls named one by one in
    `fileSystemImports`, the output and goroutine rules hold there too,
    and no other package gets those names. Neither the interface nor
    `internal/agents` has a clock of its own (a tick, a timer, a sleep but
    the hook's lock retries): they wake through the gateway's Events. Likewise `launchImports` names what `internal/launch`
    (`os/exec`) may use, the client's own packages included (it reads no
    file); a child process starts nowhere else. No dot imports
    anywhere. A function the standard library runs on a goroutine of
    its own (an httptrace hook, a dial, a TLS callback) is set only through
    transport's `onWire` wrappers (`foreignCallbackTypes` in the guard; its
    fields are read from the types, in all production code). They raise its
    panic again on the request's goroutine, under the supervisor.
13. **No cgo.** macOS calls go through `golang.org/x/sys` (see `acl_darwin.go`).
    Platform code is split by build tags: `_unix`, `_darwin`, `_other`.

## Tests

* Test first for every bug and every review finding: the test is red before
  the fix.
* Server answers are **replayed from the contract copy** (`replayCase`,
  `replayOlder` in `internal/api`, `replay` in `internal/transport`), not
  written by hand. A hand-written answer only for what the contract cannot
  hold (a broken body, a TLS error, a 429 window).
* Time in the queue comes from a fake clock (`internal/queue/queue_test.go`);
  every test with goroutines has a deadline, so a hang fails instead of
  holding the run.
* A test that cannot set up its case skips locally but **fails on the CI**
  (`os.Getenv("CI")`): a skip there passes without testing anything.
* A test goes into the file of its topic, never one named after a review
  (`internal/sourceguard` refuses that). New tests join the file that holds
  the behaviour they pin.
* Tests in `internal/ui` and the `TestPTY` tests run in parallel: a new one
  there starts with `t.Parallel()`, unless it changes process state (a
  serial test finishes before any parallel one goes on).
* Terminal output is asserted on bytes; the terminal is tested through a real
  pseudo-terminal (`github.com/creack/pty`). The dialog's own tests and
  `tools/dialog-fixture` start with one (`ui.WithDialog`); the source guard
  allows no opener in `cmd/` and `internal/` but `b` in `internal/ui/book.go`,
  `k` in `internal/ui/comment.go` and `d` on a waiting agent in
  `internal/ui/agents_remove.go` (`dialogCallers`), and a new one is a decision
  taken there.
* Ask "what change would this test miss?". A reviewer's mutation probes are
  run as given, not a selection of them.

## Slices

* A slice adds at most about 1,000 lines, tests included. The review rounds
  grew with the size: up to 500 lines took 0 to 2 rounds, the largest PRs 7
  and 9.
* A slice ends in something a person can press. Ground without a user gets
  built against guesses and draws findings about guesses; cut it thinner and
  bring the first user along.
* Its brief is the PR body: scope, threat model, what is out. A page, no more.

## Reviews: a budget by risk

Every review prompt names the area and carries this section. Set the budget
before the first round.

| Area | Budget |
|---|---|
| Security boundaries: `privatefs`, `safefile`, `clean`, `profile`, `transport`, `launch`, `agents`, the token, every write | rounds until no blocking finding is left |
| Everything else: `ui`, `view`, `uitext`, `present`, `textentry`, fixtures, tools | one round; a second only for a blocking finding of the first |

A diff that touches both gets the stricter budget for those files alone.

* **Blocking** means a concrete failing case (input, state, wrong result) a
  person meets in normal use, or lost data, a crash, a security hole. The rest
  goes into the plan's backlog, not into this PR: a rare character in a rare
  place, a wider terminal case, a nicer structure.
* A later round reviews the fixes of the round before, not the whole diff.
* From round 3 on, ask of each finding: a bug in this slice, or a new
  requirement? A new requirement goes into the next slice.
* When fixes keep adding special cases, stop and look for the missing rule
  (rule 6 above).

## Conventions

* Code comments, commits and PRs in English, plain words. Comments say why;
  package docs state the threat model where there is one.
* Commits: `feat: C1a ...`, `fix: review round N of #X, ...`, body as a list.
* Never commit on `main`; one branch per slice or fix. A second checkout lives
  beside this one as a worktree (`../lalabase-cli-<slice>`).
* Commits carry the GitHub noreply address (`git config user.email`), set in
  every new clone.
* A change a user notices adds one line under `## Unreleased` in `CHANGELOG.md`
  in the same PR. How a release is made: `docs/development.md`, "Release".
* A change in behaviour updates `docs/reference.md` in the same PR (the README
  too when it changes what the program can or cannot do), and after the merge
  the plan's "As built" section for the slice.
