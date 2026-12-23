# The `vcs site gen` command

Build the documentation site. It reads the hand pages of <source> and the command tree, and writes plain HTML to <dir>.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs site gen <source> <dir>
```

## Output

One line for each file written.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs site gen docs/Site site
index.html
commands/pr-status.html
```

## Exit codes

- 0 built the site
- 1 a read or a write failed
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | check that the source has guide and reference folders, and that the directory is writable |
| ok | commit the changed files of the site with the code change |
| unavailable | none |
| usage | give a source and a directory, such as docs/Site site |
