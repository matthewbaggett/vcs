# The `vcs session import` command

Keep the i_like_gitea cookie of a browser session, read from standard input. Use it for an account with a second factor. The cookie goes into a file in the config directory, as readable text that only your user can read. The command names the file.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs session import < cookie-value
```

## Output

`ok`.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs session import < cookie-value
ok
```

## Exit codes

- 0 saved
- 1 the server did not accept the cookie
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | stop and ask the user for a fresh cookie |
| ok | none |
| unavailable | none |
| usage | give the cookie value on standard input |
