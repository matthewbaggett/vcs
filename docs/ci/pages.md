# Pipeline docs: Pages

This page draws the Pages pipeline of vcs and explains it. It follows the
[CI pipeline style guide](../../.claude/agent-standards/docs/Topics/CI-Pipelines.md).

| Workflow | File | Starts on |
|---|---|---|
| Pages | `.github/workflows/pages.yml` | A push to `main` on GitHub, and a person |

## Pages

### Purpose

The pipeline publishes the documentation site to GitHub Pages. It runs on the GitHub mirror.
Forgejo reads `.forgejo/workflows/` in place of this folder, so it does not run it.

### Triggers

| Event | Filter | Who or what starts it |
|---|---|---|
| `push` | Branch `main` | The push mirror |
| `workflow_dispatch` | None | A person, on GitHub |

### Flow diagram

```mermaid
flowchart LR
  push["Mirror pushes main"]:::trigger --> jobs["Build, then deploy"]:::job
  jobs -- all green --> ok["Site on GitHub Pages"]:::pass
  jobs -- any red --> bad["Red check on GitHub"]:::fail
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
  build["build"]:::job --> deploy["deploy"]:::job
  classDef job fill:#eeeeee,stroke:#222222,color:#222222
  classDef external fill:#e6d9f5,stroke:#3d1f66,color:#3d1f66
  classDef gate fill:#fff0b3,stroke:#5c4500,color:#5c4500
```

### Jobs

| Job id | Name | Runner | What it does | Needs |
|---|---|---|---|---|
| `build` | `build` | `ubuntu-latest` | Builds the site, checks it, and uploads it | None |
| `deploy` | `deploy` | `ubuntu-latest` | Publishes the upload to GitHub Pages | `build` |

### Steps

`build`:

1. Check out the repo, then set up Go from `go.mod`.
2. Generate the site into `site-out`.
3. Stop when `site` differs from `site-out`.
4. Upload `site-out` as the Pages artifact.

### Inputs

None.

### Secrets

None. The job token has the scopes `pages: write` and `id-token: write`.

### Outputs

| Output | Made by | Where it goes |
|---|---|---|
| Site | `deploy` | The `github-pages` environment |

### Runners

| Label | Image | Pin |
|---|---|---|
| `ubuntu-latest` | The GitHub runner image | GitHub moves it |

### Failure modes

| Symptom | Cause | Fix |
|---|---|---|
| "Stop on drift" fails | `site/` is older than `docs/Site` | Build the site, then merge the change on Forgejo |
| `deploy` fails | Pages has another source | Set Settings, Pages, Source to GitHub Actions |

### Local run

```bash
act push -W .github/workflows/pages.yml --job build
```
