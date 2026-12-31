# Pipeline docs: Vcs build

This page draws the build pipeline of vcs and explains it. It follows the
[CI pipeline style guide](../../.claude/agent-standards/docs/Topics/CI-Pipelines.md).

| Workflow | File | Starts on |
|---|---|---|
| Build | `.forgejo/workflows/build.yml` | A push to `main`, and a tag `v*` |

## Build

### Purpose

The pipeline builds the `vcs` binary for six targets. A push to `main` makes a dev build. A
tag `v*` makes a release. This way, anyone can download a binary. It also builds a Docker
image and pushes it to `ghcr.io/matthewbaggett/vcs`.

### Triggers

| Event | Filter | Who or what starts it |
|---|---|---|
| `push` | Branch `main` | A merged pull request |
| `push` | Tag `v*` | The owner, who pushes a release tag |

### Flow diagram

```mermaid
flowchart LR
  main_push["Push to main"]:::trigger --> jobs["Build, then publish and image"]:::job
  tag_push["Tag v*"]:::trigger --> jobs
  jobs -- no go.mod --> skip["Nothing to build"]:::pass
  jobs -- main --> dev["Pre-release dev-short-sha"]:::pass
  jobs -- tag --> rel["Release with the tag name"]:::pass
  jobs -- built --> img["Image at ghcr.io"]:::pass
  jobs -- any step red --> bad["Red check"]:::fail
  classDef trigger fill:#cfe8ff,stroke:#0b3a66,color:#0b3a66
  classDef job fill:#eeeeee,stroke:#222222,color:#222222
  classDef external fill:#e6d9f5,stroke:#3d1f66,color:#3d1f66
  classDef gate fill:#fff0b3,stroke:#5c4500,color:#5c4500
  classDef pass fill:#c8f0d0,stroke:#124d20,color:#124d20
  classDef fail fill:#f8caca,stroke:#6b1010,color:#6b1010
```

### Job graph

```mermaid
flowchart TD
  subgraph Build
    build["Build the binaries"]:::job
    publish["Publish the release"]:::job
  end
  build -- built is true --> publish
  build -- built is true, tag v* --> publish_github["Publish the GitHub release"]:::job
  build -- built is true, main --> dev_github["Publish dev to GitHub"]:::external
  build -- built is true --> image["Publish the image"]:::job
  publish -- tag v* --> changelog["Open the changelog pull request"]:::job
  classDef job fill:#eeeeee,stroke:#222222,color:#222222
  classDef external fill:#e6d9f5,stroke:#3d1f66,color:#3d1f66
  classDef gate fill:#fff0b3,stroke:#5c4500,color:#5c4500
```

### Jobs

| Job id | Name | Runner | What it does | Needs |
|---|---|---|---|---|
| `build` | Build the binaries | `ubuntu-latest` | Names the version, builds six binaries and a checksums file, uploads them as artifacts | None |
| `publish` | Publish the release | `ubuntu-latest` | Creates the Forgejo release and attaches each file | `build` |
| `publish-github` | Publish the GitHub release | `ubuntu-latest` | On a tag `v*` only. Creates the release on `matthewbaggett/vcs` at GitHub and attaches each file. Skips with a notice when the secret is absent | `build` |
| `dev-github` | Publish dev to GitHub | `ubuntu-latest` | On a push to `main` only. Replaces the GitHub release `dev`. Skips with a notice when the secret is absent | `build` |
| `changelog` | Open the changelog pull request | `ubuntu-latest` | On a tag `v*` only. Adds the entry to `CHANGELOG.md` on a branch and opens a pull request | `build`, `publish` |
| `image` | Publish the image | `ubuntu-latest`, the host runner | Builds the Docker image and pushes it to `ghcr.io/matthewbaggett/vcs`. Skips the push with a notice when the secret is absent | `build` |

### Steps

`build`:

1. Check out the repo with full history.
2. Name the version. A tag gives the tag name. A push to `main` gives `dev-` and the
   8-character short sha.
3. Stop with `built=false` when the repo has no `go.mod`.
4. Build runs `go build` for each of `linux`, `darwin`, and `windows`, on `amd64` and `arm64`.
   `CGO_ENABLED=0` lets one runner cross-build all six.
5. Write `vcs_<version>_checksums.txt` with `sha256sum`.
6. Upload `dist/*` as one workflow artifact. The artifact action is `v3`, because Forgejo does
   not support `v4`.

`publish` (runs only when `built` is true):

1. Download the artifact.
2. Create the release through the Forgejo API. A dev build is a pre-release on a new tag
   `dev-<short sha>`. A `v*` tag is a full release on the tag that exists.
3. Attach each file to the release.

A tag `v*` also makes the release text, which the `build` job keeps as the artifact
`notes-<version>`. Both publish jobs put that text on the release page. A release with no text
fails.

`changelog` (runs only for a tag `v*`):

1. Fail when `RELEASE_TOKEN` is absent.
2. Check out `main` with full history.
3. Build `vcs`.
4. Run `changelog-pr.sh`. It adds each release that `CHANGELOG.md` lacks, removes the used
   files of `.changelog/`, pushes `chore/changelog-<tag>`, and opens the pull request.
5. The automerger lands the pull request. The tagged commit does not hold its own entry.

`publish-github` (runs only for a tag `v*`, when `built` is true):

1. Download the artifacts.
2. Stop with a notice and a pass when `GH_RELEASE_TOKEN` is absent.
3. Create the release through the GitHub API, then attach each file.

The job does not push code. The mirror does that.

`dev-github` (runs only for a push to `main`, when `built` is true):

1. Download the artifact.
2. Stop with a notice and a pass when `GH_RELEASE_TOKEN` is absent.
3. Replace the GitHub release `dev`.

`image` (runs only when `built` is true):

1. Check out the repo.
2. Build the image from `Dockerfile`, with the version as a build argument. A `v*` tag gives the
   image tags `<version>` and `latest`. A push to `main` gives `dev-<short sha>` and `dev`.
3. Run the image with `--version`.
4. Stop with a notice and a pass when `GHCR_TOKEN` is absent.
5. Log in to `ghcr.io` as `matthewbaggett`.
6. Run `.forgejo/scripts/image-push.sh`. It pushes both tags. It moves `dev` only for the head
   of `main`, so an old run cannot move `dev` back.

The job sets no `container`, so it runs on the host runner. It needs a Docker daemon there.

File names are `vcs_<version>_<os>_<arch>`, with `.exe` on windows.

### Inputs

| Input | Type | Default | Meaning |
|---|---|---|---|
| `CGO_ENABLED` | env | `0` | Builds with no C bindings, so cross-builds work |

### Secrets

| Secret | Used by | What it lets the job do |
|---|---|---|
| `RELEASE_TOKEN` | `publish`, `changelog` | A Forgejo token of a user, with the scopes `write:repository` and `write:issue`. `changelog` needs it, because a pull request of the job token starts no checks. `publish` uses it when present |
| `GH_RELEASE_TOKEN` | `publish-github`, `dev-github` | Optional. A GitHub token with release write access to `matthewbaggett/vcs`. The owner adds it. Forgejo refuses a secret name that starts with `GITHUB_`, so the name starts with `GH_`. Without it, the job skips |
| `GHCR_TOKEN` | `image` | A token with the `write:packages` scope, to push the image to `ghcr.io`. Without it, the job builds the image and skips the push |
| `github.token` | `publish` | The job token. The default for the release calls |

A release token is only in the environment of a publish step. These are the steps that write a
release, open the changelog pull request, or push the image. The checkout of `changelog` also
takes `RELEASE_TOKEN` as an input, and keeps it in the git config of the job, so that the push
works.

### Rotate a token

Do this when a token may have leaked, and when it expires.

1. Make the new token, with the scopes that the table gives. `RELEASE_TOKEN` comes from the Forgejo
   account. `GH_RELEASE_TOKEN` and `GHCR_TOKEN` come from the GitHub account.
2. Replace the secret of the same name in the settings of the repository.
3. Run the job that uses it again, to prove that it works.
4. Delete the old token at the place that made it.

### Outputs

| Output | Made by | Where it goes |
|---|---|---|
| Workflow artifact `vcs-<version>` | `build` | The run page |
| Release and six binaries and a checksums file | `publish` | Releases of `packages/vcs` |
| Job outputs `version` and `built` | `build` | The `publish`, `publish-github`, `dev-github`, `changelog`, and `image` jobs. `built` gates all five |
| Docker image, two tags | `image` | `ghcr.io/matthewbaggett/vcs` |

### Runners

| Label | Image | Pin |
|---|---|---|
| `ubuntu-latest` | `ghcr.io/matthewbaggett/act-runner:php8.5-tools` | The tag and the digest in `container:` of each job but `image`. The image has Go |
| `ubuntu-latest` | None. The `image` job runs on the host runner | No `container:` key. The host needs a Docker daemon |

### Pins

Each action has a commit pin. The comment after the commit names its release. The job image
has a digest pin, so a new push of the tag does not change a job. To move a pin, read the new
value from its source, then change each line that holds the old one.

| Pin | Read the new value with |
|---|---|
| An action | `git ls-remote --tags <action address>` |
| The job image | `docker buildx imagetools inspect ghcr.io/matthewbaggett/act-runner:php8.5-tools` |

The base images in `Dockerfile` keep their tags.

### Failure modes

| Symptom | Cause | Fix |
|---|---|---|
| `image` prints "Skipping the image push" | The secret `GHCR_TOKEN` is absent | Add the secret in the repository settings |
| `image` fails on `docker build` | No Docker daemon on the runner, or a broken `Dockerfile` | Start the daemon, or run the build locally |
| `image` fails on `docker push` | The token lacks the `write:packages` scope | Replace `GHCR_TOKEN` |
| `publish` gets HTTP 401 or 403 | The job token cannot write releases | Add the secret `RELEASE_TOKEN`, a token with release write access |
| `publish-github` prints "Skipping" | The secret `GH_RELEASE_TOKEN` is absent | Add the secret in the repository settings |
| A publish job stops half way | A network fault | Run the job again. The script uses the same release and replaces each file |
| `build` fails on `go build` | A compile error, or no `./cmd/vcs` | Fix the code. Run the build locally |
| `changelog` says "`RELEASE_TOKEN` is absent" | No such secret | Add it, then run the job again |
| `build` says "has no change to list" | No pull request merged since the tag before | Do not tag twice on one commit |
| Upload step fails | The artifact action is too new for Forgejo | Keep `upload-artifact` and `download-artifact` on `v3` |
| actionlint warns the `v3` actions are too old | actionlint targets GitHub, not Forgejo | Ignore it, or run `actionlint -ignore 'too old to run'` |
### Release text of old releases

The workflow `release-notes.yml` writes the text of each `v*` release again, on both hosts. A
person starts it. It changes text only.

Dev builds pile up. Each push to `main` adds a pre-release and a tag. No step prunes them yet.

### Local run

```bash
act push -W .forgejo/workflows/build.yml --job build
```

The `publish` job needs a Forgejo server. Do not run it on your machine.
