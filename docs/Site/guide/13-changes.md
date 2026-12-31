# Changes and checks

This page covers the path from a new branch to a merged pull request. The
[quickstart](30-quickstart.md) has the commands to type.

## The path of a change

![A change goes from branch to commit, push, draft pull request, and watch. A red check leads to the CI log and a new commit. A green check leads to ready, review, and merge.](images/change.svg)

## Git with checks

`vcs git` runs git after its own checks. It refuses a force-push and a hook bypass.

| Verb | What it adds |
|---|---|
| `vcs git branch` | Checks the `type/short-description` name. Starts from `origin/main` |
| `vcs git commit` | Refuses a commit on `main`, a bad branch name, and an AI credit line. Lints the message and the staged Markdown. Runs the project checks and hooks |
| `vcs git push` | Runs the `pre-push` checks first. Sets the upstream of a new branch. Names the command that watches the checks |
| `vcs git merge` | Refuses a merge on `main` |
| `vcs git rebase` | Refuses a branch that origin holds, because that needs a force-push |
| `vcs git pull` | Fast-forward only. It never makes a merge commit |
| `vcs git stash` | Needs a message. It prints the sha before it drops a stash |

The first commit of an empty repository can go on `main`.

`vcs git commit` and `vcs git push` read `hk.pkl` and run its stages. With no `hk.pkl` and no
git hook, they run a common set of checks. See `vcs hooks detect` for the checks that your project
declares.

## Pull requests

| Verb | Job |
|---|---|
| `vcs pr create` | Open a pull request, with `--draft` for work that is not complete |
| `vcs pr ready`, `draft`, `close`, `edit` | Change its state or text |
| `vcs pr status`, `list`, `statuses` | Read its state and checks |
| `vcs pr bind` | Find the pull request of a branch and print what a new session needs |
| `vcs pr review`, `vcs pr feedback list` | Post a review, or read what people wrote |
| `vcs comment reply`, `vcs thread resolve` | Answer inside a review thread, or close it |
| `vcs pr merge` | Merge. Run it only when the owner says so. It does not read the checks |
| `vcs pr tick` | Read each open pull request once and report what needs a person |
| `vcs pr heal` | Mark the pull requests that a worker fixes now |
| `vcs pr rebase` | Tick the rebase box of a Renovate pull request. Forgejo and Gitea only |

`vcs pr tick` prints one row for each pull request that needs attention. It merges the ready ones
only with `--merge`.

## Checks and runs

| Verb | Job |
|---|---|
| `vcs ci runs`, `jobs`, `graph` | List runs and jobs, or draw which job waited for which |
| `vcs ci failed`, `log` | Show the red jobs and the first error, then one log |
| `vcs ci watch` | Follow each run of one commit, with no pull request |
| `vcs ci rerun` | Restart a run. Forgejo and Gitea need a web session |
| `vcs ci dispatch` | Start a workflow by hand |
| `vcs ci artifacts`, `artifact get` | List and download the files of a run |
| `vcs ci notify` | In a CI job, open or close an issue from the result of a workflow |
| `vcs check attribution`, `screenshots` | In a CI job, fail a bad commit message or a visual change with no picture |

## Waiting

Do not write a loop that polls. Three commands wait for you, and each one returns when something
needs an action.

![vcs pr watch and vcs pr events share one background watcher, which reads the forge. vcs subscribe wait reads the forge for each item on its list.](images/waiting.svg)

| Command | Returns when |
|---|---|
| `vcs pr watch <n>` | The checks and the merge state settle. The codes are 0 green, 1 red, 2 conflict, 3 closed or merged, 4 timeout |
| `vcs pr events <n>` | A comment, a review, a check, a conflict, a merge, or a close needs action |
| `vcs subscribe wait` | One of the items that you added with `vcs subscribe` has news |

`pr watch` and `pr events` start the watcher when none runs. It stops after 10 minutes with no
client. Set `VCS_WATCHER=off` so that each command reads the forge itself. Text from a person with
no right to take an issue never wakes an agent alone. See [client and server](12-client-server.md)
for how the watcher works.

## Keeping an agent on the rails

An agent can try a raw `git push` or another tool. `vcs guard` is a check for that, made to run as a
Claude Code `PreToolUse` hook. It reads one tool call and refuses a write that goes past `vcs`.
`vcs doctor` checks that the settings and git hooks of a project hold this setup.

![vcs guard reads the tool call of an agent and refuses a write that goes past vcs. A call that passes runs, and a vcs verb runs its own checks. vcs doctor reads the settings.](images/guard.svg)

A call that `vcs guard` cannot read passes. The guard is one layer, and the checks inside each verb
are another. See [the agent session](35-agent-session.md) for the full loop.
