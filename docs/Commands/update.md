# The `vcs update` command

Replace this binary with the newest release. It compares the download with the release checksums, and puts it in place in one rename. A binary that mise or another package manager installed stays as it is. Once a day, other commands read https://api.github.com/repos/matthewbaggett/vcs/releases/latest and give a notice on standard error when a release is newer. That request sends the address and the User-Agent `vcs`, with no token. The daily check is off in CI, in a git script, in a development build, without a terminal on standard error, and with a value in VCS_NO_UPDATE_CHECK. The automatic update is off until you turn it on.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs update [--check] [--auto on|off] [--daily on|off]
```

## Output

One line that says what happened.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs update
Updated vcs from v0.0.15 to v0.0.16.
```

## Flags

| Flag | Meaning |
|---|---|
| `--check` | Say whether a release is newer. Change nothing. |
| `--auto on|off` | Turn the automatic update on or off. The daily check does the update. |
| `--daily on|off` | Turn the daily check on or off. |

## Exit codes

- 0 up to date, updated, or vcs saved the setting
- 1 the call failed, or this binary cannot update itself
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | tell the user what the message says. Do not change the binary by another route |
| ok | none |
| unavailable | none |
| usage | run vcs update --check |
