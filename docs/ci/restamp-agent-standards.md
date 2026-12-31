# Pipeline docs: Restamp agent-standards

This page draws the restamp job and explains it. It follows the
[CI pipeline style guide](../../.claude/agent-standards/docs/Topics/CI-Pipelines.md).

| Workflow | File | Starts on |
|---|---|---|
| Restamp agent-standards | `.github/workflows/restamp-agent-standards.yml` | A pull request that moves the submodule pin |

## Restamp agent-standards

### Purpose

A move of the submodule pin leaves the install stamp behind. This job runs the installer on the
pull request branch and commits what it changes. The installer of `agent-standards` copies the
file in. Do not edit it.

**This job does not run today.** Forgejo reads `.forgejo/workflows/` in place of this folder,
and the GitHub mirror takes no pull request. After a pin move, run the installer yourself.

### Triggers

| Event | Filter | Who or what starts it |
|---|---|---|
| `pull_request` | Path `.claude/agent-standards` | A pull request, such as one from Renovate |

### Flow diagram

```mermaid
flowchart LR
  pr["Pull request moves the pin"]:::trigger --> jobs["Run the installer"]:::job
  jobs -- stamp current --> ok["Green check"]:::pass
  jobs -- stamp old --> heal["New commit on the branch"]:::pass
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
  fetch["Fetch the submodule"]:::job --> install["Run the installer"]:::job
  install --> commit["Commit what changed"]:::job
  commit --> check["Check the install"]:::job
  classDef job fill:#eeeeee,stroke:#222222,color:#222222
  classDef external fill:#e6d9f5,stroke:#3d1f66,color:#3d1f66
  classDef gate fill:#fff0b3,stroke:#5c4500,color:#5c4500
```

The workflow has one job. The graph draws its steps.

### Jobs

| Job id | Name | Runner | What it does | Needs |
|---|---|---|---|---|
| `restamp` | Run the installer after a pin bump | `ubuntu-latest` | Runs the installer and commits its changes. It skips a fork | None |

### Steps

`restamp`:

1. Check out the pull request branch.
2. Fetch the standards submodule only.
3. Run the installer.
4. Commit and push `.claude` when the installer changed it.
5. Run the installer with `--check`.

### Inputs

None.

### Secrets

| Secret | Used by | What it lets the job do |
|---|---|---|
| `RESTAMP_TOKEN` | `restamp` | Pushes, so that CI starts on the new commit. The job token applies without it |

### Outputs

| Output | Made by | Where it goes |
|---|---|---|
| A commit | `restamp` | The pull request branch |

### Runners

| Label | Image | Pin |
|---|---|---|
| `ubuntu-latest` | The runner image of the host | The host moves it |

### Failure modes

| Symptom | Cause | Fix |
|---|---|---|
| The wiring check fails after a pin move | Nothing ran the installer | Run it on the branch and commit the result |
| The healed commit has no checks | The job pushed with the job token | Set `RESTAMP_TOKEN`, or push again |

### Local run

```bash
.claude/agent-standards/bin/install.sh
```
