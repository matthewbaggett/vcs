# Aliases

A short form of a command runs the long form. Use the short form.
`vcs commit` is the recommended default for `vcs git commit`.

| Short form | Long form | Note |
|---|---|---|
| `vcs commit` | `vcs git commit` | The recommended default. Commit with the guard checks. |
| `vcs push` | `vcs git push` | Push with the guard checks. It refuses a force-push. |
| `vcs merge` | `vcs git merge` | Merge with the guard checks. |
| `vcs pull` | `vcs git pull` | Move the current branch forward to origin. |
| `vcs rebase` | `vcs git rebase` | Rebase with the guard checks. |
| `vcs branch` | `vcs git branch` | Make or list a branch, with the branch-name check. |

The list lives in `pkg/cli/aliases.go`. Add a row there and a row here.
