# Issues and releases

This page covers the work that is not a code change: the tracker, the time, and the files that you
publish.

## Issues and planning

| Noun | What you can do |
|---|---|
| `issue` | Create, edit, list, and view issues. Read the timeline of one. Find the newest numbers with `top` and `newer` |
| `comment` | Add, list, edit, and delete comments |
| `label` | List, create, and rename labels |
| `milestone` | List, view, and create milestones |
| `board` | List and view project boards. Add a card, and move it to a column |
| `attach` | Upload a file, such as a screenshot, and post it as a comment. Forgejo and Gitea only |

On Forgejo, `board add` and `board move` need a web session.

## Time

| Command | Job |
|---|---|
| `vcs time add <n> 1h25m` | Log time on an issue |
| `vcs time list`, `vcs time total` | Read the entries and the sum |
| `vcs stopwatch start <n>`, `stop <n>` | Time work as you do it |

Forgejo and Gitea run the timer on the server. One user has one timer there, so a start on a new
issue stops the old one. GitHub has no time tracking. There, `vcs` keeps the timer and its record
on your machine only, and others cannot see them.

## Releases and files

![vcs release create makes a draft release and uploads its files. The draft ends when the last upload ends. Then vcs release download gets the files.](images/release.svg)

| Noun | What you can do |
|---|---|
| `release` | Create, edit, delete, list, and view releases. Upload and download their files |
| `package` | Upload, list, and delete versions of a generic package. Forgejo and Gitea only |

`vcs release create` with files keeps the release as a draft until the last upload ends. A failed
upload leaves the draft. The download uses your token, and the token goes only to the forge.

## Repository setup

| Command | Job |
|---|---|
| `vcs secret set`, `list`, `delete` | Manage the secrets of CI. A value never comes from an argument |
| `vcs protection list` | Read the branch protection rules |
| `vcs runners list` | Read the CI runners |
| `vcs workflow dispatch` | Start a workflow |

## Keeping vcs current

`vcs update` replaces the binary with the newest release and compares the download with the
release checksums. A copy that a package manager installed stays as it is. `vcs version` shows the
version that you run.

## Next

Each verb has a page with its arguments, output, and exit codes. Start at
[the command list](commands.md).
