# The `vcs lint staged` command

Check the staged Markdown of the index. Vale runs when the top of the work tree has a `.vale.ini`, as in `vcs git commit`. The inclusive-language check runs too, and a commit does not run it on files.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs lint staged
```

## Output

`vcs: lint staged: ok (<n> file(s))`. Each finding goes to stderr, with its file, line, column, rule, and checker.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs lint staged
vcs: lint staged: ok (2 file(s))
```

## Exit codes

- 0 no finding, or nothing to check
- 1 not in a git work tree, or git cannot read the index
- 64 usage error
- 65 a finding, or a checker cannot run
- 69 this build cannot run git

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the error, then run the command again |
| lint | fix each finding that vcs printed, then run the command again |
| ok | none |
| unavailable | stop and tell the user what the error says |
| usage | run vcs lint staged with no argument |
