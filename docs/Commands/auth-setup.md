# The `vcs auth setup` command

Find a token for each forge of the repository, test it with read calls, and copy it into the system keyring. It looks in the environment, the vcs store, tea, fj, gh, and the git credential helpers. With no token that works, it opens the page for the smallest token, reads a pasted token from a hidden prompt, and keeps it for this repository only. It says when a token reaches more than the repository. It never prints a token.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs auth setup [--yes] [--new] [--host-wide] [--host <host>] [--repo <owner/name>]
```

## Output

One row for each forge: the host, the source, and the result. The other lines go to standard error.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs auth setup
Use the token from tea config for git.example.com? [Y/n] y
Copied to the system keyring.
git.example.com	tea	ready as maria
```

## Flags

| Flag | Meaning |
|---|---|
| `--yes` | Take the first token that works, and ask nothing about it. |
| `--new` | Skip the found tokens, and paste a new one. |
| `--host-wide` | Keep a pasted token for every repository of the host, not for this repository only. |

## Exit codes

- 0 each forge has a token that works
- 1 a forge has no token that works, or a call failed
- 64 usage error
- 69 no forge here has a driver

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | stop and ask the user to run vcs auth setup in a terminal. Never ask for a token in chat |
| ok | none |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | run vcs auth setup, or add --yes to take a found token |
