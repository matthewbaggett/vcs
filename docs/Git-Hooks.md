# Git hooks

The repo runs its quality checks as git hooks. A bad commit fails on your machine. It does not
wait for CI. [hk](https://hk.jdx.dev) runs the hooks. [mise](https://mise.jdx.dev)
installs hk and the tools.

## Turn the hooks on

```bash
mise install
mise run hooks
```

Run both once. The hooks cover every worktree of the repo. PHP 8 must be on your `PATH`,
because the prose lint is a PHP script.

## What runs

| Hook | Step | What it checks |
|---|---|---|
| `pre-commit` | `vcs-installed` | The `vcs` binary is on your `PATH` |
| `pre-commit` | `vcs-vale` | That `vcs` has the `vale` verb, which CI uses |
| `pre-commit` | `gofmt` | `gofmt -l` prints nothing for the staged Go files |
| `pre-commit` | `govet` | `go vet ./...` |
| `pre-commit` | `golangci-lint` | `golangci-lint run ./...`, when a Go file, a module file, or `.golangci.yml` changes |
| `pre-commit` | `wiring` | `.claude/check-wiring.sh --ci`, the same check as CI |
| `pre-commit` | `gobuild` | `go build ./...` |
| `pre-commit` | `shellcheck` | The staged shell scripts |
| `pre-commit` | `actionlint` | The staged workflow files |
| `pre-commit` | `prose` | The staged Markdown, and the comments of the staged source files |
| `pre-commit` | `prose-generated` | The whole of each staged page under `docs/Commands` and `docs/Site` |
| `pre-push` | `tests-and-coverage` | `go test ./...` and the 75% coverage floor |
| `pre-push` | `changelog-scripts` | The tests of the changelog scripts, when a script or a workflow changes |
| `pre-push` | `changelog-file` | The branch adds a file under `.changelog/` |

CI also scans for known faults in the modules. That step stays in CI. It reads from the network,
and it can fail on a fault that no commit added.

No step changes a file. A failed step blocks the commit or the push. Each hook takes less
than a minute. The test suite takes about 15 seconds.

## Notes

- The prose lint reads the index. The lint reads a new staged file in full. A file that
  you did not stage is not in the commit, so the lint skips it. Stage the file before you
  commit.
- The pages under `site/` are HTML that the build makes from `docs/Site`. The prose lint does
  not read HTML, so the hook checks the sources.
- `core.hooksPath` must be unset. A value there stops hk's hooks, so they never run, and `mise run hooks`
  stops and says so.
- Do not use `--no-verify`. Fix the finding.
- `vcs doctor` checks this wiring. It needs a `pre-commit` hook with a lint step, a `pre-push` hook
  with a test step, and both hooks installed in the checkout. A step in a comment does not count.
