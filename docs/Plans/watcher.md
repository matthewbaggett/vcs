# Plan: One watcher follows each pull request for every `vcs` client

This plan answers [issue 233](https://git.grey.ooo/packages/vcs/issues/233) and the later
requirements of the owner. It makes no code change. The owner approved the design and the
[mockup](watcher-ui/mockup.html) on 2026-12-25.
The owner approved the later changes on the same day: requests through the watcher, the
forecast, the debug log, and the new page layout.

## Answer

Keep the work of each verb in the client. Add one background process, the watcher. The owner
calls it the server. It reads the forge, keeps a ledger of pull requests, and tells later
commands what changed. It is the same `vcs` binary as the client.

```
 agent ── vcs <verb> ───┐                    ┌── web page (loopback, reads only)
 agent ── vcs pr events ┤                    │
 agent ── vcs mcp ──────┴─▶ Unix socket ─▶ vcs watcher run ──▶ Forgejo, GitHub
          (clients)                          │
                                             └── encrypted store: tokens, ledger, job logs
```

| Piece | Issue | Build order |
|---|---|---|
| Split the events poll into a read step and a compare step | [275](https://git.grey.ooo/packages/vcs/issues/275) | 1 |
| Watcher, socket, tick, and the watch verbs | [276](https://git.grey.ooo/packages/vcs/issues/276) | 2 |
| Data store review and docs | [280](https://git.grey.ooo/packages/vcs/issues/280) | 3 |
| Password and key providers | [277](https://git.grey.ooo/packages/vcs/issues/277) | 4 |
| Ledger and news | [278](https://git.grey.ooo/packages/vcs/issues/278) | 5 |
| Job logs, size limit, and prune | [282](https://git.grey.ooo/packages/vcs/issues/282) | 5, with the ledger |
| Model Context Protocol (MCP) server | [279](https://git.grey.ooo/packages/vcs/issues/279) | 6 |
| Web page | [281](https://git.grey.ooo/packages/vcs/issues/281) | 7 |
| Merge order, blockers, and forecast | [285](https://git.grey.ooo/packages/vcs/issues/285) | 8 |
| Debug log | [287](https://git.grey.ooo/packages/vcs/issues/287) | 9 |

## Who does what

| Job | Where |
|---|---|
| Verbs, lint, guard, git, output | Client |
| What to send to the forge, and what the answer means | Client |
| Carry each forge request and its answer | Watcher |
| Conflict check with `git merge-tree` | Client |
| Timed reads of the forge | Watcher |
| Compare, trust rule, events | The same code in both |
| Ledger, rate limits, web page | Watcher |

For a client that waits, the watcher sends a snapshot of the pull request when it changes. The
client compares it with its place, as `vcs pr events` does today, so the lines of
[pr-events.md](pr-events.md) do not change. For the ledger, the watcher runs the same compare
code itself. The watcher runs no git.

## Start and stop

A client that finds no socket takes a lock file, starts `vcs watcher run` as a detached process,
and waits for the socket. The lock lets only one watcher run.

### Where the watcher runs

The watcher runs on the same machine as the first command that needs it, as the same user. It does
not stay a child of that command.

| Point | Value |
|---|---|
| Working folder | The home folder of the user, so that it holds no worktree open |
| Environment | `HOME`, `PATH`, the `XDG_` variables, `DBUS_SESSION_BUS_ADDRESS` for the keyring, and the proxy and certificate variables. No token and no agent variable |
| Start on Linux with systemd | `systemd-run --user`, as a unit of its own |
| Start elsewhere | A new session (`setsid`, or a detached process on Windows) |

A test on Linux on 2026-12-25 started processes from the shell of an agent in the desktop app:

- A process from `setsid` or `nohup` lived after the command ended.
- Both stayed in the unit of the app, which has `KillMode=control-group`. So systemd stops them
  when that unit stops.
- A unit from `systemd-run --user` sat outside the unit of the app, with the home folder and a
  small environment.

In a sandbox or a container, the watcher lives inside it, and ends with it. A client that cannot
start one polls by itself. No test ran on macOS, on Windows, or in a sandbox.

The watcher stops 10 minutes after both are true: no client connects, and the ledger holds no
open pull request. A client leaves when its connection drops.

| Verb | Job |
|---|---|
| `vcs watcher run` | Run the watcher in this terminal. A client uses the same verb to start it |
| `vcs watcher status` | Show each watch, ledger entry, client, last read, and the version |
| `vcs watcher stop` | Stop the watcher |
| `vcs watcher web` | Print a new link to the web page, and open it |

After a restart of the machine, the first `vcs` command starts the watcher again.

## Every request goes through the watcher

The client owns each exchange with the forge. It builds the request and reads the answer. The
watcher carries both. The owner added this on 2026-12-25.

| Part | Rule |
|---|---|
| Message | `call`: method, address, headers, and body. The watcher answers with status, headers, and body |
| Token | The client sends it as today. The watcher does not store it because of a `call` |
| Write | Sent once. The watcher never queues, repeats, or shares a write |
| Read | A read that the queue holds moves to the front, and each client gets the one answer |
| Rate limit | Each request counts, from each client |
| Record | The timeline keeps the method, address, status, duration, and bodies, with secrets removed |
| Lost connection during a write | The client reports an unknown result. It does not send the write again |
| No watcher | The client calls the forge itself |
| `git` push and fetch | Not carried. `git` talks to the forge itself |

A request with a secret value, for example `vcs secret set`, has no body in the record.

### Other programs can use the proxy later

The owner wants to think about this proxy for other programs.

| Option | What a program gets | Cost |
|---|---|---|
| A. Keep it private (recommended for now) | Nothing. Only `vcs` uses the socket | None |
| B. A documented `call` on the socket | Any program of the same user sends a request with its own token | The message becomes a public contract |
| C. A local HTTP proxy that adds the token | `curl` and scripts work with no token | Each local program can use the token of the user |

Option B shares the queue and the rate limit, and gives out no token. Option C needs a secret for
each program, a list of allowed forges, and writes off by default.

## The queue and the tick

The watcher keeps a queue of the reads that it plans to make. Each item says what to read, when,
and why: the state of a pull request, the state of a job, or the log of a job. The queue survives
a restart. `vcs watcher status` and the web page show it.

The queue holds one item for each read, so the watcher never reads the same thing twice. When an
agent asks for a read now, the watcher moves the planned item to the front of the queue. When that
read already runs, the agent waits for its result. Each client that waits gets the same answer, and
the next planned read counts from it. A front item still obeys the rate limit of its forge.

The tick runs every 5 seconds and takes only the items that are due. Clients share a read only with
the same token. For a running job, the watcher uses the times of
its earlier runs: it reads less often at the start, and more often near the expected end.

| State of a pull request | Read each |
|---|---|
| A client waits | 30 seconds, or the shortest `--interval` |
| Open in the ledger, no client waits | 5 minutes |
| No change for one day | 30 minutes |
| Merged or closed | Never |

The watcher sends a conditional request when the forge gave an `ETag`. When the forge asks it to
slow down, it reads less often.

## The ledger

The ledger holds each pull request, issue, and job that a session mentions. The watcher reads a
pull request until it merges or closes, and a job until it ends. It keeps a finished entry 7 more
days, for the web page. An entry holds the forge, the repository, the number, the name of its
token, the last snapshot, the last 200 events, and the sessions that subscribe.

## News for one session only

A session hears only about the items that it mentioned before. A session that works on one issue
hears nothing about a pull request that it never named.

A session mentions an item when its command names one number or branch, or creates the item. A
list, such as `pr list`, mentions nothing. A push mentions the branch, its pull request, and its
jobs. A number in the text of a comment does not count.

### Which session is which

The watcher gives each client a fingerprint of three parts:

| Part | Source |
|---|---|
| Project | The forge host and the repository |
| Worktree | The top folder of the checkout |
| Session | `VCS_SESSION`, else `CLAUDE_CODE_SESSION_ID` and `OPENCODE_SESSION_ID` together, else empty |

So two worktrees of one project are two sessions, and two agents in one worktree stay apart when
each has a session name. A plain shell still has an identity: its worktree. A new agent session in
a worktree starts with no subscriptions. A test on 2026-12-25 showed that a subagent of Claude Code gets the
same session ID as its parent, so the two share subscriptions in one worktree. A subagent with
its own worktree counts as a new session. `VCS_SESSION` sets a subagent apart. `vcs watcher status` and the web page show the fingerprint of each client.

| Verb | Job |
|---|---|
| `vcs news` | Print the unread news of this session |
| `vcs news --follow` | Stay up and print each new event |
| `vcs news --wake` | Wait, and exit at the first event that needs action |
| `vcs subscribe pr 12` | Add an item by hand. It also takes `issue`, `branch`, `repo`, and `job` |
| `vcs unsubscribe pr 12` | Stop the news of an item |
| `vcs subscribe list` | Show the subscriptions of this session |

`vcs subscribe` is the one way to ask for news, and `vcs news` reads it. Until the watcher runs,
`vcs subscribe wait` polls the forge from the client
([issue 309](https://git.grey.ooo/packages/vcs/issues/309)). The watcher then takes over the
polling, and the commands stay the same. `job` comes with the watcher.

A subscription list ends 7 days after the last command that used it. News holds no quoted text, so a
stranger cannot put words into the output of an unrelated command. Text from a person who does
not count makes no news.

## Agent mode

In agent mode, each command also prints two things on standard error:

- **News:** each unread event of the session, one time. At most 10 lines, then a count.
- **Status:** a state that blocks the work, each time until it ends. A locked store, a refused
  token, a used rate limit, a watcher that does not answer, and a red or conflicted pull request
  of the session.

### How `vcs` knows that an agent calls it

It takes the first signal of this list. The first two exist today.

| Order | Signal | Result |
|---|---|---|
| 1 | `--caller agent` or `--caller human` | As the flag says |
| 2 | `VCS_CALLER=agent` or `human` | As the variable says |
| 3 | `CLAUDECODE=1`, `CLAUDE_CODE_ENTRYPOINT`, `OPENCODE=1`, `AGENT=1`, or `AI_AGENT` | Agent. All but the first two are new in this list |
| 4 | Standard output is not a terminal | Agent |

OpenCode sets `OPENCODE=1`, `AGENT=1`, `AI_AGENT=opencode`, and `OPENCODE_SESSION_ID` for the
commands of its shell tool, after [its change 51975](https://github.com/anomalyco/opencode/pull/51975).
That change went into its `v2` branch on 2026-09-29. An older OpenCode can set less. No test ran
with OpenCode here.

A script also has no terminal. It gets no news, because it mentioned nothing under a session name.
An agent that `vcs` found by signal 3 or 4 gets one hint in each session: pass `--agent` for
JSON. The `vcs` skill says the same.

## Output modes

The default output is for a person. `--json` gives JSON on each verb that prints data: one object
on each line, with the names of the columns as fields. News and status come on standard error as
event lines of [pr-events.md](pr-events.md). Exit codes do not change.

`--agent` also turns on `--json`. A signal from the environment turns on agent mode, but keeps the
text output, so that a script or a skill that cuts the columns still works.

## Merge order and blockers

The watcher builds a tree of which pull request has to merge before which, from what it can see.
It marks each link as certain or as a guess.

| Link | Source | Mark |
|---|---|---|
| Stacked | The base branch of one pull request is the head branch of another | Certain |
| Declared | A dependency that the forge records, or `Depends on #12` in the body | Certain |
| Stacked commits | The head of one holds the head commit of another | Guess |
| Same files | Two open pull requests change the same file, so the second can get a conflict | Guess |

For each open pull request it also lists what it waits on, and who has the next move:

| Waits on | Who |
|---|---|
| A requested review | Each reviewer by name |
| Requested changes | The person who opened it, with the name of the reviewer |
| Approvals that the branch rule needs | The count, and the names that can approve |
| A comment with no reply | The person who opened it, or the person that the comment names |
| A red check or a conflict | The person who opened it |
| A running check | CI |
| Draft state | The person who opened it |
| Another pull request | Its own next move |

### When ready means merge

Some repositories hand a ready pull request to an automerger. When its checks pass and it has no
conflict, it merges with no further step. A project says so with `ready_means_merge = true` in
`.vcs.toml`. Then the tree marks the draft state as the last gate, and `vcs pr ready` in agent mode
says that the pull request can merge.

When the token cannot read the branch rule, the tree says that the needed approvals are unknown.

| Verb | Job |
|---|---|
| `vcs pr deps [<n>]` | Print the merge tree of the repository, or of one pull request |
| `vcs pr waiting [<n>]` | Print what each pull request waits on, and from whom |

Both verbs take `--json`, and both work with no watcher. The watcher reads a pull request that
blocks a followed one, at the slow rate. A session gets news about its own item only, such as
`#14 no longer waits on #12`. The web page shows the tree and the list.



The watcher downloads a job log before a person asks for it. It does this when a command of the
project starts a job or shows that the agent waits on one: `git push`, `ci dispatch`, `ci rerun`,
`pr watch`, `ci watch`, `ci runs`, or `ci jobs`.

- It queues the log of each such job for the moment the job ends, with red jobs first.
- It reads one log at a time from each forge, and tries again after a server timeout.
- `vcs ci log` takes a stored log from the watcher. With no stored log, it reads the forge.
- A log can hold a secret. So each log goes into the encrypted store, compressed first.

## The forecast

The first view of the page says what will block, what will conflict, and who works on what.

The watcher runs no git. So each command of a session reports these to it:

- the branch, and the pull request if one exists,
- the files with changes, with their line ranges, also before a commit,
- a `git merge-tree` trial of the branch with `main` and with each other branch in the clone.

| Mark | Source |
|---|---|
| Will conflict | A trial merge of two committed branches fails |
| Likely | Two sessions change the same lines, and one has not committed them |
| Watch | The same file, or a conflict that the forge reports |

The view also draws the next 60 minutes: when checks end, when a pull request can merge, when a
rate limit resets, and when a conflict starts. It takes these times from earlier runs, so each one
is an estimate.

Each forecast is also news. It goes to each session whose branch or pull request the forecast
names, and to no other session.

| Case | What the session gets |
|---|---|
| A new forecast | One `forecast` event: the mark, the other branch and session, the files, and what to do |
| The mark rises, such as Likely to Will conflict | The event again, with the new mark |
| The forecast no longer holds | A `forecast` event that says it cleared |
| A block that comes, such as a rate limit or a needed approval | One event, when it first appears |

An agent in agent mode reads it at the end of its next `vcs` command. An agent that wants it at
once keeps `vcs news --wait` running. The web page has one view for each session, with its news,
commands, files, and follows.

| Limit | Effect |
|---|---|
| A session that runs no `vcs` command | Its work is old. The view shows when the watcher last saw it |
| Work on another machine | Seen only after a push |
| Two changes that merge but break a test | Not predicted |

A file name stays on this machine, in the encrypted store.

## The debug log

The live view forgets. The debug log keeps what happened, so a person can study it later.

| Choice | Rule |
|---|---|
| Turn on | `--debug` on a command, or a host in `debug_hosts` of the user file |
| Default hosts | `git.grey.ooo`. So a project there logs with no flag |
| Turn off | `--debug=false`, or `debug_hosts = []` |
| File | `debug.vcslog`, next to `vcs.db` |
| Key | The store key, with its own label, as each bucket has |
| Format | A header, then frames. Each frame is one batch of JSON lines, compressed with gzip, then encrypted |
| Frame check | Each frame binds the file name and its own number, so a moved frame fails |
| Write | Append only. After a crash, the reader skips a cut last frame |
| Size | 4 GiB by default. Past it, the watcher copies the newer frames to a new file, with no decrypt |
| Locked store | The watcher holds 16 MiB in memory, then drops and counts the lost records |

Each record has a time, a kind, and the session, project, and branch.

| Kind | Content |
|---|---|
| `command` | Arguments, exit code, duration, agent kind |
| `request` | Method, address, status, duration, headers, and bodies |
| `event` | A change the watcher saw on the forge |
| `news` | What a session got, and when it read it |
| `forecast` | What the watcher predicted, and whether it happened |
| `fault` | Errors, rate limits, and restarts |

It removes tokens, cookies, `Authorization` headers, and secret values before the write. It never
holds a password. Bodies hold the text of other people, so the file is as private as the store.

| Verb | Job |
|---|---|
| `vcs debug export` | Print records as JSON lines, with filters for time, session, and kind |
| `vcs debug stats` | Print the size, the age, and the count of each kind |
| `vcs debug purge` | Remove the file, or the records before a date |

## Files on disk

| Today | Path | Content | Secret |
|---|---|---|---|
| Vault | `~/.config/vcs/secrets.vault`, and `.lock` | Tokens and web sessions | Encrypted |
| Vault key | System keyring, or `~/.local/share/vcs/keys/` | Key of the vault | Yes |
| Old tokens | `~/.config/vcs/tokens/`, `session.<host>.json` | Files of an earlier `vcs`. A token file stays until the next sign-in, and a session file until the next session write | **Readable** |
| Choice of token | `~/.config/vcs/auth.json`, and `.vcs-auth.json` in a clone | Which token a project uses | No |
| Forge kind | `~/.config/vcs/kind-<host>` | Forgejo, Gitea, or GitHub | No |
| Settings and timers | `~/.config/vcs/update.json`, `timers.json` | Update choice, running timers | No |
| Cache | `~/.cache/vcs/pushed.json`, `update.json` | Pushed commits, last update check | No |
| In the clone | `.git/events-<repo>-<n>.json`, `watch-pr-<n>.pid`, `feedback-seen.tsv` | Places and process numbers | No |

`vcs` also reads, and does not write, the token files of `tea`, `fj`, and `gh`.

| This plan adds | Path | Content |
|---|---|---|
| Store | `~/.config/vcs/vcs.db` | Replaces the vault |
| Debug log | `~/.config/vcs/debug.vcslog` | See [the debug log](#the-debug-log) |
| Socket | `$XDG_RUNTIME_DIR/vcs/` | The watcher |

## One file for the store

One file, `vcs.db`, holds all that `vcs` keeps in secret. It is an embedded `bbolt` database in
pure Go.

| Bucket | Content | Writes |
|---|---|---|
| `secrets` | Tokens and web sessions | On sign-in and sign-out |
| `ledger` | Ledger, queue, subscriptions | In batches |
| `history` | Past requests and answers | In batches |
| `logs` | Job logs, compressed | One time for each log |

- Each value has its own encryption, so a change encrypts that value only. The name of each record
  is a keyed hash, so a name shows no repository.
- The watcher holds the changes in memory. It commits them every 30 seconds, after 100 changes,
  and when it stops. A new ledger entry and a merge commit at once.
- The watcher opens the file, commits, and closes it. So a client can read a token with no watcher.
- After a crash, the watcher reads the forge again, so news can repeat but does not get lost.
- A `bbolt` file does not get smaller. After a large prune, the watcher writes a new file and
  renames it over the old one.
- The first run moves `secrets.vault` into `vcs.db`, and removes it after `vcs.db` reads back.

One file has a cost: damage to it loses the tokens too, and each backup carries the logs. The other
way is a small secrets file and a separate cache file.

## The size limit and the prune

The logs and the database have a limit of 512 MiB by default. A person can change it. The prune
runs each hour, and when the store goes over the limit. It removes the least useful logs first:

1. logs of merged or closed pull requests,
2. logs that a newer run of the same job replaced,
3. logs of green jobs,
4. the logs that no command read for the longest time.

It keeps the red logs of the current head of an open pull request to the last. It removes no
token, no web session, and no open ledger entry.

## The data store and the password

Today each token and web session is in one file with Advanced Encryption Standard (AES) in Galois/Counter Mode (GCM). Its key is in the system
keyring, or else in a key file. No password opens it. This plan changes that decision of
[issue 242](https://git.grey.ooo/packages/vcs/issues/242).

| Key place | What it protects | After a restart |
|---|---|---|
| Password (recommended) | A stolen disk, a backup, a copy of the home directory | A person runs `vcs auth unlock` |
| Command that prints the password, such as a password manager | As the password, if the manager locks | As the manager does |
| System keyring | As the keyring does | Opens with the login |
| Key file | A copy of the config directory alone | Opens with no step |

- The password goes through Argon2id, with a random salt of 16 bytes. The store keeps the salt
  and the settings of the function, and the encryption checks them.
- `vcs auth setup` recommends a password, and `vcs auth status` warns without one.
- No argument and no environment variable carries the password.
- A new store version holds this. An older `vcs` already says that a newer one wrote the file.
- Each bucket uses its own key, made from the one store key.

With a password, the watcher holds the open key in memory, and gives a client the token that it
needs. So a person types the password one time. `vcs auth lock` drops the key. While the store
stays locked, a command says so and names `vcs auth unlock`. An agent stops there and asks the
person.

A password does not stop a program of the same user while the store is open. It can ask the
watcher, as it can ask an open keyring today.

## How the two sides talk

The transport is a Unix socket. Each message is one JSON object on one line.

| Message | From | Content |
|---|---|---|
| `hello` | Both | Protocol number, version, and for a client its folder, process, and kind of caller |
| `call` | Both | One forge request, and its answer |
| `watch` | Client | Host kind, base address, repository, pull request, token, interval |
| `mention` | Client | A pull request or a job for the ledger |
| `log` | Both | A stored job log |
| `subscribe`, `news` | Both | The items of a session, and their new events |
| `unlock`, `secret` | Client | Open the store, and ask for one token |
| `snapshot`, `error`, `restart` | Watcher | The state, a fault, or a request to connect again |

D-Bus is not the transport, because `vcs` also ships for macOS and Windows.

## Who may connect

Only the user who runs the watcher. The socket is in `$XDG_RUNTIME_DIR/vcs/`, or in the user
cache directory. The directory has mode 0700 and the socket has mode 0600. A client checks both
before it sends a token or a password.

## Tokens and projects

A client sends the token that it finds, as today. For a read with no client, the watcher takes
the token from the store by the name in the ledger entry. It keeps a token from a variable or
from the tea login in memory only. After a restart, such an entry waits for the next command of
its project.

The watcher reads no token variable of its own. The key of a shared read includes a hash of the
token, so two tokens never share a snapshot. The log holds no token and no password.

## The agent tool server

`vcs mcp` is an MCP server on standard input and output. The agent app starts it in the folder of
the project. It is a client like any other: it runs the verbs itself, with the same guard rules
and lint, and connects to the watcher through the socket. So MCP opens no network port.

- Each verb is one tool, with a mark for read or write. The app can then ask a person before a
  write.
- No tool takes a password or a token. The sign-in verbs are not tools.
- A deny rule of an agent app for shell commands does not cover these tools. The person adds
  a rule for each tool.

## The web page

The [mockup](watcher-ui/mockup.html) shows the proposed layout, parts, and colors in real markup.
Open the file in a browser. It shows example data.

The page starts with the watcher. The command line session that starts the watcher opens the page
in the default browser of the user.

- The watcher comes up first. The client opens the page when the socket answers.
- It opens no tab when a page already has a connection.
- With no display, for example over SSH or in a CI job, it prints the link on standard error.
- `web_open = false` in the user file turns this off. `vcs watcher web` prints a new link and
  opens it at any time.
- The watcher stops when it has nothing to follow, so a later start opens a tab again.

It shows each watch, ledger entry, job, client, rate
limit, and the log. Its charts and diagrams show these:

- who waits on what,
- events over time,
- job times,
- reads for each forge.


- It listens on `127.0.0.1` only, on a random port.
- The link holds a code that works one time. The page then keeps a cookie with `HttpOnly` and
  `SameSite=Strict`.
- It checks the `Host` and `Origin` of each request, so another web site cannot reach it.
- The page changes nothing. It takes no password, shows no token, and starts no action.
- It starts compact. A menu at the top gives a comfortable density.
- [Playwright tests](watcher-ui/ui.spec.js) check the mockup. The built page must pass them too.
- It shows forge text as text, and loads nothing from outside the binary.
- It follows the light or dark setting of the system with no action. A button can override that
  setting, and can give it back.

### The request queue and its timeline

The page shows the request queue as a debug tool:

- what comes next, with the time and the reason of each read,
- a timeline of requests that runs live by default. Its time controls stay hidden until a person
  opens them, and closing them returns to live,
- for each past request: its time, address, status, duration, the client that asked, and the
  answer.

Beside the queue, the page shows the rate limit of each forge and token:

| Source of the number | What the page says |
|---|---|
| The forge reports it in its response headers | The limit, the remaining count, and the reset time |
| The watcher detected it, from a refusal or a `Retry-After` header | The time of the refusal, and how long the watcher waits |
| Neither | The limit that the watcher puts on itself, marked as its own |

The watcher records each request in the database, with the answer compressed and encrypted. It
removes the `Authorization` and cookie headers, and the secret parts of a signed address, before
it writes. It keeps 24 hours of answers by default. The prune removes old answers before any job
log.



The words of the owner:

```text
this webui component should not be merged into main until it is complete. Do not unready it.
```

The web page does not go into `main` until the whole component is complete. Its pull request into
`main` is a draft and stays a draft. Smaller pull requests merge into the branch
`feature/web-ui`. Nobody merges it into `main` without the word of the owner.

## Versions

| Case | What happens |
|---|---|
| The binary on disk changes | The watcher sends `restart` and stops. A client starts the new one |
| A newer client finds an older watcher | The client asks it to stop, then starts its own |
| Same protocol number, older client | The client uses the watcher |
| Different protocol number, older client | The client works without the watcher |

A restart drops the open key, so the person unlocks the store again. `vcs update` stops the
watcher first.

## With no watcher

Each verb still works, and `vcs pr events` polls by itself. This happens in a sandbox, with a
different protocol number, or with `VCS_WATCHER=off`. There is no news then. With a password, the
client asks for it on a terminal, and fails without one.

## What survives a restart

The ledger and each place survive. The open key and the tokens from variables do not. A check
result that a later one replaced while no watcher ran does not appear.

## Webhooks

The first version takes none. A webhook needs a route to the machine and a repository
administrator. A later version can use one as a hint that makes a read due now.

## Not in this plan

- A watcher for more than one machine or user.
- An agent that the watcher starts by itself.
- Actions from the web page.

## Choices

| Choice | Decision |
|---|---|
| Password in `vcs auth setup` | Ask, with yes as the default answer. Do not require one |
| A stored token for a client of the same user | The watcher gives it. Else each command asks for the password |
| Forge requests | Through the watcher. The client owns them |
| The proxy for other programs | Open |
| Debug log | On for `git.grey.ooo`, off elsewhere, in its own file |
| MCP transport | Standard input and output |
| MCP tools | Each verb but sign-in and secrets, with merge |
| `--json` from an environment signal | No. Only `--json` or `--agent` change the output |
| Identity of a session | Project, worktree, and session name when one exists |
| One file or two | One file, `vcs.db` |
| Store size limit | 512 MiB |
| Which logs to download | Each job of a watched run, red jobs first |
| Charts and diagrams | Of the data of the watcher only |
| Links that are guesses | Show them, marked. They never block a merge |
| News from a blocker | Only as a change of your own item |
| Automerger | The project file declares it. `vcs` does not guess it |
| `Do not unready it` | The pull request of the web page stays a draft |
