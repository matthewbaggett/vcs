# The `vcs vale` command

Run Vale, the prose linter, with the flags and the output of the vale binary. Every argument goes to Vale unchanged, so the flag parser of vcs never sees it. It reads the `.vale.ini` of the project, as the binary does.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs vale [<flags>] [<files, directories, or text>...]
```

## Output

What Vale prints: the report on stdout, in the format of --output.

## Example

The output below is an example with made-up data, not a real run.

```text
$ echo "The thing was done by him." | vcs vale --ext=.md
 stdin.md
 1:15  warning  'was done' may be passive voice  ASD-STE100.Passive

✖ 0 errors, 1 warning and 0 suggestions in 1 file.
```

## Flags

| Flag | Meaning |
|---|---|
| `--config=<path>` | Use this .vale.ini. |
| `--output=<format>` | Print the report as CLI, JSON, or line, or from a template file. |
| `--ext=<ext>` | The extension to assume for a text on stdin, such as .md. |
| `--glob=<glob>` | Lint only the files that match. |
| `--no-wrap` | Do not wrap the lines of the CLI report. |
| `--minAlertLevel=<level>` | Show only findings at this level or higher. |
| `sync` | Download the packages named by the .vale.ini. |
| `ls-config` | Print the configuration that Vale resolved. |
| `--version` | Print the version of Vale. |

## Exit codes

- The exit code of Vale: 0 no error-level finding, 1 an error-level finding, 2 a runtime error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | none |
| ok | none |
| unavailable | none |
| usage | run vcs vale --help |
