# Pipeline docs: Release notes

This page draws the release text pipeline of vcs and explains it. It follows the
[CI pipeline style guide](../../.claude/agent-standards/docs/Topics/CI-Pipelines.md).

| Workflow | File | Starts on |
|---|---|---|
| Release notes | `.forgejo/workflows/release-notes.yml` | A person |

## Release notes

### Purpose

The pipeline writes the text of each `v*` release again from `CHANGELOG.md`, on both hosts. It
changes text only.

### Triggers

| Event | Filter | Who or what starts it |
|---|---|---|
| `workflow_dispatch` | None | A person |

### Flow diagram

```mermaid
flowchart LR
  person["A person starts it"]:::trigger --> jobs["Write the release texts"]:::job
  jobs -- all green --> ok["New text on both hosts"]:::pass
  jobs -- any red --> bad["Red check"]:::fail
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
  build["Build vcs"]:::job --> here["Write on this host"]:::job
  here --> gh["Write on GitHub"]:::external
  classDef job fill:#eeeeee,stroke:#222222,color:#222222
  classDef external fill:#e6d9f5,stroke:#3d1f66,color:#3d1f66
  classDef gate fill:#fff0b3,stroke:#5c4500,color:#5c4500
```

The workflow has one job. The graph draws its steps.

### Jobs

| Job id | Name | Runner | What it does | Needs |
|---|---|---|---|---|
| `notes` | Write the release texts | `ubuntu-latest` | Builds `vcs` and writes each release text again | None |

### Steps

`notes`:

1. Check out the repo with full history.
2. Build `vcs`.
3. Run `.forgejo/scripts/release-notes.sh forgejo`.
4. Run the same script for GitHub, even when step 3 failed. It fails with no
   `GH_RELEASE_TOKEN`.

### Inputs

None.

### Secrets

| Secret | Used by | What it lets the job do |
|---|---|---|
| `RELEASE_TOKEN` | `notes` | Writes the releases on this host. The job token applies without it |
| `GH_RELEASE_TOKEN` | `notes` | Writes the releases on GitHub |

### Outputs

| Output | Made by | Where it goes |
|---|---|---|
| Release text | `notes` | The release pages of both hosts |

### Runners

| Label | Image | Pin |
|---|---|---|
| `ubuntu-latest` | `ghcr.io/matthewbaggett/act-runner:php8.5-tools` | The tag and the digest in `container:` |

The checkout action has a commit pin. See [the build pins](build.md#pins). A release token is
only in the environment of the step that writes a release.

### Failure modes

| Symptom | Cause | Fix |
|---|---|---|
| "The secret GH_RELEASE_TOKEN is absent" | No such secret | Add it, then run the job again |
| A tag prints "no release on this host" | That host has no release for the tag | Publish it, then run the job again |

### Local run

Do not run it on your machine. It changes published releases.

```bash
act workflow_dispatch -W .forgejo/workflows/release-notes.yml -n
```
