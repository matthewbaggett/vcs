# The `vcs git push` command

Push with the guard checks: never a force-push, never a hook bypass, never a delete of a ref, and never another name pushed to main. To delete a branch, use vcs git branch delete with --remote. With no arguments it pushes the current branch, and sets the upstream when the branch has none that carries its name. When hk.pkl declares a pre-push stage, vcs runs it first, and a bad step stops the push. vcs then tells git to skip its own pre-push hook, so that the check runs once. With no hk.pkl and no pre-push hook, vcs runs its common set: a secret scan of the added lines, and go test on the changed packages. Git keeps a hook that does not call hk. It also keeps the hk hook when the push sends more than the current branch. After a push, standard error names the command that watches the checks. It is vcs pr watch for a branch with an open pull request. It is vcs ci runs for any other branch.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs git [-C <dir>] push [<git push arguments>...]
```

## Output

The whole output of git push, after one line for each check.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs git push
vcs: check not-default-branch: ok
To forge.example:acme/app.git
 * [new branch]      fix/retry -> fix/retry
```

## Exit codes

- 0 pushed
- 1 a check or git failed
- 64 usage error, or a refused flag
- 65 a declared step did not pass
- 69 this build cannot run git, or a declared step cannot run

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the check or the git error that vcs printed. To fix a conflict, run vcs git merge origin/main, then push |
| lint | fix each finding that vcs printed, then run the command again |
| ok | for a new branch, run vcs pr create <title> --body-file <file> --draft. For an open pull request, run vcs pr watch <n> |
| unavailable | read what vcs printed. For a missing tool, run mise install. For a stopped container, run make up |
| usage | never force-push. Add new commits on top instead |
