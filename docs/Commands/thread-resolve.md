# The `vcs thread resolve` command

Mark one review thread as resolved. Take the thread id from vcs pr feedback list. GitHub has this call, through GraphQL. Forgejo and Gitea have no API call for it, so the command exits 69 there.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs thread resolve <thread-id>
```

## Output

One line: `ok`.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| no | no | yes |

A forge with `no` exits 69.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs thread resolve PRRT_kwDOA1
ok
```

## Exit codes

- 0 resolved, or the thread had that state already
- 1 the call failed or the thread is not found
- 64 usage error
- 69 no usable driver, or this host cannot resolve a review thread

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | get the thread id again with vcs pr feedback list |
| ok | run vcs pr feedback list to check the thread |
| unavailable | stop and ask the user. This host cannot resolve a review thread. Ask the reviewer to resolve it in the web page |
| usage | give the thread id from vcs pr feedback list |
