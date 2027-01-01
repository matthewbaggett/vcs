# The `vcs watcher status` command

Show the watcher that runs.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs watcher status
```

## Output

One row for each fact, as name and value: version, protocol, pid, since, and clients. Then one row for each planned read: read, the time of the read or now, the address of the forge, the pull request, and the clients that wait.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs watcher status
version	v1.0.0
protocol	1
pid	4242
since	2026-01-02T03:04:05Z
clients	0
```

## Exit codes

- 0 the watcher runs
- 1 no watcher runs, or it did not answer
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | none |
| ok | none |
| unavailable | none |
| usage | run vcs watcher status with no argument |
