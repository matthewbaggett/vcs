# The `vcs auth setup` command

Find a token for each forge of the repository, test it with read calls, and keep it. vcs keeps each token and web session in one encrypted file, secrets.vault, in its config directory. No password opens it. The system keyring holds its key. A Linux session with no Secret Service has no keyring. Then the key goes to a file under ~/.local/share/vcs/keys. Any program of your user can then read the secrets. Setup asks before it stores a token that way, and --yes accepts. When a keyring answers later, run setup again to move the key there. It looks in the environment, the vcs store, tea, fj, gh, and the git credential helpers. When vcs holds no token for github.com, each command uses the token of gh. With no token that works, it goes through three steps: open the page for the smallest token, set what the token can do, and paste it at a hidden prompt. It keeps that token for this repository only. When a token reaches more than the repository, it says how to narrow it. It never prints a token.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs auth setup [--yes] [--new] [--host-wide] [--host <host>] [--repo <owner/name>]
```

## Output

One row for each forge: the host, the source, and the result. The other lines go to standard error.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs auth setup
Use the token from tea config for git.example.com? [Y/n] y
git.example.com	tea	ready as maria

Done. vcs has a token for git.example.com.
  Used for:    every repository of git.example.com
  Account:     maria
  Kept in:     the system keyring
  To undo:     vcs auth logout --host git.example.com
```

## Flags

| Flag | Meaning |
|---|---|
| `--yes` | Take the first token that works, and ask nothing about it. With no keyring, keep the key of the vault in a file. |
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
