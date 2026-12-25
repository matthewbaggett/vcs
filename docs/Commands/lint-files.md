# The `vcs lint files` command

Check files on disk with the prose checks of the project. A directory stands for the Markdown files in it. With no path, it checks the Markdown files that git tracks in the current directory.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs lint files [<path>...]
```

## Output

`vcs: lint files: ok (<n> file(s))`. Each finding goes to stderr, with its file, line, column, rule, and checker.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs lint files docs
vcs: lint files: ok (12 file(s))
```

## Exit codes

- 0 no finding, or no Markdown
- 1 vcs cannot read a path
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
| usage | give paths of files or directories, or no argument |
