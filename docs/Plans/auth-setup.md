# Plan: `vcs auth` finds or collects each token

This note designs issue #171. A person runs one command. After it, `vcs` has a token for each
forge of the repository.

## Verbs

| Verb | Job |
|---|---|
| `vcs auth setup` | Find a token for each forge, test it, and record the choice |
| `vcs auth status` | Show the token source of each forge, and test it |
| `vcs auth logout` | Forget the choice for one forge, and delete a token that `vcs` stored |

The build order plan already lists an `auth` noun. `logout` is there so that a person can undo
a setup.

## Which forges

`vcs` reads every remote of the repository, and keeps one entry for each host. `--host` names
one host and skips the remotes.

## Where `vcs` looks

For each host, `setup` looks in this order. It never prints a value.

| Source | How it reads |
|---|---|
| Environment | Forgejo and Gitea: `VCS_TOKEN`, then `FORGEJO_TOKEN_FILE`. GitHub: `GITHUB_TOKEN`, then `GH_TOKEN` |
| `vcs` store | A token that an earlier setup stored |
| `tea` config | The login of the host |
| `fj` keys file | The entry of the host |
| `gh` | `hosts.yml`, then the keyring entry `gh:<host>` of the active account. `vcs` never runs `gh` |
| Git credential helper | `git credential fill`, with each prompt turned off |

A token for one host never goes to another host. The GitHub variables apply to `github.com`
only, and the Forgejo variables never apply there. `VCS_TOKEN` names no host, so `setup` and
`status` send it to the home remote only.

`setup` shows each source that it finds, and asks before it takes one. With `--yes` it takes
the first good one and asks nothing.

## What a verb reads later

1. The environment, as now. It always wins.
2. The source that `setup` recorded for the host.
3. With no record, the `tea` config, as now.

The record is `auth.json` in the config directory. It holds the host and the source name. It
holds no token. For GitHub, a verb reads a file or a keyring only after `setup` recorded it.

## The test of a key

Each test is a read call. `setup` changes nothing on a forge.

| Forge | Test |
|---|---|
| GitHub, classic token | `GET /user`. The `X-OAuth-Scopes` header names each scope, so `setup` names each missing one |
| GitHub, fine-grained token | `GET /user` and `GET /repos/{owner}/{repo}`. A refusal names the area |
| Forgejo, Gitea | One `GET` for each scope area: user, repository, issue, and package |

A read call cannot prove a write scope on Forgejo. `setup` says so, and names the write scopes
that the verbs need.

## No key on the machine

1. `setup` prints the address of the token page and the scopes to tick.
2. It opens the address in the browser. With no browser, the printed address is enough. The
   address holds no token.
3. It reads the token from a hidden prompt, and tests it.
4. It stores the token.

For GitHub, the address opens the classic token page with the scopes already ticked.

With no terminal, `setup` asks nothing and opens nothing. It reports each host, and tells an
agent to stop and ask the user.

## Store

A found token stays in its source. Only a pasted token goes into the store:

- Linux: `secret-tool`, which reads the value on stdin.
- macOS: `security -i`, which reads the command on stdin.
- Otherwise, or when the keyring fails: a file with mode 0600 in the config directory.

No token is ever a command argument. `vcs` adds no Go module for this.

## Web session

After the tokens, `setup` offers `vcs session login` for a Forgejo or Gitea host, for
`ci rerun` and the board writes. The default answer is no.

## A missing token

When a call fails and `vcs` has no token for the host, or the server refuses the token, the
error names `vcs auth setup`.

## Code

| Part | Place |
|---|---|
| Sources, store, tests | `pkg/auth`, new |
| Verbs | `pkg/cli/auth.go`, new |
| Wiring | `cmd/vcs/main.go` |

## Still to decide

| Point | Recommendation |
|---|---|
| GitHub device flow, or a pasted token | Paste first. The device flow needs a registered OAuth app, which only the owner can make. The prefilled page leaves one button and one paste |
| Copy a found key, or read its source each time | Read the source each time. A rotated key keeps working, and no second copy of a secret exists |
| Keyring access | Call `secret-tool` and `security`. A Go keyring module adds downloads and dependencies |

## Tests

Each source gets a test with a fixture file or a fake command. The server tests use a local
test server. No test reads a real token file or a real keyring.
