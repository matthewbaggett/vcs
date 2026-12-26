# The `vcs git commit` command

Commit with the guard checks. It refuses a hook bypass, a commit on main, a bad branch name, and an AI credit line. The first commit of an empty repository may go on main. It runs the prose lint on the message. Then, when the repo has a .vale.ini and the index holds Markdown, it runs Vale on the staged .md files. It reads the index, not the working tree. Last, it runs the project's scripts/lint-branch-name.sh and the project checks. When hk.pkl declares a pre-commit or commit-msg stage, vcs runs it next, and a bad step stops the commit. vcs then tells git to skip its own commit hooks, so that each check runs once. Git keeps them when the message is not final, when git stages more files itself, or when a hook that does not call hk is in place. With no hk.pkl and no pre-commit hook, vcs runs its common set: ShellCheck, hadolint, actionlint, yamllint, gofmt, and go vet, each only for the files that need it. A check can be error, warn, or off under [checks] in .vcs.toml. Then it runs git commit. When the message is not final and no commit-msg hook is in place, vcs runs that stage on the message of the new commit. A leading -C <dir> works as it does for git.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs git [-C <dir>] commit <git commit arguments>...
```

## Output

The whole output of git commit, after one line for each check.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs git commit -m "Add the retry"
vcs: check not-default-branch: ok
vcs: check attribution: ok
[fix/retry 29a8b0f] Add the retry
 2 files changed, 18 insertions(+)
```

## Exit codes

- 0 committed
- 1 a check or git failed
- 64 usage error, or a refused flag
- 65 a bad message, a Vale finding in a staged .md file, no working Vale, or a declared step that did not pass
- 69 this build cannot run git, or a declared step cannot run

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the check that failed, fix it, then run the command again |
| lint | fix each finding that vcs printed, then run the command again |
| ok | run vcs git push to publish the branch |
| unavailable | read what vcs printed. For a missing tool, run mise install. For a stopped container, run make up |
| usage | remove the flag that skips the hooks. Fix what the hook reports |
