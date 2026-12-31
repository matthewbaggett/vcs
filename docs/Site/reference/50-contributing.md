# Contributing

## Where

Open issues and pull requests on the canonical repository. Never push to the GitHub mirror.

## Branches

Name a branch `type/short-description`. The types are feature, fix, docs, chore, refactor, test, ci,
perf, build, and revert. Never commit to `main`.

The short description holds lowercase letters and digits. One hyphen or one dot joins two words, so
`fix/go-1.27` passes. A name cannot end in `.lock`.

A project can add a type. Give it an executable `scripts/lint-branch-name.sh` that takes the branch
name and exits 0 for each name it accepts. For a type outside the list, `vcs` asks that script. So
a project can accept the branch of a bot, such as `renovate/go-1.x`. The shape
`type/short-description` stays. A name that reads as `main` or `master` stays refused.

## The gate

Run each check before a commit.

| Check | Command |
|---|---|
| Format | `gofmt -l .` prints nothing |
| Vet | `go vet ./...` |
| Lint Go | `golangci-lint run ./...` |
| Test | `go test ./...` |
| Coverage | `.claude/check-coverage.sh` reaches 75% |
| Prose | `.claude/agent-standards/bin/lint-prose-quality.php --code --base origin/main` |
| Wiring | `.claude/check-wiring.sh --ci` |

## More checks on the server

Each pull request also adds a short file under `.changelog/`. CI checks for it, and it tests the
changelog scripts.

CI also runs one check that you do not need to run. It scans for known faults in the modules with
`govulncheck`. It fails on a fault that has a fix, in a function that the code calls. The
`fault-scan` artifact of each run holds the result.

## Generated files

Two folders hold generated files. Never edit them by hand.

| Folder | Rebuild with |
|---|---|
| `docs/Commands/` | `go run ./cmd/vcs docs gen docs/Commands` |
| `site/` | `go run ./cmd/vcs site gen docs/Site site` |

A test fails when either folder drifts from the command tree.

## Prose

Write every page in ASD-STE100 Simplified Technical English. Use short sentences, active voice, and
plain words.
