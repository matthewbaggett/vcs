# The `vcs pr create` command

Open a pull request. The command checks the branch name and the AI credit line, and the prose lint runs on the title and body. When the current branch is the head and holds a commit that origin lacks, a declared pre-push stage of hk.pkl runs first. After it opens, a line on standard error names the vcs pr watch command for it.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs pr create <title> --head <branch> [--base <branch>] (--body <text> | --body-file <path>) [--draft]
```

## Output

One row: the number and the web address.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs pr create "Add the retry" --head fix/retry --body-file body.md --draft
13	https://forge.example/acme/app/pulls/13
```

## Flags

| Flag | Meaning |
|---|---|
| `--head` | The branch that holds the work. It must match type/short-description. |
| `--base` | The branch to merge into. The default is main. |
| `--body` | The body text. |
| `--body-file` | A file that holds the body. Use - for standard input. |
| `--trace` | Name the skill and step that sent the text, as skill or skill:step. $VCS_TRACE is the fallback. The command adds a hidden trace line to the end of the body. On github.com the line names no machine and no session. |
| `--draft` | Open the pull request as a draft. |

## Exit codes

- 0 opened
- 1 the call failed
- 64 usage error
- 65 a guard rule or the prose lint refuses the text, or a declared step did not pass, and the command sends nothing
- 69 no usable driver, or a declared step cannot run

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | check the token, and that you pushed the branch |
| lint | fix each finding that vcs printed, then run the command again |
| ok | none |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | give a title, --head, and one of --body or --body-file |
