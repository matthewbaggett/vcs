# The `vcs unsubscribe` command

Stop the news of one item.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs unsubscribe pr <n> | issue <n> | branch <name> | repo
```

## Output

One line: `ok`.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs unsubscribe issue 30
ok
```

## Exit codes

- 0 dropped
- 1 there is no such item, or vcs cannot write the list
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run vcs subscribe list to see the items |
| ok | none |
| unavailable | none |
| usage | give pr <n>, issue <n>, branch <name>, or repo |
