# The `vcs session import` command

Keep a cookie of a browser session. Give the session cookie, or persistent=value, which lets vcs renew the session. In a terminal it asks for the value at a hidden prompt. Else it reads standard input. Use it for an account with a second factor. The cookie goes into the encrypted file of vcs.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs session import [< cookie-value]
```

## Output

`ok`.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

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
