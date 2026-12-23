# The `vcs auth logout` command

Forget the source that setup recorded for one host, and delete a token that vcs stored. A token in another program stays there.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs auth logout [--host <host>]
```

## Output

`ok`.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs auth logout --host git.example.com
ok
```

## Exit codes

- 0 forgotten
- 1 there is no host, or a file cannot change
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | pass --host with the host to forget |
| ok | none |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | run vcs auth logout --host <host> |
