# The vcs command

[![Release](https://img.shields.io/github/v/release/matthewbaggett/vcs?sort=semver)](https://github.com/matthewbaggett/vcs/releases/latest)

One Go command for Forgejo, Gitea, and GitHub. Read and change issues, pull requests, CI runs,
labels, milestones, boards, and time from one place, with the same exit codes on each forge.

`vcs` is one static binary. It needs no server and no runtime. `vcs pr watch` starts a small watcher
process on your machine, which stops when no command uses it. It checks each text it sends. After
each run it prints a short hint on stderr for an agent, so the agent knows what to do next.

## Language enforcement

`vcs` checks the words of each text before it sends the text. The check runs inside the binary.
It needs no Node, no Vale install, and no extra program on the path.

| Checker | What it finds | Runs |
|---|---|---|
| [lexi](https://git.grey.ooo/grey.ooo/lexi) | Insensitive words and profanity. lexi is a Go port of [alex](https://github.com/get-alex/alex) | On every send |
| [Vale](https://github.com/vale-cli/vale) | Prose that breaks the style rules, such as [ASD-STE100](https://www.asd-ste100.org/) | When the working directory holds a `.vale.ini` |
| Credit guard | An AI credit line in a commit message or a pull request body | On every send |
| Staged Markdown | The Vale findings of each staged `.md` file, read from the index | In `vcs git commit`, when the repo holds a `.vale.ini` |

A text with one finding goes nowhere. The verb exits 65 and prints each finding on stderr. A
checker that fails to run also exits 65, so a text that no checker saw never goes out. By default
there is no warning tier. A project can mark a style as advisory in `.vcs.yml`. An agent cannot skip
the check, because it runs inside the verb.

```bash
vcs issue create "Fix the thing" --body-file body.md   # exit 65 if the body has a finding
```

## What `vcs` builds on

| Project | What it does in `vcs` |
|---|---|
| [lexi](https://git.grey.ooo/grey.ooo/lexi) | The inclusive-language check. It matches alex 11.0.1 and reads the same `.alexrc` options, in JSON or YAML. The source is `git.grey.ooo/grey.ooo/lexi`, with a [GitHub mirror](https://github.com/matthewbaggett/lexi) |
| [Vale](https://github.com/matthewbaggett/vale), a fork of [vale-cli/vale](https://github.com/vale-cli/vale) | The style check. The fork adds a Go package that lints a string in process. `vcs` loads your `.vale.ini` |
| [goldmark](https://github.com/yuin/goldmark) | The Markdown renderer. `vcs site gen` builds the HTML pages of the site with it. It plays no part in the language check |
| [ASD-STE100](https://www.asd-ste100.org/) | The controlled-English standard. The Vale styles of a project turn its rules into checks |

The site holds [one section for each](site/dependencies.html). See also [Language
enforcement](site/language-enforcement.html).

## Install

Each release holds six binaries and one checksum file. A tagged release also holds each binary under
a name with no version, and `vcs_checksums.txt` for those. Get them from [the latest
release](https://github.com/matthewbaggett/vcs/releases/latest). [The changelog](CHANGELOG.md)
lists what each release adds.

| System | Chip | File |
|---|---|---|
| Linux | x86-64 | `vcs_<version>_linux_amd64` |
| Linux | Arm | `vcs_<version>_linux_arm64` |
| macOS | Intel | `vcs_<version>_darwin_amd64` |
| macOS | Apple silicon | `vcs_<version>_darwin_arm64` |
| Windows | x86-64 | `vcs_<version>_windows_amd64.exe` |
| Windows | Arm | `vcs_<version>_windows_arm64.exe` |

1. Download the binary for your system and `vcs_<version>_checksums.txt`.
2. Check the sum: `sha256sum --check --ignore-missing vcs_<version>_checksums.txt`. On macOS, use
   `shasum -a 256 -c` on the same file.
3. Run `chmod +x` on the file. Move it onto your `PATH` and name it `vcs`.
4. Run `vcs --version` to see the version.

To build it yourself, install the latest stable Go and run `go build ./cmd/vcs` in a checkout.

## Quick start

Run `vcs auth setup` inside a checkout. It finds a token that is on your machine, or it opens the
token page of your forge and stores the token that you paste. See
[auth setup](docs/Commands/auth-setup.md). Then run `vcs` inside the checkout. It reads the `origin` remote to find the host and the
repository. Pass `--host` and `--repo` to name them yourself.

```bash
vcs issue view 8                    # one issue, with its body and comments
vcs pr list --state all --limit 5   # the newest pull requests
vcs pr watch 12                     # wait for the checks of one pull request
vcs ci failed 12                    # the failed jobs of that pull request
vcs ci log <job-id> --tail 50       # the end of one job log
vcs board list                      # the project boards
```

A full change takes four steps:

```bash
vcs git branch create feature/my-change origin/main
vcs git commit -m "Add the thing"
vcs git push origin feature/my-change
vcs pr create "Add the thing" --head feature/my-change --body-file body.md --draft
```

## Commands

Every command has the form `vcs <noun> <verb> [arguments]`.

| Noun | Verbs |
|---|---|
| `pr` | `create`, `draft`, `ready`, `close`, `edit`, `merge`, `rebase`, `heal`, `tick`, `watch`, `events`, `list`, `status`, `statuses`, `bind`, `review`, `feedback list`, `feedback seen` |
| `issue` | `create`, `edit`, `list`, `view`, `timeline`, `newer`, `top` |
| `comment` | `add`, `list`, `edit`, `delete`, `reply` |
| `thread` | `resolve`, `unresolve` |
| `subscribe` | `subscribe`, `subscribe list`, `subscribe wait`, `unsubscribe` |
| `watcher` | `run`, `status`, `stop` |
| `ci` | `runs`, `jobs`, `log`, `failed`, `graph`, `artifacts`, `artifact get`, `rerun`, `watch`, `dispatch`, `notify` |
| `workflow` | `dispatch` |
| `runners` | `list` |
| `label` | `list`, `create`, `rename` |
| `milestone` | `list`, `view`, `create` |
| `board` | `list`, `view`, `add`, `move` |
| `release` | `list`, `view`, `create`, `edit`, `delete`, `upload`, `download` |
| `package` | `list`, `upload`, `delete` |
| `secret` | `list`, `set`, `delete` |
| `protection` | `list` |
| `time` | `add`, `list`, `total` |
| `stopwatch` | `start`, `stop`, `cancel`, `list`, `records`. On GitHub the timer and its record stay on this machine only, so others cannot see them |
| `git` | `branch`, `commit`, `push`, `pull`, `merge`, `rebase`, `stash` |
| `lint` | `text`, `files`, `staged`, `rules`, `why`, `allow` |
| `check` | `attribution`, `screenshots` |
| `hooks` | `check`, `detect`, `run` |
| `doctor`, `guard`, `help` | none |
| `attach` | upload files to an issue or a pull request |
| `session` | `login`, `import`, `status`, `logout` |
| `auth` | `setup`, `status`, `logout` |
| `update` | none. `vcs update` replaces the binary. See [update](docs/Commands/update.md) |
| `docs`, `site`, `version` | `docs gen`, `docs report`, `site gen`, and `version` |

Each verb has its own page in [docs/Commands](docs/Commands). Run a verb with no argument to see
its usage line.

## Forges

| Forge | Driver | Token variable |
|---|---|---|
| Forgejo | Forgejo | `VCS_TOKEN`, then the tea login for the host |
| Gitea | Forgejo | `VCS_TOKEN`, then the tea login for the host |
| GitHub | GitHub | `GITHUB_TOKEN`, then `GH_TOKEN` |

`VCS_TOKEN` goes only to a server that you chose, such as one with a `tea` login or one that
`VCS_HOST` names. A token variable wins. Next come the key of the repository, the key of its owner,
and the key of the host that `vcs auth setup` stored. Then comes the tea login. On GitHub, the token
of `gh` comes last.

`vcs` does not read a login of `gt`, the client that replaces `tea`. With only a `gt` login, set
`VCS_TOKEN` or run `vcs auth setup`.

Forgejo and Gitea share one driver, because their web interfaces match. `vcs` asks the host once
what forge it runs, and it saves the answer. A driver that lacks a call makes the verb exit 69.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | The command did its work. |
| 1 | The command ran and failed, or a check of a git verb failed. |
| 2 | `stopwatch list --check` found a running stopwatch. It means found, not failed. |
| 64 | Usage error. The arguments are wrong. |
| 65 | The text you gave fails the prose lint. `vcs` sends nothing. |
| 69 | No usable driver, or the driver does not have the call. Stop and ask. |
| 77 | The verb needs a web session, and there is none. Run `vcs session login`. |

`vcs pr watch` has its own codes. Code 0 means green. Code 1 means a failed check. Code 2 means a
conflict. Code 3 means a closed or merged pull request. Code 4 means a timeout. Code 5 means a
second watcher runs.

## Read more

| Page | What it holds |
|---|---|
| [Site](site/index.html) | The overview, install steps, and quick start |
| [Language enforcement](site/language-enforcement.html) | The checkers, the exit code, and the setup |
| [Dependencies](site/dependencies.html) | lexi, Vale, goldmark, and ASD-STE100 |
| [Commands](site/commands.html) | One page for each verb |
| [Exit codes](site/exit-codes.html) | The exit codes and the agent hints |
| [Configuration](site/configuration.html) | Each variable and the config directory |
| [Concepts](site/concepts.html) | The drivers, forge detection, and optional calls |
| [The plan](docs/Plans/vcs-go-cli.md) | Why the project exists, and the build order |
| [Thin scripts](docs/Plans/thin-scripts.md) | The state of the move from shell scripts to the binary |
| [Git verb differences](docs/Plans/git-verb-differences.md) | How the git verbs differ from plain git |

## Permissions for the Claude Code agent

`.claude/settings.json` holds the permission rules that this project asks of a Claude Code
session. The `allow` list stops the prompts for safe, routine commands. The `deny` list blocks
the commands that skip the checked scripts. A hook enforces the same rules in every permission
mode, so a rule here never replaces the hook.

| Group | Rules | Why it is safe |
|---|---|---|
| The `vcs` binary | `vcs *` | Every write to git or a forge goes through `vcs`. Its own checks and the vcs-guard hook run first. |
| Read-only git | `git status`, `log`, `diff`, `show`, `fetch`, `ls-files`, `rev-parse`, `blame`, `remote -v`, `worktree list` | None of them changes a branch or a file. |
| Go build and test | `go build`, `go vet`, `go test`, `go run ./cmd/vcs`, `go mod tidy`, `gofmt -l` | They build and check the project. `gofmt -l` only lists files. |
| The quality gate | `.claude/check-coverage.sh`, `.claude/check-coverage.test.sh`, `.claude/check-wiring.sh`, `lint-prose-quality.php`, `hk run`, `mise install`, `mise run` | They are the gate that runs before each commit. |
| Read-only search | `ls`, `wc`, `grep`, `rg` | They print text and change nothing. |
| Skills | `triage-loop`, `pr-patrol` | The session start hook asks for both. |

Bare `git` writes stay denied. That covers `commit`, `push`, `merge`, `rebase`, and each
`branch`, `switch`, and `checkout` form that makes or changes a branch. The same list denies `gh`,
`fj`, `tea`, every force-push, and `--no-verify`. Use `vcs git commit` and `vcs git push` instead.
Run `vcs doctor` to check the rules. See [Check the agent rules](#check-the-agent-rules).

Keep out of the `allow` list: `rm`, `curl`, `docker`, `sudo`, `chmod`, `find`, `sed -i`, and any
`git` write. Each one can change or delete data outside the project, or skip a check. A session
asks for them one at a time.

Put a rule that only suits one machine in `.claude/settings.local.json`. That file is not shared.

## Check the agent rules

`vcs doctor` checks that a project forces its agents to use `vcs`. Run it from the project root.
It reads the Claude Code settings of the user (`~/.claude/settings.json`), the project
(`.claude/settings.json`), and the local file (`.claude/settings.local.json`), merged. It reads
`mise.toml`, `hk.pkl`, and the git hooks too. It never edits a file, and it never calls the
network. A `[FIX]` line says which edit to make.

| Check | What must hold |
|---|---|
| `deny-gh`, `deny-fj`, `deny-tea`, `deny-gt` | `permissions.deny` blocks the tool, in the forms `Bash(<tool>)` and `Bash(<tool> *)`. `vcs` covers every read of the tool. The `gt` rule also blocks the `gt` command of Graphite |
| `deny-git-writes` | `permissions.deny` blocks `commit`, `push`, `merge`, `rebase`, each `branch` flag that deletes, moves, copies, or sets an upstream, `switch -c`, `checkout -b`, `--force`, and `--no-verify` |
| `git-reads-open` | No deny rule blocks `status`, `log`, `diff`, `show`, or `fetch` |
| `guard-hook-registered`, `guard-hook-file` | A `PreToolUse` hook with the matcher `Bash` runs `vcs-guard.sh`. The file exists and is executable |
| `no-bypass` | No `env` value turns a guard off, such as `AGENT_STANDARDS_BARE_GIT=allow`, and `disableAllHooks` is not set |
| `no-allow-conflict` | No `permissions.allow` rule matches a command that the deny list blocks |
| `merge-permission` | Which `permissions.deny`, `ask`, or `allow` rule covers `vcs pr merge` and `vcs pr tick --merge`, each also after `mise exec --`. With no rule it is a warning |
| `mise-pin` | `mise.toml` pins `"github:matthewbaggett/vcs"` with `rename_exe = "vcs"`. A pin below the version of this binary is a warning |
| `hk-pre-commit`, `hk-pre-push` | `hk.pkl` has a `pre-commit` hook with a lint step, and a `pre-push` hook with a test step. A step in a comment does not count |
| `git-hooks-path`, `git-hooks-installed` | `core.hooksPath` is unset, or its hooks run `hk`. `pre-commit` and `pre-push` exist in the hooks directory of the checkout, or as git config hooks that `git hook list` shows. `hk install` writes such entries |

```bash
vcs doctor                # one line for each check. Exit 1 when any check needs a fix
vcs doctor --json         # the same report as JSON
vcs doctor --ci           # print on stderr. Skip the user settings and the installed hooks
vcs doctor ../other-repo  # check another project
```

`vcs git commit` runs the settings checks as one more named check, `doctor`. A `[FIX]` in
those checks prints as a warning, and the commit goes on. A project with no `.claude/settings.json` skips the check. See
the [`vcs doctor` page](docs/Commands/doctor.md).

## Contributing

Open issues and pull requests on the canonical repository. The GitHub repository is a read-only
mirror, so never push to it.

- Name a branch `type/short-description`. Never commit to `main`.
- Turn on the git hooks once with `mise install` and `mise run hooks`. See [Git
  hooks](docs/Git-Hooks.md).
- Run the gate before each commit: `gofmt -l .` prints nothing, `go vet ./...`,
  `golangci-lint run ./...`, `go test ./...`, `.claude/check-coverage.sh` reaches 75%, and
  `.claude/check-wiring.sh --ci`. CI also scans for known faults, checks the changelog file, and
  lints the prose.
- Generated files stay generated. Rebuild them with `go run ./cmd/vcs docs gen docs/Commands` and
  `go run ./cmd/vcs site gen docs/Site site`.
- Write every Markdown file in ASD-STE100 Simplified Technical English. See [the contributing
  page](site/contributing.html).
