# Offline tests and the behaviour report

The offline tests run the built `vcs` binary on a throwaway git repository. They need no token
and no network. They fill the gap between the unit tests, which fake the forge, and the live
suite, which needs a real server.

## How it works

The code is in `pkg/scenario`. A run builds two folders in a temporary place: a work repository
and a bare repository. The origin address of the work repository names a forge host, but the push
address points at the bare repository, so `git push` stays on the machine. No step fetches. The
run sets `GIT_ALLOW_PROTOCOL=file`, so a step that tried the network would fail at once.

The scenario is a fixed list of steps in `pkg/scenario/steps.go`. Each step names the arguments,
the exit code that it must give, and a text that its output must hold. `TestOfflineVerbs` runs the
steps and checks both. The behaviour report prints the same steps, so the tests and the report
always cover the same verbs.

Run the tests:

```bash
go test ./pkg/scenario/ -count=1
```

## What it covers

| Group | Steps |
|---|---|
| `git branch` | `create` (a good name, a bad name, no name), `switch`, `list`, `rename`, `delete` (the default branch, the current branch, and a plain delete) |
| `git commit` | a clean commit, a hook bypass, a credit line, a lexi finding, no message, a commit on the default branch, a commit outside a repository, a commit with a `.vale.ini` |
| `git push` | a clean push, a force-push, a hook bypass |
| `git merge` | a clean merge, a merge on the default branch, a conflict, `--abort` |
| `git rebase` | a clean rebase, a rebase of a pushed branch, an interactive rebase, a rebase on the default branch |
| `git -C` | a folder other than the current one |
| `pr rebase` | no number, and no readable remote |
| `board add`, `board move` | the usage error |
| `session` | `status` with no session, `login` with no password, `import` with no cookie, `logout` with a session and without one |
| `lexi`, `alex` | a finding, clean text, `-q`, a missing file |
| `vale` | clean text, a finding from a custom rule, and a missing config |
| `version`, `help` | the output of each |

## What stays uncovered

| Verb | Why |
|---|---|
| `session login`, `session import`, `session status` with a session | They call the web interface of a forge over https. The binary has no way to point at a local server. |
| `board add`, `board move` (the success path) | They need a forge, and a web session |
| `pr rebase` (the success path) | It edits the body of a Renovate pull request on a forge |
| `git branch rename --remote` | It calls the forge driver, and the driver detects the forge over the network |
| `issue`, `comment`, `label`, `milestone`, `time`, `ci`, `workflow`, `secret`, `package`, `protection`, `runners`, `stopwatch`, `attach`, `pr` (the other verbs) | Each one talks to a forge. The unit tests fake the forge, and `docs/Live-Tests.md` lists the live checks. |
| `docs gen`, `site gen` | The unit tests check them, and `pkg/cli/site_test.go` checks that the committed pages are current |
| `auth`, `release`, `lint`, `hooks`, `check`, `doctor`, `guard`, `watcher`, `subscribe`, `update`, `git pull`, and `git stash` | No offline step yet. The unit tests check them. |
| The GitHub write verbs | The live suite does not cover them either |

## The behaviour report

`vcs docs report` runs the scenario with the binary itself, and prints a Markdown report. For
each step the report has the arguments, the exit code, the standard output, and the standard
error. A summary table at the top lists each step with its exit code.

```bash
go build -o /tmp/vcs ./cmd/vcs
/tmp/vcs docs report docs/Behaviour-Report.md
```

The file `docs/Behaviour-Report.md` is the last accepted report, the baseline. When the command
gets a baseline, the report starts with each change from it:

| Change | Meaning |
|---|---|
| New step | The scenario has a step that the baseline lacks |
| Removed step | The baseline has a step that the scenario lacks |
| Changed exit code | The step gives another exit code. The line shows both |
| Changed output | The step prints other text |

Each commit hash becomes `<sha>`, and the temporary folder becomes `<tmp>`, so two runs give the
same text.

To put the report in a pull request, paste the changes and the summary, and attach the whole
file. The output of each step makes the file long.

When each change is on purpose, accept it. This writes the report as the new baseline:

```bash
/tmp/vcs docs report docs/Behaviour-Report.md --write
```

Then commit the file with the code change. Add `--check` to get exit code 1 when the report
differs from the baseline.

## In the pipeline

The `Behaviour report` step of `.forgejo/workflows/gate.yml` runs the report and compares it with the
baseline on each pull request. It prints the report in the log, and uploads it as the artifact
`behaviour-report`. The step never fails the job. A change is information for the reviewer.
