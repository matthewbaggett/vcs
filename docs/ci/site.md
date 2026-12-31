# Pipeline docs: Site

This page draws the site pipeline of vcs and explains it. It follows the
[CI pipeline style guide](../../.claude/agent-standards/docs/Topics/CI-Pipelines.md).

| Workflow | File | Starts on |
|---|---|---|
| Site | `.forgejo/workflows/site.yml` | A pull request that touches the site, and a push to `main` |

## Site

### Purpose

The pipeline builds the documentation site and checks that the committed `site/` folder matches.
It keeps the result as an artifact. It never publishes. [pages.md](pages.md) covers the
workflow that publishes.

### Triggers

| Event | Filter | Who or what starts it |
|---|---|---|
| `pull_request` | Paths `docs/Site/**`, `site/**`, `pkg/site/**`, `pkg/cli/**` | A push to a pull request branch |
| `push` | Branch `main` | A merged pull request |

### Flow diagram

```mermaid
flowchart LR
  push["Pull request or push to main"]:::trigger --> jobs["Build the site"]:::job
  jobs -- matches --> ok["Artifact site"]:::pass
  jobs -- differs --> bad["Red check"]:::fail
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
  gen["Generate the site"]:::job --> diff["Compare with site/"]:::job
  diff --> keep["Keep the artifact"]:::job
  classDef job fill:#eeeeee,stroke:#222222,color:#222222
  classDef external fill:#e6d9f5,stroke:#3d1f66,color:#3d1f66
  classDef gate fill:#fff0b3,stroke:#5c4500,color:#5c4500
```

The workflow has one job. The graph draws its steps.

### Jobs

| Job id | Name | Runner | What it does | Needs |
|---|---|---|---|---|
| `build` | Build the site | `ubuntu-latest` | Generates the site and compares it with `site/` | None |

### Steps

`build`:

1. Check out the repo.
2. Run `go run ./cmd/vcs site gen docs/Site site-out`.
3. Compare `site` with `site-out`.
4. Upload `site-out` as the artifact `site`.

### Inputs

| Input | Type | Default | Meaning |
|---|---|---|---|
| `GOFLAGS` | env | `-p=4` | Fewer compiles at once |
| `GOGC` | env | `50` | An earlier memory cleanup |

### Secrets

None.

### Outputs

| Output | Made by | Where it goes |
|---|---|---|
| Artifact `site` | `build` | The run page |

### Runners

| Label | Image | Pin |
|---|---|---|
| `ubuntu-latest` | `ghcr.io/matthewbaggett/act-runner:php8.5-tools` | The tag in `container:` |

### Failure modes

| Symptom | Cause | Fix |
|---|---|---|
| "Check that site/ matches" fails | Someone changed a source and did not build the site | Run `go run ./cmd/vcs site gen docs/Site site`, then commit |

### Local run

```bash
go run ./cmd/vcs site gen docs/Site site
```
