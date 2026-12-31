# Plan: `vcs auth` finds or collects each token

This note designs issue #171. A person runs one command. After it, `vcs` has a token for each
forge of the repository.

## Verbs

| Verb | Job |
|---|---|
| `vcs auth setup` | Find or collect a token for each forge, test it, and keep it |
| `vcs auth status` | Show the token source of each forge, and test it |
| `vcs auth logout` | Delete the tokens that `vcs` stored for one host and this repository |

`vcs` reads every remote of the repository, and keeps one entry for each host. `--host` names
one host and skips the remotes.

## Decisions of the owner

| Point | Decision |
|---|---|
| GitHub login | Paste a token. No device flow |
| A found token | Copy it into the keyring |
| Keyring access | The `go-keyring` module |
| Scope of a key | A key can serve one repository. A file in the checkout, which git does not commit, points at it |
| Size of a token | Ask for the smallest token, and probe to see if it reaches more |
| A wider token | Warn, and offer to reuse it for the whole owner. The default is no |
| A found token that is wide | Take it after a yes, and name `--new` |

## Where `vcs` looks

For each host, `setup` looks in this order. It never prints a value.

| Source | How it reads |
|---|---|
| Environment | Forgejo and Gitea: `VCS_TOKEN`, then `FORGEJO_TOKEN_FILE`. GitHub: `GITHUB_TOKEN`, then `GH_TOKEN` |
| Key of this repository | The stored entry that `.vcs-auth.json` points at |
| Key of its owner | The stored entry `<host>/<owner>`, when `setup` stored one |
| `vcs` store | The host key that an earlier setup stored |
| `tea` config | The login of the host |
| `fj` keys file | The entry of the host |
| `gh` | `hosts.yml`, then the keyring entry `gh:<host>` of the active account. `vcs` never runs `gh` |
| Git credential helper | `git credential fill`, with each prompt turned off |

Every other command looks in the environment, the three stored keys, and then the `tea` config, or
on `github.com` in `gh`. It asks nothing.

A token for one host never goes to another host. The GitHub variables apply to `github.com`
only, and the Forgejo variables never apply there. `VCS_TOKEN` names no host, so `setup` and
`status` send it to the home remote only. `vcs` sends it only to a server that you chose, such as
one with a `tea` login or one that `VCS_HOST` names.

`setup` shows each source that it finds, and asks before it takes one. With `--yes` it takes
the first good one. It copies the token that it takes. A rotated token needs a new `setup`.

## What a verb reads later

1. The environment. It always wins.
2. The key of the repository.
3. The key of its owner.
4. The stored key of the host. `auth.json` in the config directory names each such owner and host.
5. The `tea` config.

## Keys of one repository

| Part | Value |
|---|---|
| Vault entry | `token/<host>/<owner>/<repo>` |
| Pointer file | `.vcs-auth.json` in the main checkout, so every worktree shares it |
| Content | The host and the entry name. Never a token |
| Git | `vcs` checks that git ignores the file. It adds it to `info/exclude`, and refuses to write otherwise |
| Trust | `vcs` honours a pointer only when it names the key of the same host and repository |

## No key on the machine

`setup` also does this with `--new`, which skips the found tokens.

1. It opens the token page in the browser, and prints the address. The address holds no token.
2. It says which repository to pick, and which scopes to give.
3. It reads the token from a hidden prompt, and tests it.
4. It keeps the token for this repository. With `--host-wide`, it keeps it for the host.

| Forge | Smallest token | Limit |
|---|---|---|
| GitHub | Fine-grained token. The address fills in the name, the owner, 90 days, and the permissions | No address can pick the repository. No classic token has a limit of one repository |
| Forgejo 15 and later | "Specific repositories" on the token page | Only the repository and issue scopes. No package verbs. No address can fill the form |
| Older Forgejo, Gitea | A token for the whole account | No narrower choice |

With `--host-wide`, the GitHub address opens the classic token page with `repo` and `workflow`
ticked.

With no terminal, `setup` asks nothing and opens nothing. It reports each host, and tells an
agent to stop and ask the user.

## The test of a key

Each test is a read call. `setup` changes nothing on a forge.

| Forge | Test |
|---|---|
| GitHub, classic token | `GET /user`. The `X-OAuth-Scopes` header names each scope, so `setup` names each missing one |
| GitHub, fine-grained token | The repository, its pull requests, issues, and runs. A refusal names the area |
| Forgejo, Gitea | One `GET` for each scope area: user, repository, issue, and package |

A read call cannot prove a write scope. `setup` says so, and names the scopes that the verbs
need.

## A token that reaches more

| Token | What `setup` says |
|---|---|
| GitHub classic | It reaches every repository of the account |
| Other | The count of other private repositories that it can list, and how many have another owner |

When a pasted token reaches other repositories of the same owner, `setup` offers to keep it for
the whole owner. The default is no. A found token is often wider than one repository: `setup`
takes it after a yes, and names `--new` for a narrow one.

Each token reads public repositories, so they show nothing. The list calls are
`/user/repos?visibility=private` on GitHub and `/repos/search?is_private=true` on Forgejo. A
run on a local Forgejo 17 proved the Forgejo call: a token for one repository shows no other
one, and a wide token shows each private one. No run has proved the GitHub call.

## Store

One encrypted file, `secrets.vault` in the config directory, holds each token and web session
(issue 242). The keyring holds the key of that file, through `go-keyring`. When the keyring fails,
a key file in the data directory of the user holds it. No token is ever a command argument.

## Web session

After the tokens, `setup` offers `vcs session login` for a Forgejo or Gitea host, for
`ci rerun` and the board writes. The default answer is no.

## A missing token

When a call fails and `vcs` has no token, or the server refuses the token, the error names
`vcs auth setup`.

## Code

| Part | Place |
|---|---|
| Sources, probe, store, pointer file | `pkg/auth` |
| Encrypted file and its key | `pkg/vault` |
| Verbs | `pkg/cli/auth.go` |
| Wiring | `cmd/vcs/main.go` |

## Tests

Each source gets a test with a fixture file or a fake. The server tests use a local test
server, and the pointer file tests use a real git checkout. No test reads a real token file or
the keyring of a person. The keyring test runs only with `VCS_KEYRING_TEST=1`, on a private
D-Bus session. The probe test of a real Forgejo runs only with `VCS_FORGEJO_API` and
`VCS_FORGEJO_TOKENS`, on a throwaway server.
