# The `vcs lint allow` command

Add an exception to the `.vcs.toml` at the top of the work tree. A rule stops giving findings. Both checkers skip a word. The exception applies to each send and commit of the project.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs lint allow <rule or word>
```

## Output

`vcs: lint allow: added <entry> to <file>`, or a note that the file already has it.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs lint allow hostname
vcs: lint allow: added "hostname" to /work/repo/.vcs.toml. Commit that file
```

## Exit codes

- 0 the file has the entry
- 1 vcs cannot change the file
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
| usage | give one rule or one word |
