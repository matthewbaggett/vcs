# The `vcs release download` command

Download one file of a release into a folder that exists, or every file when you give no name. It uses your token, so it reads a private repository. The token goes only to the server itself, never to a storage host or another site. A file that exists stops the command, unless you pass --replace.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs release download <tag> [name] --dir <folder> [--replace]
```

## Output

One row for each file: path, size in bytes.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs release download v1.2.0 tool.tgz --dir out
out/tool.tgz	5120
```

## Flags

| Flag | Meaning |
|---|---|
| `--dir <folder>` | The folder that gets the files. It must exist. |
| `--replace` | Replace a file that exists. |

## Exit codes

- 0 downloaded
- 1 a call failed, no release has the tag, the release has no file of the name, a file name is not safe, or a file exists. Files that were complete before a failure stay
- 64 usage error, or the folder does not exist
- 69 no usable driver, or the driver cannot download a release file

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the message. See the files of a release with vcs release view <tag> |
| ok | none |
| unavailable | stop and ask the user. This host has no release download yet |
| usage | give a tag and --dir with a folder that exists |
