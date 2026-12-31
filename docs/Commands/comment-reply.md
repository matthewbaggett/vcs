# The `vcs comment reply` command

Answer one inline review comment inside its review thread. Take the id from vcs pr feedback list, where the kind is inline. The prose lint runs first. Use vcs comment add for a new thread comment.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs comment reply <comment-id> (--body <text> | --body-file <path>)
```

## Output

One row: the id of the reply and its web address.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| no | yes | yes |

A forge with `no` exits 69.

Gitea replies from 1.27, and only on an open pull request. An older server exits 69.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs comment reply 70 --body "Fixed in the pull request."
70412 https://github.example/acme/app/pull/14#discussion_r70412
```

## Flags

| Flag | Meaning |
|---|---|
| `--body` | The reply text. |
| `--body-file` | A file that holds the reply text. Use - for standard input. |
| `--trace` | Name the skill and step that sent the text, as skill or skill:step. $VCS_TRACE is the fallback. The command adds a hidden trace line to the end of the body. On github.com the line names no machine and no session. |

## Exit codes

- 0 posted
- 1 the call failed, or the id is not an inline comment
- 64 usage error, or both or neither of the body flags
- 65 the text fails the prose lint, and the command sends nothing
- 69 no usable driver, or this host cannot reply inside a review thread

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | run vcs pr feedback list, and use an id with the kind inline |
| lint | fix each finding that vcs printed, then run the command again |
| ok | none |
| unavailable | stop and ask the user. This host cannot reply inside a review thread. Use vcs comment add |
| usage | give the comment id and one of --body or --body-file |
