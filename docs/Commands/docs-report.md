# The `vcs docs report` command

Run each offline verb on a fixed scenario, in a throwaway git repository with a local remote. Print a Markdown report with the arguments, the exit code, and the output of each step. Give a baseline file, and the report starts with each change from that baseline: a new step, a removed step, a changed exit code, or changed output. With --write, the command saves the report as the new baseline and prints only its name. With --check, the exit code is 1 when the report differs from the baseline.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs docs report [<baseline>] [--write] [--check]
```

## Output

The report, in Markdown. With --write, one line that names the file.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs docs report docs/Behaviour-Report.md
# Behaviour report of vcs

## Changes from the baseline

- Changed exit code: commit, no message (64 to 1)

## Steps

### version

Command: `vcs version`

Exit code: 0
```

## Flags

| Flag | Meaning |
|---|---|
| `--write` | Save the report to the baseline file, as the accepted report. |
| `--check` | Exit 1 when the baseline differs from the report. |

## Exit codes

- 0 printed the report, or wrote the baseline
- 1 the scenario failed, a file failed, or --check found a change
- 64 usage error
- 69 this build cannot find its own file

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the error that vcs printed. With --check, read the changes at the top of the report |
| ok | paste the report in the pull request. If each change is on purpose, run vcs docs report <baseline> --write and commit the file |
| unavailable | run the vcs binary by its path |
| usage | give at most one baseline file. --write needs one |
