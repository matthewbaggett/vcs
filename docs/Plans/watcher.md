# Plan: One watcher polls for every `vcs` client

This plan answers [issue 233](https://git.grey.ooo/packages/vcs/issues/233). It makes no code
change.

## Answer

Keep the work in the client. Add one small background process, the watcher. It reads the forge
for every client that waits, and it shares one read between clients that ask for the same thing.
The client and the watcher are the same `vcs` binary.

```
 vcs pr events 12                            vcs watcher run
 (one for each agent)                        (one for each user)

 1. connects, starts the watcher if none  ─▶ Unix socket
 2. sends: host, repo, PR, token
                                             a tick finds the watches that are due
                                             reads the forge once for each watch key
                                         ◀─ sends a snapshot when it changes
 3. compares the snapshot with its place
 4. prints the event lines, saves its place
 5. exits on an event that needs action
```

## Who does what

| Job | Where |
|---|---|
| Verbs, lint, guard, git, output | Client |
| Events, trust rule, wake rule, place | Client |
| Conflict check with `git merge-tree` | Client |
| Timed reads of the forge | Watcher |
| Rate limit of each host and token | Watcher |

The watcher sends snapshots, not events. A snapshot holds the state of the pull request, the
checks, the head commit, the tip of the base branch, the comments, the reviews, and the people
who count. The client compares it with its place, as `vcs pr events` does today. So the event
lines of [pr-events.md](pr-events.md) do not change, and a new event kind needs no change to the
watcher unless it needs a new read.

The client checks for conflicts when the head or the base tip changes. The watcher runs no git.

## Start and stop

A client that finds no socket takes a lock file, starts `vcs watcher run` as a detached process,
and waits for the socket. The lock lets only one watcher run. The new watcher removes a socket
that a dead one left.

The watcher stops 10 minutes after the last client leaves. A client leaves when its connection
drops, so a killed agent leaves no watch behind.

| Verb | Job |
|---|---|
| `vcs watcher run` | Run the watcher in this terminal. A client uses the same verb to start it |
| `vcs watcher status` | Show each watch, its waiting clients, its last read, and the version |
| `vcs watcher stop` | Stop the watcher. Each client then polls by itself |

## The tick

The tick runs every 5 seconds and reads only the watches that are due. A watch is due each 30
seconds. The shortest `--interval` of its clients changes that.

- The watcher sends a conditional request when the forge gave an `ETag`. GitHub does not count an
  answer of "not modified" in the rate limit. A forge that sends no `ETag` gets a full read.
- When the forge asks the watcher to slow down, the watcher makes the
  interval of that host and token longer.
- A read that fails goes to each waiting client as an error line on standard error. The watch stays. A
  refused token ends the watch of that token.

## How the two sides talk

The transport is a Unix socket. Each message is one JSON object on one line.

| Message | From | Content |
|---|---|---|
| `hello` | Both | The protocol number and the version of the binary |
| `watch` | Client | Host kind, base address, repository, pull request, token, interval |
| `snapshot` | Watcher | The current snapshot. The first one comes at once |
| `error` | Watcher | A text for standard error, and whether the watch ended |
| `restart` | Watcher | The watcher stops now. Connect again |

D-Bus is not the transport. `vcs` ships for Linux, macOS, and Windows, and the session bus is a
Linux service that a container, an SSH shell, or a CI job often has not. A D-Bus signal for
desktop tools can come later as an extra output of the watcher.

## Who may connect

Only the user who runs the watcher.

- The socket is in `$XDG_RUNTIME_DIR/vcs/`, or in the user cache directory without that variable.
- The directory has mode 0700, and the socket has mode 0600.
- Before it sends a token, the client checks that the directory and the socket belong to its user.
- Windows 10 and later has Unix sockets. There the profile of the user protects the file.
- The watcher opens no network port.

A process of the same user can connect. It gets only what its own token can read, because the
token is part of the watch key.

## Tokens and projects

The client finds its token as it does for every verb, and sends it in `watch`. So the key of a
repository, `VCS_TOKEN`, and the tea login all work with no new rule.

- The watcher holds a token in memory only. It writes none to a file or a log.
- The watcher reads no token variable and no token store. It drops the token variables that it got
  from the process that started it.
- The watch key is the host, the repository, the pull request, and a hash of the token. Two
  projects, or two tokens, never share a snapshot.
- The watcher drops a token when the last client that uses it leaves.

## Versions

| Case | What happens |
|---|---|
| The binary on disk changes | The watcher sends `restart` and stops. A client starts the new one |
| A newer client finds an older watcher | The client asks it to stop, then starts its own |
| An older client finds a newer watcher with the same protocol number | The client uses it |
| An older client finds a different protocol number | The client polls by itself |

Windows cannot replace a program that runs. `vcs update` stops the watcher first.

## With no watcher

The watcher saves work, and no verb needs it. A client polls by itself, as it does today, when:

- it cannot start or reach the watcher, for example in a sandbox,
- the protocol numbers differ,
- the person sets `VCS_WATCHER=off`.

It says so in one line on standard error. When a watcher stops during a wait, the client tries to
connect one more time, then polls by itself.

## Webhooks

Forgejo and GitHub can both send webhooks. The first version does not take them. A webhook needs
a route from the forge to the machine, and a repository administrator to register it. GitHub
cannot reach a laptop with no public address or tunnel.

A later version can use a webhook as a hint only: it makes the watch due now. The snapshot path
stays the same.

## What survives a restart

The watcher keeps nothing on disk that it needs. Its log, `watcher.log`, holds no token.

The place of each reader stays in the git common directory, as `vcs pr events` keeps it now. After
a restart, each client connects again, and the first snapshot shows what changed.

Nothing reads the forge while no client waits. The next watch reports each new comment and review,
and the latest check state. It does not report a check result that a later one replaced.

## Not in this plan

- Verbs or git writes through the watcher.
- A watcher for more than one machine or user.
- An agent that the watcher starts by itself. An agent wakes when its own `vcs` command exits.
- A summary of unread events from a session hook.

## Build order

1. Split the poll of `vcs pr events` into a read step and a compare step. No behaviour changes.
2. Add `vcs watcher run`, `status`, and `stop`, with the socket, the lock, and the tick.
3. Make `vcs pr events` use the watcher, with its own poll as the fallback.
4. Make `vcs pr watch` use the watcher.

Each step gets tests with a fake server. Step 2 also tests two projects with two tokens, a killed
client, and a replaced binary.
