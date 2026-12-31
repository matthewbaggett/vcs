# Pipeline docs: Forge tests

This page draws the forge tests of vcs and explains them. It follows the
[CI pipeline style guide](../../.claude/agent-standards/docs/Topics/CI-Pipelines.md).

| Workflow | File | Starts on |
|---|---|---|
| Forge tests | `.forgejo/workflows/forge.yml` | A pull request, and a push to `main` |

## Forge tests

### Purpose

The pipeline runs the live suite on a new server of each forge and version. See
[Live-Tests.md](../Live-Tests.md). A job is green when the suite shows only the known
differences of `test/forge/known`.

### Triggers

| Event | Filter | Who or what starts it |
|---|---|---|
| `pull_request` | None | A push to a pull request branch |
| `push` | Branch `main` | A merged pull request |

A new run on the same ref cancels the old run.

### Flow diagram

```mermaid
flowchart LR
  push["Pull request or push to main"]:::trigger --> jobs["Live suite on four servers"]:::job
  jobs -- all green --> ok["Green checks"]:::pass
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
  subgraph Matrix
    f15["Forgejo 15"]:::job
    f17["Forgejo 17"]:::job
    g126["Gitea 1.26"]:::job
    g127["Gitea 1.27"]:::job
  end
  classDef job fill:#eeeeee,stroke:#222222,color:#222222
  classDef external fill:#e6d9f5,stroke:#3d1f66,color:#3d1f66
  classDef gate fill:#fff0b3,stroke:#5c4500,color:#5c4500
```

### Jobs

| Job id | Name | Runner | What it does | Needs |
|---|---|---|---|---|
| `live` | The forge and the version | `ubuntu-latest` | Starts a server, runs the suite, and removes the server | None |

The matrix runs two jobs at a time. One red job does not stop the others.

### Steps

`live`:

1. Check out the repo.
2. Run `test/forge/forge.sh test <forge> <version>`.
3. Run `test/forge/forge.sh down <forge>`, even after a failure. A cancel can stop the script
   before it removes its server.

### Inputs

| Input | Type | Default | Meaning |
|---|---|---|---|
| `FORGE_CI` | env | `1` | Tells the script that it runs in CI |
| `FORGE_RUN` | env | Run id and version | Keeps the servers of two jobs apart |

### Secrets

None.

### Outputs

| Output | Made by | Where it goes |
|---|---|---|
| One status check for each forge and version | `live` | The pull request |

### Runners

| Label | Image | Pin |
|---|---|---|
| `ubuntu-latest` | `ghcr.io/matthewbaggett/act-runner:php8.5-tools` | The tag in `container:`. The forge versions are in the matrix |

### Failure modes

| Symptom | Cause | Fix |
|---|---|---|
| A new difference fails a job | A verb answers in a new way on that forge | Fix the driver, or record the difference in `test/forge/known` |
| A job stops after 20 minutes | The server did not start, or a test never ends | Read the log, then run the job again |

### Local run

```bash
test/forge/forge.sh test forgejo 17
```
