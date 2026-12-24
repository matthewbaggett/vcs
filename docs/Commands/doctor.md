# The `vcs doctor` command

Check that a project forces its agents to use vcs. It reads the Claude Code settings of the user, the project, and the local file, merged. It reads mise.toml, hk.pkl, and the git hooks too. The deny list must block gh, fj, tea, and each git write verb. Git reads must stay open. A PreToolUse hook with the matcher Bash must run an executable vcs-guard.sh. No env value or permission rule may bypass a guard. The file mise.toml must pin vcs with rename_exe. The file hk.pkl must have a pre-commit lint step and a pre-push test step. The git hooks must exist in the checkout. It also reports which permission rule covers vcs pr merge and vcs pr tick --merge, each also after mise exec --. A rule in `permissions.deny` wins over one in `permissions.ask`, and that one wins over `permissions.allow`. With no rule it warns, because auto mode may refuse a merge. Only the person adds a permission rule. The command never edits a file and never calls the network. `vcs git commit` runs the settings checks too. There a needed fix is only a warning, and the commit goes on.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs doctor [<dir>] [--json] [--ci]
```

## Output

A header, then one line for each check: `[ok]`, `[warn]`, or `[FIX]` with the step to take. A warning does not change the exit code. With --json, an object with ok and a list of checks, each with a name, a status, and a message.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs doctor
VCS DOCTOR: 12 ok, 2 to fix.
  [ok]  deny-gh: gh is blocked
  [FIX] deny-fj: add to permissions.deny in .claude/settings.json: Bash(fj), Bash(fj *). Use vcs for every fj read and write
  [FIX] hk-pre-push: hk.pkl has no pre-push hook with a test step. Uncomment the pre-push hook in hk.pkl, and set a test command. Comments do not count
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print the report as JSON. |
| `--ci` | Print to standard error. Read no user settings, and expect no installed git hooks, because a CI checkout has neither. |

## Exit codes

- 0 every check is ok
- 1 at least one check needs a fix
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | make each change that a `[FIX]` line names, in the file it names, then run vcs doctor again. If the step needs the user, ask the user |
| ok | none |
| unavailable | none |
| usage | run vcs doctor from a project root, or give one directory |
