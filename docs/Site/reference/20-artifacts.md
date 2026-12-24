# Artifacts

A CI run can keep files. `vcs` lists them and downloads them. It also attaches a file to an issue or
a pull request.

## List and download

```bash
vcs ci artifacts <run-id>
vcs ci artifact get <run-id> <name> -o out.zip
vcs ci artifact get <run-id> --all -o out-dir
vcs ci artifact get <run-id> --all --unzip
```

A run-id is the number of a run, or the web address of a run.

The server sends each artifact as a zip archive. `--unzip` unpacks each one into a new folder
named after the artifact, and keeps no zip file. The command refuses a folder that exists.

The commands work on Forgejo and on GitHub. Gitea has no artifact route. On GitHub, the server
sends the zip from a storage host. `vcs` sends the token to the API only, never to that host.

## Attach a file

```bash
vcs attach <n> <file>
```

The file lands on issue or pull request `<n>`. The command prints the address of the attachment.
Use it for a screenshot in a pull request body.

## Limits

Forgejo supports `actions/upload-artifact@v3` only. A workflow that targets Forgejo must pin that
version.

See [vcs ci artifacts](commands/ci-artifacts.md), [vcs ci artifact get](commands/ci-artifact-get.md),
and [vcs attach](commands/attach.md).
