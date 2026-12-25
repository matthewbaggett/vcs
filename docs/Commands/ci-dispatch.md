# The `vcs ci dispatch` command

Start one run of a workflow that has a workflow_dispatch trigger. Each --input sets one workflow input. When the workflow file lists inputs, the command refuses a name that the file does not list. The caller decides whether a manual run is safe.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs ci dispatch <workflow-file> --ref <branch|tag> [--input key=value]...
```

## Output

ok, then one line: the run address when the server gives one, else the vcs ci runs command that finds the run.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs ci dispatch deploy.yml --ref main --input env=staging
ok
vcs ci runs --branch main --limit 1
```

## Flags

| Flag | Meaning |
|---|---|
| `--ref <branch|tag>` | The branch or tag to run the workflow at. Required. |
| `--input key=value` | One workflow input. Repeat the flag for more inputs. |

## Exit codes

- 0 the server accepted the dispatch
- 1 the call failed, the workflow or the ref is missing, or the server has no dispatch route
- 64 usage error, or an input name the workflow does not list
- 69 no usable driver
- 77 the server refused the token

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | check the file name, the ref, and that the workflow has a workflow_dispatch trigger |
| nosession | stop and ask the user for a token with the write:repository scope |
| ok | find the run with vcs ci runs --branch <ref> --limit 1 |
| unavailable | stop and ask the user. This host has no workflow dispatch yet |
| usage | give a file name such as deploy.yml, a --ref, and inputs as key=value |
