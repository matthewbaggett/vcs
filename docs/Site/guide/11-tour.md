# A tour of vcs

Read this page first if you do not know `vcs`. It says what the tool is, which problem it solves,
and how one command runs.

## The problem

A change goes through many steps. You make a branch, commit, push, open a pull request, wait for
the checks, answer the review, and merge. Each forge has its own tool for this, and each tool has
its own flags and output. Some tools lack a call that you need, such as a job log or a screenshot
on a pull request. Then people write shell scripts to fill the gap.

An agent has a harder time than a person. It guesses a flag, it reads a long output, and it
can send text that no person read.

## What vcs is

`vcs` is one program for Forgejo, Gitea, and GitHub. Each command has the form
`vcs <noun> <verb>`, such as `vcs pr create` or `vcs ci log`. The command is the same on each
forge. It is one static binary, and there is no server to install. See [client and
server](12-client-server.md) for the parts that talk to each other.

![A person, an agent, or a CI job runs vcs. vcs checks the words, branches, and hooks, then calls a driver for Forgejo, Gitea, or GitHub, or runs git in the checkout.](images/overview.svg)

| What you get | Meaning |
|---|---|
| One set of commands | The same noun and verb work on each forge that has the call |
| Checks before a send | Text with a finding does not leave your machine |
| Fixed exit codes | A script or an agent can act on the number |
| A next step | An agent reads one line that says what to do now |
| Plain output | Rows and lines that a script can read |

## How one command runs

`vcs` checks your arguments first. Then it checks each text that you send. Then it asks whether
the driver of your forge has the call. Only then does it talk to the forge or run git.

![A command passes the argument check, the text check, and the driver check in turn. A failed step exits 64, 65, or 69. Then the call runs, and an agent reads a next step.](images/one-command.svg)

| Exit code | Meaning |
|---|---|
| 0 | The command did its work |
| 1 | The command ran and failed |
| 64 | The arguments are wrong |
| 65 | The text has a finding, and `vcs` sent nothing |
| 69 | This forge lacks the call, or no driver serves the host |
| 77 | The command needs a web session, and there is none |

Some verbs add their own codes. See [Exit codes and hints](exit-codes.md).

## Which forge

You do not name the forge. `vcs` reads the `origin` remote of your checkout and finds the host and
the repository. It asks the host what forge it runs, and saves the answer. The flags `--host` and
`--repo` name them yourself.

![vcs reads the origin remote. The host github.com uses the GitHub driver. Else vcs asks for a Forgejo version, then a Gitea version. Both use the Forgejo driver. With no answer, vcs exits 69.](images/forge-detection.svg)

Forgejo and Gitea share one driver. GitHub Enterprise has no driver yet. Some calls exist on one
forge and not on another. The page of each command has a table of the forges that run it.

## Signing in

`vcs auth setup` finds a token on your machine, tests it, and keeps a copy. With no token, it
opens the token page of your forge, and you paste a new one. The verbs that have no token route use
a web session.

![vcs auth setup and vcs session login put a token or a web session into an encrypted vault. A key in the system keyring or in a key file opens the vault.](images/sign-in.svg)

A token in a variable, such as `VCS_TOKEN` or `GITHUB_TOKEN`, comes first. See [Concepts](40-concepts.md)
for the order of the sources and for the limits of the encryption.

## The features

| Area | What you can do | Read |
|---|---|---|
| Client and server | Which part runs where, and what each one does | [Client and server](12-client-server.md) |
| Git work | Branch, commit, push, merge, rebase, pull, stash, with checks | [Changes and checks](13-changes.md) |
| Pull requests | Open, edit, review, watch, merge, and sweep | [Changes and checks](13-changes.md) |
| CI | Read runs, jobs, logs, and artifacts. Restart or start a run | [Changes and checks](13-changes.md) |
| Waiting | Wake on a check, a comment, or a merge | [Changes and checks](13-changes.md) |
| Agent rules | Stop an agent from going past `vcs` | [Changes and checks](13-changes.md) |
| Tracker | Issues, comments, labels, milestones, boards, and time | [Issues and releases](14-tracker.md) |
| Releases | Releases, packages, secrets, and runners | [Issues and releases](14-tracker.md) |
| Text checks | Plain English and kind words on each send | [Language enforcement](15-language-enforcement.md) |

## Next

[Install the binary](20-install.md), then follow the [quickstart](30-quickstart.md).
