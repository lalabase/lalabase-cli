<h1 align="center">Lalabase CLI</h1>

<p align="center">
  <strong>Tickets, messages and meetings from Lalabase in your terminal, and Claude Code one key away.</strong>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux-lightgrey" alt="Platform: macOS and Linux">
  <a href="https://github.com/lalabase/lalabase"><img src="https://img.shields.io/badge/works%20with-Lalabase-blue" alt="Works with Lalabase"></a>
</p>

<p align="center">
  <img src="docs/images/interface.png" width="900" alt="The interface in three panes. On the left the organisations, each with its notifications, messages, tickets and meetings and the number of unread ones, and below them two running agents. In the middle the tickets of a project with their status. On the right the selected ticket with its description, comments and attachments; its agent is waiting for you.">
</p>

[Lalabase](https://github.com/lalabase/lalabase) is a self-hosted project tool
for software teams and their clients. `lalabase` is its full-screen client for
the terminal, made for developers: see what is new in all your organisations,
read a ticket, answer, book your time, and let
[Claude Code](https://claude.com/claude-code) work on it, without opening the
browser.

## What you can do

**See what waits for you.** The left pane lists your organisations and counts
what is unread in each. "All organisations" has one list of all your
notifications and one of all your messages.

**Work on tickets.** Move through a project's list and each ticket appears
beside it, with comments and attachments. Search the list or group it by
status, find a word in a ticket and all its comments, write a comment (`k`),
book time for today (`b`).

**Hand a ticket to Claude Code.** `x` starts Claude Code with the ticket as its
task, in the folder you chose for the project. You see which agents work, which
wait for you and which are done, in every organisation, and `x` takes you back
to one.

**Write messages.** Conversations open like a chat: what is new is marked, and
the field for your answer is always there. `Enter` sends.

<p align="center">
  <img src="docs/images/messages.png" width="900" alt="A conversation. On the left the list of conversations with their last message, on the right the open one: a line marks two new messages, one of them has a file, and in the field at the bottom an answer of two lines is being written.">
</p>

**Read meetings.** Summary, notes and transcript of every meeting in a project,
with a search over all of it.

**Look people up.** Everybody your organisations know in one list: function,
company, email, phone, notes and the last contact.

The pictures show the real program with invented data.

## What stays in the web app

The client covers the daily work, not all of Lalabase.

| | In the terminal | In the web app only |
|---|---|---|
| Tickets | read, comment, book time for today | create; change status, title, assignee; edit or delete a comment |
| Messages | read, answer | start a conversation, send files |
| Meetings, people | read | add, change |
| Files and pictures | names and sizes; `Enter` opens one in your browser | upload |
| Everything else | | boards, documents, reports, AI assistant, settings |

* **Plain text only** in comments (up to 10,000 characters) and messages (up to
  1,000).
* **No scripting yet.** It is an interactive program without JSON or plain
  output; in a pipe it stops with an error.
* **No offline mode.** Every start needs the server.
* **Claude Code only.** `x` starts no other agent.
* **No Windows.** Agents get a pane of their own in iTerm on macOS; elsewhere
  Claude Code takes over the terminal until it ends.

What you see also depends on your server's version and on your token. A key is
offered only where it works; with a read-only token `r`, `b`, `k` and the
message field are gone.

## Getting started

You need a Lalabase server and an access token you created there, and for `x`
also `claude` on your `PATH`. Everything but the files of a message works with
Lalabase 2026.12.2; an older server offers less.

**1. Install it.** With [Homebrew](https://brew.sh), on macOS and Linux:

```sh
brew install lalabase/tap/lalabase
```

Without it, take the program from a
[release](https://github.com/lalabase/lalabase-cli/releases): `darwin_arm64` (Mac
with an Apple chip), `darwin_amd64` (Mac with an Intel chip), `linux_amd64` or
`linux_arm64`. Put yours into the second line. `/usr/local/bin` can be any folder
on your `PATH`; on Linux the check is `sha256sum -c`.

```sh
version=v0.1.0
name=lalabase_${version}_darwin_arm64
base=https://github.com/lalabase/lalabase-cli/releases/download/$version
curl -fL -O "$base/$name.tar.gz" -O "$base/checksums.txt"
grep "$name" checksums.txt | shasum -a 256 -c
tar -xzf "$name.tar.gz"
mv "$name/lalabase" /usr/local/bin/
```

The programs are not signed by Apple. macOS blocks one your browser downloaded
until you run `xattr -d com.apple.quarantine` on it; one from Homebrew or `curl`
just runs.

With [Go 1.27](https://go.dev/dl/) or newer you can build it instead:

```sh
go install github.com/lalabase/lalabase-cli/cmd/lalabase@latest
```

**2. Connect it.** If Claude Code already knows your Lalabase server, take the
address and the token from there. The command shows what it finds and asks which
one to use:

```sh
lalabase auth import
```

Otherwise write `~/.config/lalabase/config.toml` yourself. It must be readable
by you alone (`chmod 600`, its folder `chmod 700`), or the client refuses it:

```toml
[profiles.default]
url = "https://lalabase.example.com"
token = "your-token"
```

**3. Run it.**

```sh
lalabase auth status    # who the token belongs to, what the server supports
lalabase                # open the interface
```

The terminal needs a UTF-8 locale and at least 50 columns by 12 rows. From 80
columns you get two panes, from 120 three.

**4. Tell it where your projects are,** so that `x` starts Claude Code in the
right folder. Without an entry it is the folder you started `lalabase` in. The
project's id is in its address in the web app:

```toml
[profiles.default.folders]
00000000-0000-4000-8000-000000000031 = "~/dev/webshop"
```

No server at hand? Try the interface with the
[stand-in server](docs/reference.md#trying-the-interface-without-a-server).

## Keys

You need not learn them: the line at the bottom always names the keys that work
right now.

| Everywhere | |
|---|---|
| `↑` `↓`, `Enter`, `Esc` | move, open, go back |
| `←` `→` | change the pane |
| `/`, then `n` `N` | search tickets, meetings or people; find in the open ticket or meeting |
| `[` `]` | previous and next page |
| `Tab` | next section of a ticket or a meeting |
| `R` | read again |
| `w` | open the page in the browser |
| `A` | go to the agents |
| `q` | quit |

| On a ticket | |
|---|---|
| `k` | write a comment |
| `b` | book time |
| `x` | start Claude Code, or go back to the ticket's agent |
| `d` | remove an agent |
| `e` | read a long text whole |
| `g` | in the list: group by status |

| On a notification | |
|---|---|
| `r` | mark it as read |
| `Enter`, then `o` | open its ticket |

In a conversation every letter is text, so its keys are others:

| In a conversation | |
|---|---|
| `Enter` | send |
| `Shift`+`Enter` or `Ctrl`+`J` | new line |
| `Esc` | back to the list; your text stays |
| `Tab` | next file, `Enter` opens it |
| `Ctrl`+`U` `Ctrl`+`D` | scroll by a page |
| `Ctrl`+`R` `Ctrl`+`O` | read again, open in the browser |

## Agents and your data

* **An agent has the rights of your token,** write access included. It is asked
  to treat the ticket as foreign text and to ask you before it changes
  anything. That is a request, not a boundary: for a boundary use a read-only
  token.
* **One server only.** The client talks to the server in your profile and to no
  other. An agent it starts sees that server and none of your other MCP
  servers.
* **Your token stays in files only you can read.** The client checks that, and
  refuses its files where it is not so.
* **Tickets and notifications are kept on disk for up to 24 hours,** so that they
  show at once. Messages, meetings and people are never written to disk.
* **Text from the server is cleaned** before it reaches your terminal, so no
  title or comment can send it control sequences.

## Documentation

* [Reference](docs/reference.md): every key, state, limit and file
* [Development](docs/development.md): how it is built and checked
* [Lalabase](https://github.com/lalabase/lalabase): the main project

## Status

Early: until 1.0 a new version may change keys, files and commands. What changed
is in the [changelog](CHANGELOG.md). Written in Go without cgo, on
[Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Lip Gloss](https://github.com/charmbracelet/lipgloss) and a few other
libraries, all under permissive licenses (see `go.mod`).

## License

MIT, see [LICENSE](LICENSE). Lalabase itself is AGPL-3.0.
