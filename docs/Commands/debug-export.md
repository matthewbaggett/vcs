# The `vcs debug export` command

Print the records of the debug log as JSON lines, oldest first. The log keeps commands, requests, events, and faults, with no token and no secret value. A key from the vault encrypts the file, which is debug.vcslog in the config folder. With no vault, such as with a token from a variable or a tea login only, vcs keeps nothing. It is on by default for the home Forgejo host of vcs. The --debug flag turns it on for one command, and --debug=false turns it off. The debug_hosts list in config.toml of the config folder names the hosts that log with no flag. An empty list turns that off. For a git, vale, or lexi command, put --debug before that word. Past 4 GiB the oldest records go. A record holds text of other people, so keep an export as private as your tokens.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs debug export [--since <time>] [--until <time>] [--session <id>] [--kind <kind>]
```

## Output

One JSON object on each line, with time, kind, session, project, and branch, then the fields of the kind.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs debug export --since 24h --kind command
{"time":"2026-01-02T03:04:05Z","kind":"command","project":"packages/vcs","branch":"main","args":["pr","status","7"],"exit":0,"agent":"agent","ms":412}
```

## Flags

| Flag | Meaning |
|---|---|
| `--since <time>` | Keep records from this time on: a date, a full time such as 2026-01-02T03:04:05Z, or an age such as 24h. |
| `--until <time>` | Keep records before this time, in the same forms. |
| `--session <id>` | Keep the records of one session. |
| `--kind <kind>` | Keep one kind: command, request, event, news, forecast, or fault. |

## Exit codes

- 0 printed, or the log holds nothing
- 1 the log did not open
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read what vcs printed. See the log with vcs debug stats |
| ok | none |
| unavailable | none |
| usage | run vcs help debug export |
