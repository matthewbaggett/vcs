# Pipeline docs: Check agent-standards wiring

This page draws the wiring check and explains it. It follows the
[CI pipeline style guide](../../.claude/agent-standards/docs/Topics/CI-Pipelines.md).

| Workflow | File | Starts on |
|---|---|---|
| Check agent-standards wiring | `.github/workflows/check-agent-standards-wiring.yml` | A pull request, and a push to `main` |

## Check agent-standards wiring

### Purpose

The pipeline checks that the submodule and its links are whole. The installer of
`agent-standards` copies this file in. Do not edit it.

Forgejo reads `.forgejo/workflows/` in place of this folder, so it does not run this file. The
Wiring step of [the gate](gate.md) does the check there. The GitHub mirror runs it on a push to
`main`.

### Triggers

| Event | Filter | Who or what starts it |
|---|---|---|
| `pull_request` | None | Nobody. The mirror takes no pull request |
| `push` | Branch `main` | The push mirror |

### Flow diagram

```mermaid
flowchart LR
  push["Mirror pushes main"]:::trigger --> jobs["Check the wiring"]:::job
  jobs -- whole --> ok["Green check"]:::pass
  jobs -- broken --> bad["Red check on GitHub"]:::fail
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
  checkout["Check out with the submodule"]:::job --> check["Check the wiring"]:::job
  classDef job fill:#eeeeee,stroke:#222222,color:#222222
  classDef external fill:#e6d9f5,stroke:#3d1f66,color:#3d1f66
  classDef gate fill:#fff0b3,stroke:#5c4500,color:#5c4500
```

The workflow has one job. The graph draws its steps.

### Jobs

| Job id | Name | Runner | What it does | Needs |
|---|---|---|---|---|
| `wiring` | Check the agent-standards wiring | `ubuntu-latest` | Checks out the submodule and runs the wiring check | None |

### Steps

`wiring`:

1. Check out the repo with its submodules.
2. Run `.claude/agent-standards/hooks/check-wiring.sh --ci`.

### Inputs

None.

### Secrets

| Secret | Used by | What it lets the job do |
|---|---|---|
| `PRIVATE_SUBMODULE_TOKEN` | `wiring` | Reads a private submodule. The job token applies without it |

### Outputs

| Output | Made by | Where it goes |
|---|---|---|
| Status check | `wiring` | The commit on GitHub |

### Runners

| Label | Image | Pin |
|---|---|---|
| `ubuntu-latest` | The GitHub runner image | GitHub moves it |

### Failure modes

| Symptom | Cause | Fix |
|---|---|---|
| The checkout cannot read the submodule | Its address is on the Forgejo server, which GitHub cannot reach with this token | Read the result of the gate on Forgejo in its place |
| "Check the wiring" fails | A link or the stamp is stale | Run `.claude/agent-standards/bin/install.sh` |

### Local run

```bash
.claude/check-wiring.sh --ci
```
