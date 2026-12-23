# The `vcs auth status` command

Show which source gives the token of this repository on each forge, and test it with read calls. It never prints a token.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs auth status [--host <host>] [--repo <owner/name>]
```

## Output

One row for each forge: the host, the kind, the source, and the result.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs auth status
git.example.com	forgejo	tea	ready as maria
write access is not tested. The verbs need write:repository, write:issue, and write:package
```

## Exit codes

- 0 each forge has a token that works
- 1 a forge has no token that works, or a call failed
- 64 usage error
- 69 no forge here has a driver

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | stop and ask the user to run vcs auth setup |
| ok | none |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | run vcs auth status |
