# The `vcs pr ready` command

Take a pull request out of draft. A pull request that is not a draft stays as it is.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs pr ready <n>
```

## Output

One line: `ready` and the number.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs pr ready 13
ready 13
```

## Exit codes

- 0 ready
- 1 the call failed, the pull request is not found, or the pull request has the state closed or merged
- 64 usage error
- 69 no usable driver

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | check the number and the token |
| ok | run vcs pr feedback list --pr <n>. Run vcs pr merge <n> only after the owner agrees |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | give the pull request number |
