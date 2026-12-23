# The hk flags that vcs uses

This note records what `hk run` accepts in each version that the
[hook detection plan](Plans/hook-detection.md) found. The versions are 1.56.1, 1.58.1, 2.11.1, and 2.12.0.
It is build step 1 of that plan. All results come from a run of each version on 2026-12-23.
The fixture is `pkg/hooks/testdata/hk.pkl`.

## Flags

All four versions accept every flag in this table, unless the row says otherwise.

| Job | Flag | Note |
|---|---|---|
| Plan | `-P`, `--plan` | Prints the plan and runs no step |
| Plan as JSON | `-J`, `--json` | Needs `--plan` or `--why` |
| Reasons | `-W`, `--why [STEP]` | Implies `--plan` |
| Run result | `--format human\|json\|jsonl` | Works for a real run |
| Static analysis report file | `--sarif <PATH>` | |
| JUnit file | `--junit-xml <PATH>` | 2.11.1 and 2.12.0 only |
| Scope: files | `[FILES]...` | |
| Scope: list | `--files0-from <PATH>` | A zero byte ends each name. `-` reads stdin |
| Scope: range | `--from-ref`, `--to-ref` | 1.x needs both. 2.x help says `--to-ref` is optional |
| Scope: branch | `--pr` | From the default branch to `HEAD` |
| Scope: staged | `--staged` | |
| Scope: unstaged | `--unstaged` | Also takes untracked files |
| Scope: whole tree | `-a`, `--all` | Takes untracked files too |
| Skip a step | `--skip-step <STEP>` | The plan shows `skipped`, reason `cli_exclude` |
| Skip files | `-e`, `--exclude <GLOB>` | |
| Keep one step | `-S`, `--step <STEP>` | |
| No fix | `-c`, `--check` | |
| No stash | `--stash none` | |
| No staging | `--no-stage` | |

## Environment

| Variable | Result in all four versions |
|---|---|
| `HK_SKIP_STEPS=<step>` | The plan shows `skipped`, reason `env_exclude` |
| `HK_SKIP_HOOK=<hook>` | A run prints a warning, runs nothing, and exits 0 |

`vcs` must clear both variables before a run, or report that it did not run the step. An
exit code of 0 from a skipped hook is not a pass.

## Plan output

`hk run <hook> --plan --json` gives the same shape in all four versions.

| Field | Content |
|---|---|
| `hook`, `runType` | The stage, and `check` or `fix` |
| `steps[].name` | The step name |
| `steps[].status` | `included` or `skipped` |
| `steps[].reasons[].kind` | For example `filter_match`, `filter_no_match`, `cli_exclude`, `env_exclude` |
| `steps[].fileCount` | The number of matching files |
| `groups[]` | The steps that run in parallel |

The plan has no step command.

## Run output

`--format json` prints one object with `schema_version` 1, a `status`, a `failure` text, and
one entry for each step. A step `status` is `passed`, `failed`, or `skipped`. A skipped step
has a `skip_reason`. `--format jsonl` prints one event on each line.

The stream of 2.12.0 also showed `cancelled` for a step that a failure stopped. Read an
unknown status as a step that did not pass.

## Exit codes and traps

| Case | Exit code |
|---|---|
| A step fails | The code of the failed command |
| The hook is not declared | 1 |
| There is no `hk.pkl` | 1 |
| An unknown flag | 2 |
| An unknown name in `--skip-step` | 0 |

- Exit 1 covers both a failed check and a run that could not start. To map a result to exit
  65 or 69, `vcs` must read the JSON, and must not use the exit code alone.
- In a repository with no commit, a `pre-push` run fails with `failed to get head`.
- A `pre-push` run reads ref lines on stdin. With a stdin that stays open, the run waits.
  Give it closed stdin or real ref lines.
