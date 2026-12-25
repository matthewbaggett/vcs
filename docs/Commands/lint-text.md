# The `vcs lint text` command

Check a title or a body from stdin, as a send would. It looks for an AI credit line, then runs the prose checks. It sends nothing.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs lint text
```

## Output

`vcs: lint text: ok`. Each finding goes to stderr.

## Example

The output below is an example with made-up data, not a real run.

```text
$ echo "The network looks good." | vcs lint text
vcs: lint text: ok
```

## Exit codes

- 0 no finding
- 1 vcs cannot read stdin
- 64 usage error
- 65 a finding, or a checker cannot run

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the error, then run the command again |
| lint | fix each finding that vcs printed, then run the command again |
| ok | none |
| unavailable | stop and tell the user what the error says |
| usage | give the text on stdin, and no argument |
