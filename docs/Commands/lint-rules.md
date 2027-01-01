# The `vcs lint rules` command

List the rules that a send from this directory checks, and the file that sets each one. lexi has no list of each rule, so it shows as its two rule lists.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs lint rules [--json]
```

## Output

One row for each rule, tab-separated: checker, rule, level, file. The level is error, advisory, or allowed.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs lint rules
lexi	retext-equality	error	(built in)
vale	ASD-STE100.Passive	advisory	/work/repo/.vale.ini
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print one object on each line, with the names of the columns as fields. |

## Exit codes

- 0 printed the rows
- 1 vcs cannot read a config file
- 64 usage error
- 69 the prose linter cannot start

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the error, then run the command again |
| lint | fix each finding that vcs printed, then run the command again |
| ok | none |
| unavailable | stop and tell the user what the error says |
| usage | run vcs lint rules with no argument |
