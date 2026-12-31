# Pipeline docs: Quality gate

This page draws the quality gate of vcs and explains it. It follows the
[CI pipeline style guide](../../.claude/agent-standards/docs/Topics/CI-Pipelines.md).

| Workflow | File | Starts on |
|---|---|---|
| Quality gate | `.forgejo/workflows/gate.yml` | A pull request, and a push to `main` |

## Quality gate

### Purpose

The gate checks each change before and after it merges. It stops a change with a format, test,
coverage, prose, or wiring fault.

### Triggers

| Event | Filter | Who or what starts it |
|---|---|---|
| `pull_request` | None | A push to a pull request branch |
| `push` | Branch `main` | A merged pull request |

### Flow diagram

```mermaid
flowchart LR
  push["Pull request or push to main"]:::trigger --> jobs["Run the quality gate"]:::job
  jobs -- all green --> ok["Green check"]:::pass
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
  format["Format, vet, and lint"]:::job --> faults["Known faults"]:::job
  faults --> test["Test, changelog, and coverage"]:::job
  test --> prose["Prose, wiring, and report"]:::job
  classDef job fill:#eeeeee,stroke:#222222,color:#222222
  classDef external fill:#e6d9f5,stroke:#3d1f66,color:#3d1f66
  classDef gate fill:#fff0b3,stroke:#5c4500,color:#5c4500
```

The workflow has one job. The graph draws its steps.

### Jobs

| Job id | Name | Runner | What it does | Needs |
|---|---|---|---|---|
| `gate` | Run the quality gate | `ubuntu-latest` | Runs each check in turn | None |

### Steps

`gate`:

1. Check out the repo with full history, then fetch the submodule over HTTPS with the job
   token. The submodule address is SSH, and the runner has no key.
2. Run `gofmt`, `go vet`, and `golangci-lint` v2.15.0.
3. Run `govulncheck`. It fails on a fault that has a fix, in a function that the code calls.
   It has a limit of 5 minutes, because it reads from the network.
4. Keep the scan result as the artifact `fault-scan`, even after a failure.
5. Run `go test ./...`, then the tests of the changelog scripts.
6. On a pull request, check that it adds a file under `.changelog/`.
7. Check the coverage floor of 75%.
8. Lint the prose that differs from `origin/main`, then check the wiring.
9. Write the behaviour report and keep it. This step never fails the job.

### Inputs

| Input | Type | Default | Meaning |
|---|---|---|---|
| `GOFLAGS` | env | `-p=4` | Fewer compiles at once, so the runner keeps the compiler alive |
| `GOGC` | env | `50` | An earlier memory cleanup, for the same reason |
| `ALEX_ROOT` | env | `/opt/alex` | Where the image holds alex |

### Secrets

| Secret | Used by | What it lets the job do |
|---|---|---|
| `github.token` | `gate` | The job token. It reads the submodule |

### Outputs

| Output | Made by | Where it goes |
|---|---|---|
| Status check | `gate` | The pull request |
| Artifact `fault-scan` | `gate` | The run page. The weekly check reads it |
| Artifact `behaviour-report` | `gate` | The run page |

### Runners

| Label | Image | Pin |
|---|---|---|
| `ubuntu-latest` | `ghcr.io/matthewbaggett/act-runner:php8.5-tools` | The tag in `container:` |

### Failure modes

| Symptom | Cause | Fix |
|---|---|---|
| The job stops after 20 minutes | A step never ends | Read the log of the last step, then run the job again |
| The runner kills the compiler | The runner ran out of memory | Keep `GOFLAGS` and `GOGC` |
| "Check the changelog file" fails | The pull request adds no `.changelog/` file | Add one |
| "Known faults" fails | A module has a fault with a fix | Move the module forward |

### Local run

```bash
act pull_request -W .forgejo/workflows/gate.yml
```
