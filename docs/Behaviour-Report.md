# Behaviour report of vcs

The report runs each offline verb on a fixed scenario. Paste the changes and the summary in a pull request, and attach the whole file for the output of each step.

## Summary

| Step | Command | Exit |
|---|---|---|
| Version | `vcs version` | 0 |
| Help of one verb | `vcs help version` | 0 |
| Branch create | `vcs git branch create fix/one` | 0 |
| Branch create, bad name | `vcs git branch create Bad_Name` | 1 |
| Branch create, no name | `vcs git branch create` | 64 |
| Commit | `vcs git commit -m 'Add a second line'` | 0 |
| Commit, hook bypass | `vcs git commit -m 'Add a third line' --no-verify` | 64 |
| Commit, credit line | `vcs git commit -m 'Add a third line\n\nCo-Authored-By: Claude <noreply@anthropic.com>'` | 65 |
| Commit, lexi finding | `vcs git commit -m 'His network looks good'` | 65 |
| Commit, no message | `vcs git commit` | 1 |
| Commit again | `vcs git commit -m 'Add a third line'` | 0 |
| Push, force | `vcs git push --force` | 64 |
| Push, hook bypass | `vcs git push --no-verify` | 64 |
| Push | `vcs git push` | 0 |
| Branch list | `vcs git branch list` | 0 |
| Rebase of a pushed branch | `vcs git rebase main` | 1 |
| Rebase, interactive | `vcs git rebase -i main` | 64 |
| Merge | `vcs git merge main` | 0 |
| Branch switch | `vcs git branch switch main` | 0 |
| Commit on main | `vcs git commit --allow-empty -m 'Add nothing'` | 1 |
| Merge on main | `vcs git merge fix/one` | 1 |
| Rebase on main | `vcs git rebase fix/one` | 1 |
| Branch delete of main | `vcs git branch delete main` | 1 |
| Branch create from origin/main | `vcs git branch create fix/local` | 0 |
| Rebase | `vcs git rebase main` | 0 |
| Merge, conflict | `vcs git merge main` | 1 |
| Merge, abort | `vcs git merge --abort` | 0 |
| Branch delete of the current branch | `vcs git branch delete fix/local` | 1 |
| Branch rename | `vcs git branch rename fix/local fix/renamed` | 0 |
| Branch delete | `vcs git branch delete fix/renamed --force` | 0 |
| Git -C of another folder | `vcs git -C <tmp>/work branch list` | 0 |
| Commit outside a repository | `vcs git commit -m 'Add nothing'` | 128 |
| Pr rebase, no number | `vcs pr rebase` | 64 |
| Pr rebase, no remote | `vcs pr rebase 7` | 1 |
| Board add, no card | `vcs board add 5` | 64 |
| Board move, no card | `vcs board move 5 Doing` | 64 |
| Session status, none | `vcs session status --host git.example.test` | 77 |
| Session login, no password | `vcs session login --host git.example.test` | 64 |
| Session import, no cookie | `vcs session import --host git.example.test` | 64 |
| Session logout | `vcs session logout --host git.example.test` | 0 |
| Session logout, none | `vcs session logout --host git.example.test` | 0 |
| Lexi, finding | `vcs lexi --stdin` | 1 |
| Lexi, clean | `vcs lexi --stdin` | 0 |
| Lexi, quiet | `vcs lexi --stdin -q` | 1 |
| Lexi, missing file | `vcs lexi no-such-file.md` | 1 |
| Alex, finding | `vcs alex --stdin` | 1 |
| Alex, clean | `vcs alex --stdin` | 0 |
| Vale, clean | `vcs vale --config=<tmp>/plain/.vale.ini --no-color --no-wrap --ext=.md --no-global` | 0 |
| Vale, finding | `vcs vale --config=<tmp>/plain/.vale.ini --no-color --no-wrap --ext=.md --no-global` | 1 |
| Vale, missing config | `vcs vale --config=<tmp>/plain/missing.ini --no-color --no-wrap --ext=.md -` | 2 |
| Commit with a vale config | `vcs git commit -m 'Add a vale file'` | 0 |

## Steps

### Version

Command: `vcs version`

Exit code: 0

```text
stdout:
dev-<sha>
```

### Help of one verb

Command: `vcs help version`

Exit code: 0

```text
stdout:
vcs version: Print the version.

  version                Print the release tag of this binary.

More: vcs help version <verb>.
```

### Branch create

Command: `vcs git branch create fix/one`

Exit code: 0

```text
stdout:
vcs: check branch-name: ok
stderr:
vcs: host=forgejo
Switched to a new branch 'fix/one'
```

### Branch create, bad name

Command: `vcs git branch create Bad_Name`

Exit code: 1

```text
stderr:
vcs: guard: branch "Bad_Name" does not match type/short-description. The types are feature, fix, docs, chore, refactor, test, ci, perf, build, revert
vcs: next: read the check or the git error that vcs printed
```

### Branch create, no name

Command: `vcs git branch create`

Exit code: 64

```text
stderr:
usage: vcs git [-C <dir>] branch create|switch|rename|delete|list <args>...
vcs: next: use create <name> [<start>], switch <name>, rename [<old>] <new> [--remote], delete <name> [--remote] [--force], or list
```

### Commit

Command: `vcs git commit -m 'Add a second line'`

Exit code: 0

```text
stdout:
vcs: check no-hook-bypass: ok
vcs: check not-default-branch: ok
vcs: check branch-name: ok
vcs: check attribution: ok
vcs: check prose: ok
vcs: check wiring: skipped (no check-wiring.sh)
vcs: check project: skipped (no scripts/vcs-checks.sh)
[fix/one <sha>] Add a second line
 1 file changed, 1 insertion(+)
stderr:
vcs: host=forgejo
vcs: next: run vcs git push to publish the branch
```

### Commit, hook bypass

Command: `vcs git commit -m 'Add a third line' --no-verify`

Exit code: 64

```text
stderr:
vcs: --no-verify skips the git hooks, which run the same steps as CI. Drop the flag and run the command again. If a hook fails, read what it reports and fix that. To run one hook alone: git hook run pre-commit
vcs: next: remove the flag that skips the hooks. Fix what the hook reports
```

### Commit, credit line

Command: `vcs git commit -m 'Add a third line\n\nCo-Authored-By: Claude <noreply@anthropic.com>'`

Exit code: 65

```text
stdout:
vcs: check no-hook-bypass: ok
vcs: check not-default-branch: ok
vcs: check branch-name: ok
stderr:
vcs: guard: the text has an AI credit line. Add none to a commit message or a pull request body. Delete that line from the commit message, then run the command again
vcs: next: fix each finding that vcs printed, then run the command again
```

### Commit, lexi finding

Command: `vcs git commit -m 'His network looks good'`

Exit code: 65

```text
stdout:
vcs: check no-hook-bypass: ok
vcs: check not-default-branch: ok
vcs: check branch-name: ok
vcs: check attribution: ok
stderr:
vcs: lint: lexi:1:1: `His` may be insensitive, when referring to a person, use `Their`, `Theirs`, `Them` instead (her-him)
vcs: lint: 1 finding(s). Nothing was sent
vcs: Rewrite the commit message with the fixes above, then run the command again.
vcs: next: fix each finding that vcs printed, then run the command again
```

### Commit, no message

Command: `vcs git commit`

Exit code: 1

```text
stdout:
vcs: check no-hook-bypass: ok
vcs: check not-default-branch: ok
vcs: check branch-name: ok
vcs: check attribution: skipped (no message in the arguments)
vcs: check prose: skipped (no message in the arguments)
vcs: check wiring: skipped (no check-wiring.sh)
vcs: check project: skipped (no scripts/vcs-checks.sh)
stderr:
vcs: host=forgejo
Aborting commit due to empty commit message.
vcs: git commit failed with exit 1. Read the output above before the next step.
vcs: next: read the check that failed, fix it, then run the command again
```

### Commit again

Command: `vcs git commit -m 'Add a third line'`

Exit code: 0

```text
stdout:
vcs: check no-hook-bypass: ok
vcs: check not-default-branch: ok
vcs: check branch-name: ok
vcs: check attribution: ok
vcs: check prose: ok
vcs: check wiring: skipped (no check-wiring.sh)
vcs: check project: skipped (no scripts/vcs-checks.sh)
[fix/one <sha>] Add a third line
 1 file changed, 1 insertion(+)
stderr:
vcs: host=forgejo
vcs: next: run vcs git push to publish the branch
```

### Push, force

Command: `vcs git push --force`

Exit code: 64

```text
stderr:
vcs: guard: never force-push. Update the pull request with new commits on top
vcs: next: never force-push. Add new commits on top instead
```

### Push, hook bypass

Command: `vcs git push --no-verify`

Exit code: 64

```text
stderr:
vcs: guard: never skip the hooks with --no-verify. Update the pull request with new commits on top
vcs: next: never force-push. Add new commits on top instead
```

### Push

Command: `vcs git push`

Exit code: 0

```text
stdout:
vcs: check no-force: ok
vcs: check wiring: skipped (no check-wiring.sh)
vcs: check project: skipped (no scripts/vcs-checks.sh)
branch 'fix/one' set up to track 'origin/fix/one'.
vcs: host=forgejo. Open the pull request: vcs pr create <title> --body-file <file> --draft, or open https://git.grey.ooo/example/demo/compare/main...fix/one
stderr:
vcs: host=forgejo
To <tmp>/remote.git
 * [new branch]      fix/one -> fix/one
vcs: next: open or update the pull request
```

### Branch list

Command: `vcs git branch list`

Exit code: 0

```text
stdout:
* fix/one <sha> [origin/fix/one] Add a third line
  main    <sha> Start the repo
```

### Rebase of a pushed branch

Command: `vcs git rebase main`

Exit code: 1

```text
stdout:
vcs: check no-hook-bypass: ok
vcs: check not-default-branch: ok
stderr:
vcs: origin already holds fix/one, and a rebase needs a force-push. Merge instead: vcs git merge origin/main
vcs: next: if origin holds the branch, run vcs git merge origin/main instead
```

### Rebase, interactive

Command: `vcs git rebase -i main`

Exit code: 64

```text
stdout:
vcs: check no-hook-bypass: ok
stderr:
vcs: nobody answers an editor, so a rebase cannot be interactive
vcs: next: give the git rebase arguments, without -i
```

### Merge

Command: `vcs git merge main`

Exit code: 0

```text
stdout:
vcs: check no-hook-bypass: ok
vcs: check not-default-branch: ok
vcs: check wiring: skipped (no check-wiring.sh)
vcs: check project: skipped (no scripts/vcs-checks.sh)
Already up to date.
stderr:
vcs: host=forgejo
```

### Branch switch

Command: `vcs git branch switch main`

Exit code: 0

```text
stderr:
vcs: host=forgejo
Switched to branch 'main'
```

### Commit on main

Command: `vcs git commit --allow-empty -m 'Add nothing'`

Exit code: 1

```text
stdout:
vcs: check no-hook-bypass: ok
stderr:
vcs: this commit would land on main. Work on a <type>/<short-description> branch: vcs git branch create feature/<desc>
vcs: next: read the check that failed, fix it, then run the command again
```

### Merge on main

Command: `vcs git merge fix/one`

Exit code: 1

```text
stdout:
vcs: check no-hook-bypass: ok
stderr:
vcs: this merge would land on main. Work on a <type>/<short-description> branch: vcs git branch create feature/<desc>
vcs: next: on a conflict, fix the files, run git add, then run vcs git merge --continue
```

### Rebase on main

Command: `vcs git rebase fix/one`

Exit code: 1

```text
stdout:
vcs: check no-hook-bypass: ok
stderr:
vcs: this rebase would land on main. Work on a <type>/<short-description> branch: vcs git branch create feature/<desc>
vcs: next: if origin holds the branch, run vcs git merge origin/main instead
```

### Branch delete of main

Command: `vcs git branch delete main`

Exit code: 1

```text
stderr:
vcs: never delete the default branch or the branch you are on
vcs: next: read the check or the git error that vcs printed
```

### Branch create from origin/main

Command: `vcs git branch create fix/local`

Exit code: 0

```text
stdout:
vcs: check branch-name: ok
stderr:
vcs: host=forgejo
Switched to a new branch 'fix/local'
```

### Rebase

Command: `vcs git rebase main`

Exit code: 0

```text
stdout:
vcs: check no-hook-bypass: ok
vcs: check not-default-branch: ok
vcs: check not-published: ok
vcs: check wiring: skipped (no check-wiring.sh)
vcs: check project: skipped (no scripts/vcs-checks.sh)
stderr:
vcs: host=forgejo
Rebasing (1/1)Successfully rebased and updated refs/heads/fix/local.
```

### Merge, conflict

Command: `vcs git merge main`

Exit code: 1

```text
stdout:
vcs: check no-hook-bypass: ok
vcs: check not-default-branch: ok
vcs: check wiring: skipped (no check-wiring.sh)
vcs: check project: skipped (no scripts/vcs-checks.sh)
Auto-merging other.txt
CONFLICT (content): Merge conflict in other.txt
Automatic merge failed; fix conflicts and then commit the result.
stderr:
vcs: host=forgejo
vcs: git merge failed with exit 1. Read the output above before the next step.
vcs: next: on a conflict, fix the files, run git add, then run vcs git merge --continue
```

### Merge, abort

Command: `vcs git merge --abort`

Exit code: 0

```text
stdout:
vcs: check no-hook-bypass: ok
stderr:
vcs: host=forgejo
```

### Branch delete of the current branch

Command: `vcs git branch delete fix/local`

Exit code: 1

```text
stderr:
vcs: never delete the default branch or the branch you are on
vcs: next: read the check or the git error that vcs printed
```

### Branch rename

Command: `vcs git branch rename fix/local fix/renamed`

Exit code: 0

```text
stdout:
vcs: check branch-name: ok
```

### Branch delete

Command: `vcs git branch delete fix/renamed --force`

Exit code: 0

```text
stdout:
Deleted branch fix/renamed (was <sha>).
```

### Git -C of another folder

Command: `vcs git -C <tmp>/work branch list`

Exit code: 0

```text
stdout:
  fix/one <sha> [origin/fix/one] Add a third line
* main    <sha> Change other on main
```

### Commit outside a repository

Command: `vcs git commit -m 'Add nothing'`

Exit code: 128

```text
stdout:
vcs: check no-hook-bypass: ok
vcs: check not-default-branch: ok
vcs: check branch-name: skipped (detached head)
vcs: check attribution: ok
vcs: check prose: ok
stderr:
fatal: not a git repository (or any of the parent directories): .git
vcs: git commit failed with exit 128. Read the output above before the next step.
vcs: next: run vcs git push to publish the branch
```

### Pr rebase, no number

Command: `vcs pr rebase`

Exit code: 64

```text
stderr:
usage: vcs pr rebase <n>
vcs: next: give the pull request number
```

### Pr rebase, no remote

Command: `vcs pr rebase 7`

Exit code: 1

```text
stderr:
vcs: no home remote. Pass --repo owner/name and --host. exit status 128
vcs: next: only a Renovate pull request has a rebase box. Check the number
```

### Board add, no card

Command: `vcs board add 5`

Exit code: 64

```text
stderr:
usage: vcs board add <board-id> <n>...
vcs: next: give the board id, then one or more numbers
```

### Board move, no card

Command: `vcs board move 5 Doing`

Exit code: 64

```text
stderr:
usage: vcs board move <board-id> <column> <n>...
vcs: next: give the board id, the column, then one or more numbers
```

### Session status, none

Command: `vcs session status --host git.example.test`

Exit code: 77

```text
stderr:
vcs: no good session for git.example.test. no session
vcs: next: stop and ask the user to run vcs session login, or vcs session import
```

### Session login, no password

Command: `vcs session login --host git.example.test`

Exit code: 64

```text
stderr:
vcs: give --user, and set VCS_PASSWORD
usage: vcs session login [--user <name>]
vcs: next: stop and ask the user to run this command. Never put a password in a command
```

### Session import, no cookie

Command: `vcs session import --host git.example.test`

Exit code: 64

```text
stderr:
usage: vcs session import < cookie-value
vcs: next: give the cookie value on standard input
```

### Session logout

Command: `vcs session logout --host git.example.test`

Exit code: 0

```text
stdout:
ok
```

### Session logout, none

Command: `vcs session logout --host git.example.test`

Exit code: 0

```text
stdout:
ok
```

### Lexi, finding

Command: `vcs lexi --stdin`

Exit code: 1

Standard input: `His network looks good`

```text
stderr:
<stdin>
  1:1-1:4  warning  `His` may be insensitive, when referring to a person, use `Their`, `Theirs`, `Them` instead  her-him  retext-equality

⚠ 1 warning
```

### Lexi, clean

Command: `vcs lexi --stdin`

Exit code: 0

Standard input: `The network looks good.`

```text
stderr:
<stdin>: no issues found
```

### Lexi, quiet

Command: `vcs lexi --stdin -q`

Exit code: 1

Standard input: `His network looks good`

```text
stderr:
<stdin>
  1:1-1:4  warning  `His` may be insensitive, when referring to a person, use `Their`, `Theirs`, `Them` instead  her-him  retext-equality

⚠ 1 warning
```

### Lexi, missing file

Command: `vcs lexi no-such-file.md`

Exit code: 1

```text
stderr:
no-such-file.md
  1:1  error  No such file or directory

✖ 1 error
```

### Alex, finding

Command: `vcs alex --stdin`

Exit code: 1

Standard input: `His network looks good`

```text
stderr:
<stdin>
  1:1-1:4  warning  `His` may be insensitive, when referring to a person, use `Their`, `Theirs`, `Them` instead  her-him  retext-equality

⚠ 1 warning
```

### Alex, clean

Command: `vcs alex --stdin`

Exit code: 0

Standard input: `The network looks good.`

```text
stderr:
<stdin>: no issues found
```

### Vale, clean

Command: `vcs vale --config=<tmp>/plain/.vale.ini --no-color --no-wrap --ext=.md --no-global`

Exit code: 0

Standard input: `A plain line.`

```text
stdout:
✔ 0 errors, 0 warnings and 0 suggestions in stdin.
```

### Vale, finding

Command: `vcs vale --config=<tmp>/plain/.vale.ini --no-color --no-wrap --ext=.md --no-global`

Exit code: 1

Standard input: `A foo line.`

```text
stdout:

 stdin.md
 1:3  error  Avoid the word foo.  Demo.Foo 

✖ 1 error, 0 warnings and 0 suggestions in stdin.
```

### Vale, missing config

Command: `vcs vale --config=<tmp>/plain/missing.ini --no-color --no-wrap --ext=.md -`

Exit code: 2

Standard input: `A plain line.`

```text
stderr:
E100 [--config] Runtime error

path '<tmp>/plain/missing.ini' does not exist

Execution stopped with code 2.
```

### Commit with a vale config

Command: `vcs git commit -m 'Add a vale file'`

Exit code: 0

```text
stdout:
vcs: check no-hook-bypass: ok
vcs: check not-default-branch: ok
vcs: check branch-name: ok
vcs: check attribution: ok
vcs: check prose: ok
vcs: check wiring: skipped (no check-wiring.sh)
vcs: check project: skipped (no scripts/vcs-checks.sh)
[fix/one <sha>] Add a vale file
 1 file changed, 1 insertion(+)
 create mode 100644 vale.txt
stderr:
vcs: host=forgejo
vcs: next: run vcs git push to publish the branch
```

