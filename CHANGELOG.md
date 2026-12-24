# Changelog

What changes from version to version, for the people who use the client. Before 1.0 a new minor version (0.2.0) may change keys, files and commands; a patch (0.1.1) only fixes.

<!-- An entry is one line, however long: GitHub shows a line break in a release's text as one. scripts/release-notes takes the section of a version from here. -->

## Unreleased

- Install with Homebrew on macOS and Linux: `brew install lalabase/tap/lalabase`.

## v0.1.0

The first release: Lalabase from your terminal, on macOS and Linux.

It needs a Lalabase server and an access token. All of it works with **Lalabase 2026.12.2**, except the two things marked below, which need a newer server. An older server offers less: the client asks it what it can do and leaves out the rest.

### What it does

- **Notifications and messages of all your organisations**, with what is unread in each. `r` marks a notification as read.
- **Tickets:** list, search and group by status, read with comments and attachments, find a word in a ticket and all its comments, write a comment (`k`), book time for today (`b`).
- **Claude Code beside the ticket:** `x` starts it with the ticket as its task, in the folder you chose for the project. The client shows which agents work, wait for you or are done, and takes you back to one.
- **Conversations:** read, answer in a field that is always there, open the files of a message in the browser (needs a server newer than 2026.12.2).
- **Meetings:** summary, notes and transcript, with a search over all of it. An organisation without meetings says so in the list (needs a server newer than 2026.12.2).
- **People** of all your organisations in one list, with a card for each.
- `w` opens the ticket, meeting or conversation in the browser.

### Good to know

- An agent started with `x` gets your token with all its rights. Use a read-only token if it should change nothing.
- You cannot create a ticket or change its status, title or assignee yet, and there is no output for scripts.
- The programs are not signed by Apple. One downloaded with `curl` runs; the README says what to do with one from the browser.
