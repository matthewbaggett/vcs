# The `vcs watcher stop` command

Stop the watcher. With no watcher, it does nothing.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs watcher stop
```

## Output

One line: `ok`.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs watcher stop
ok
```

## Exit codes

- 0 stopped, or there was none
- 1 the watcher did not answer
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read what vcs printed |
| ok | none |
| unavailable | none |
| usage | run vcs watcher stop with no argument |
