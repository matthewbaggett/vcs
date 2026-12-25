# The `vcs lint staged` command

Check what `vcs git commit` checks in the index: the staged Markdown, with Vale. It needs a `.vale.ini` at the top of the work tree.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs lint staged
```

## Output

The `vcs: check staged-markdown` line of a commit. Each finding goes to stderr.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs lint staged
vcs: check staged-markdown: ok (2 file(s))
```

## Exit codes

- 0 no finding, or nothing to check
- 1 not in a git work tree
- 64 usage error
- 65 a finding, or Vale cannot run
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
