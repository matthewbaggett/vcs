# Hook detection plan

`vcs` finds the checks that a project declares in `hk.pkl` and `mise.toml`. `vcs` runs the
pre-commit and pre-push checks itself. This makes the checks work when a developer has no git
hook installed, or when the developer skips the hooks. When `vcs` then calls git, it tells git
to skip the hooks. The checks do not run twice.

This plan is part of the plan in [vcs-go-cli.md](vcs-go-cli.md#enforcement). The command pages
in `docs/Commands` describe what `vcs` does today.

## Why

Pull request 120 failed CI on a prose violation. A pre-commit hook would have caught it. This
repository had no `hk.pkl`, so no hook ran. A hook is a local setting. A developer can forget
to install it, a fresh clone has none, and `git commit --no-verify` skips it. CI is the only
check that always runs, and it runs late.

## What the survey read

The survey read these repositories. It changed nothing and cloned nothing.

| Repository | Path | State |
|---|---|---|
| `someones.computer` | `/Users/matt/Projects/Grey.ooo/someones.computer` | Found. Has `hk.pkl` and `mise.toml` |
| `sw-core` | `/Users/matt/Projects/Shapeways/sw-core` | Found. Has `hk.pkl` and `mise.toml` |
| `sw-timetracker` | `/Users/matt/Projects/Shapeways/sw-timetracker` | Found. Has `hk.pkl` and `mise.toml` |
| `printshop` | `/Users/matt/Projects/Printshop` | Not under `Shapeways`. It is the Grey.ooo PrintShop. It has `hk.pkl`, `mise.toml`, and `.githooks/` |

No repository has `.pre-commit-config.yaml`, `lefthook`, or `husky`. Every repository uses
[hk](https://hk.jdx.dev) for hooks and [mise](https://mise.jdx.dev) for tool versions. So
`vcs` needs to support hk and mise first. It needs no other hook manager.

The hk version differs in each repository.

| Repository | hk | pkl | Other pinned tools in `mise.toml` |
|---|---|---|---|
| `someones.computer` | 2.11.1 | 0.32.1 | go, node, act, jq, hadolint, actionlint, shellcheck, vale, tea |
| `sw-core` | 1.56.1 | 0.32.1 | yamllint, hadolint, actionlint, shellcheck, trivy, act, uv |
| `sw-timetracker` | 2.12.0 | 0.33.0 | vale |
| `printshop` | 1.58.1 | 0.32.1 | vcs 0.0.10 |

## Tools and hooks found

A step in `hk.pkl` has a name, a stage, a command, and a `glob`. The `glob` says which files
make the step run. A step with no `glob` runs every time. The stage `check` is the name hk
gives to the run of every step on the whole tree. CI uses it. It is not a git hook.

### Hooks in someones.computer

The `pre-commit` stage runs the "fast" group. The `pre-push` stage runs the fast group, the
slow group, and the unit tests. Both stages use `stash = "none"` and `fix = false`.

| Step | Stage | Command | Covers |
|---|---|---|---|
| branch-name | pre-commit | `scripts/lint-branch-name.sh` | No file. The branch name |
| git-worktree-config | pre-commit | `bin/lint-git-worktree-config.sh` and its test | No file. The shared git config |
| tree-sync | pre-commit | `bin/lint-tree-sync.sh` | No file. Submodule checkouts and symlinks |
| agent-standards-wiring | pre-commit | `.claude/check-wiring.sh --ci` | No file. The `.claude/` wiring |
| composer-validate | pre-commit | `composer validate --strict` | `app/composer.json`, `app/composer.lock` |
| yaml-config | pre-commit | `bin/console lint:yaml` | `app/config/**/*.y*ml` |
| twig-templates | pre-commit | `bin/console lint:twig` | `app/templates/**/*.twig` |
| translations | pre-commit | `php bin/lint-translations.php` | Translations, templates, `app/src` |
| svg | pre-commit | `bin/lint-svg.sh` | `**/*.svg` |
| shellcheck | pre-commit | `shellcheck -x -S warning {{files}}` | `**/*.sh` |
| dockerfiles | pre-commit | `bin/lint-dockerfiles.sh {{files}}` | `**/Dockerfile*` |
| workflows | pre-commit | `bin/lint-workflows.sh` | `.github/workflows/**` |
| prose-quality | pre-commit | `php bin/lint-prose-quality.php --base ... --code --staged` | Markdown and code files |
| destructive-migrations | pre-commit | `php bin/lint-destructive-migrations.php --base` | `app/migrations/**` |
| sdk-staleness | pre-commit | `php bin/lint-sdk-staleness.php --base` | OpenAPI file, SDK submodules |
| submodule-pins, go-workspace | pre-commit | `bin/lint-submodule-pins.sh`, `bin/lint-go-workspace.sh` | `.gitmodules`, submodule paths |
| 12 more repository gates | pre-commit | One `bin/lint-*` or `scripts/test-*` script each | Each has its own `glob` |
| markdown | pre-push | `bin/lint-markdown.sh {{files}}` | `**/*.md` |
| phpstan | pre-push | `bin/lint-phpstan.sh` | `app/src`, `app/config`, `*.neon` |
| rector | pre-push | `bin/lint-rector.sh` | `app/src`, `app/tests` |
| composer-unused | pre-push | `bin/lint-composer-unused.sh` | `composer.*`. It never fails |
| commit-attribution | pre-push | `bin/lint-commit-attribution.sh` | No file. The commit messages |
| unit-tests | pre-push | `make test-unit` | `app/src`, `app/tests`, `app/config`, `app/templates` |

CI runs `hk check --all` in its Lint job. So CI and the hook run one definition. The file also
sets `BRANCH_NAME` and `BASE_SHA` in the environment, so a step reads its diff base from them.

### Hooks in sw-core

| Step | Stage | Command | Covers |
|---|---|---|---|
| vendor | pre-commit, pre-push | `scripts/vendor-check.sh` | PHP files, composer files, `phpstan.neon*` |
| php-cs-fixer | pre-commit | `scripts/with-vendor.sh vendor/bin/php-cs-fixer check --path-mode=intersection {{files}}` | `**/*.php` |
| php-cs-fixer-scope | pre-commit | `scripts/php-cs-fixer-scope-check.sh` | `**/*.php` |
| phpstan | pre-commit | `vendor/bin/phpstan analyse --no-progress` | `**/*.php`, `phpstan.neon*` |
| shellcheck | pre-commit | `shellcheck -S error {{files}}` | `*.sh`, `*.bash` |
| yamllint | pre-commit | `yamllint {{files}}` | `*.yml`, `*.yaml` |
| hadolint, actionlint, mise | pre-commit | hk built-ins | Dockerfiles, workflows, `mise.toml` |
| phpunit | pre-push | `vendor/bin/phpunit --no-coverage` | `**/*.php`, `phpunit.xml.dist` |
| trivy-secrets | pre-push | `trivy fs --scanners secret --exit-code 1 .` | No file. The whole tree |
| commit-msg | commit-msg | `scripts/commit-msg-lint.sh {{commit_msg_file}}` | The message file |
| pull-advice | post-merge, post-rewrite, post-checkout | `scripts/post-merge-advice.sh` | Prints advice. It never fails |

`scripts/install-git-hooks.sh` writes the hook shims itself. Each shim exits 0 when you set `HK=0`. The shim finds hk on `PATH`, or runs it through `mise exec`.

### Hooks in sw-timetracker

| Step | Stage | Command | Covers |
|---|---|---|---|
| php-cs-fixer | pre-commit | `make cs` | `*.php` |
| phpstan | pre-commit | `make stan` | `*.php`, `*.neon` |
| rector | pre-commit | `make rector` | `*.php` |
| hadolint | pre-commit | `make lint-docker` | `Dockerfile` |
| shellcheck | pre-commit | `make lint-shell` | `*.sh` |
| yamllint | pre-commit | `make lint-yaml` | `*.yml`, `*.yaml` |
| actionlint | pre-commit | `make lint-actions` | `.github/workflows/*` |
| wiring | pre-commit | `make lint-wiring` | `.claude/*`, `CLAUDE.md` |
| prose | pre-commit | `make lint-prose` | `*.md` |
| migrations | pre-commit | `make lint-migrations` | `migrations/*` |
| lint | pre-push | Every lint of this table, one `make` call | No file |
| test | pre-push | `make test` | No file |

Every `make` target here runs the tool on the whole tree. The `glob` only decides whether the
step runs. The PHP targets run in the app container. They need `make up` first.

### Hooks in printshop

| Step | Stage | Command | Covers |
|---|---|---|---|
| composer-validate | pre-commit | `composer validate --strict` | `application/composer.*` |
| ste100 | pre-commit | `php bin/lint-ste100.php --base "${BASE_SHA:-origin/main}"` | `docs/**/*.md`, `CLAUDE.md`, `README.md` |
| php-cs-fixer | pre-push | `vendor/bin/php-cs-fixer fix --dry-run --diff` | `application/src`, `application/tests` |
| phpstan | pre-push | `vendor/bin/phpstan analyse --no-progress` | `application/src`, `application/config` |
| commit-msg | `.githooks/commit-msg` | Shell. Rejects an AI credit line | The message file |
| pre-commit, pre-push | `.githooks/` | Shell. Calls the agent-standards hook in the submodule | Staged files, pushed range |

`printshop` has no test step in a hook. CI runs the tests, the Markdown lint, and the prose
lint as required checks. The survey did not find out which of `hk` and `.githooks/` a developer has active.

### Quality gates in continuous integration

| Repository | CI gate | Gate table in `CLAUDE.md` |
|---|---|---|
| `someones.computer` | `ci.yml` Lint job runs `hk check --all`. Test, Build, E2E, and Security jobs follow | A prose gate. It names `/vcs-check` and the 100% coverage rule. It has no table |
| `sw-core` | `test.yml` runs the linters, the tests, a Trivy scan, and a job that validates `hk.pkl` | None. A task list in the Toolchain section names `mise run check` |
| `sw-timetracker` | `test.yml` runs lint, static, wiring, prose, migrations, tests, E2E, and Trivy | A table of 11 checks, each with a command and a `make` target |
| `printshop` | `lint.yml` runs Vale, markdownlint, and script tests. `test.yml` runs the PHP tools | Prose that names `make lint-ste100` and `make lint-markdown` |

## The common set

Most repositories share the checks below. `vcs` enforces these without a project setting. A
project can turn each one off or add to it, as [vcs-go-cli.md](vcs-go-cli.md#enforcement)
describes.

| Check | Repositories | Stage | Notes |
|---|---|---|---|
| Commit message has no AI credit line | 3 of 4 (`sw-core`, `printshop`, `someones.computer` at pre-push) | commit-msg | `vcs` already does this |
| Prose lint, ASD-STE100, on the changed text | 3 of 4 (`someones.computer`, `sw-timetracker`, `printshop`) | pre-commit | `vcs` already does this for the message. Extend it to staged Markdown |
| ShellCheck on shell files | 3 of 4 | pre-commit | One tool, one file list |
| hadolint on Dockerfiles | 3 of 4 | pre-commit | |
| actionlint on workflows | 3 of 4 | pre-commit | |
| yamllint on YAML | 2 of 4 | pre-commit | `someones.computer` uses a Symfony lint instead |
| PHPStan | 4 of 4 | pre-commit or pre-push | Slow. The projects differ on the stage |
| php-cs-fixer | 3 of 4 | pre-commit or pre-push | |
| Tests for the changed code | 3 of 4 | pre-push | `printshop` leaves them to CI |
| Wiring check, `.claude/check-wiring.sh --ci` | 2 of 4 | pre-commit | |
| Secret scan | 1 of 4 (`sw-core`, Trivy) | pre-push | The plan already lists "no secret in the diff" |
| Branch name | 1 of 4 as a step, all four by rule | pre-commit | `vcs` already does this |

The common set is a **fallback**. `vcs` uses it only when the project declares no hook for
that check. When the project declares a hook, the project wins. `vcs` runs the declared
command and not its own.

`vcs` does the first two rows and the last row today. The rest of the set is the new work. For
a Go project such as this one, the set also holds `gofmt -l`, `go vet`, and `go test` on the
changed packages. These come from the gate table in `CLAUDE.md`, not from a hook.

## Design

### Detect

`vcs hooks detect` builds one list of checks from four sources, in this order. A check from
an earlier source hides the same check from a later source.

1. **`hk.pkl`.** The hooks and the steps. See "Reading hk.pkl" below.
2. **`mise.toml`.** The `[tools]` table gives the pinned versions. The `[tasks]` table gives
   named commands. A task named `check`, `lint`, `test`, or `hooks` is a gate command.
3. **Hook files.** Any executable file in `core.hooksPath`, or in `.git/hooks`, that is not a
   `.sample` file. `printshop` needs this for `.githooks/`. It also reads `scripts/vcs-checks.sh`, which the shell script `vcs-commit.sh` runs for the project's own checks.
4. **The common set.** The built-in checks in the table, for any check not yet found.

`vcs` also reads the `CLAUDE.md` gate table when it has a `Check` and a `Command` column. It
reports a command in the table that no hook runs. It does not run it. A table is prose, so
the risk of a wrong command is too high.

### Reading hk.pkl and mise.toml

`hk.pkl` is a Pkl program, not a data file. It has `local` values, `amends`, spread (`...`),
and string interpolation. Every repository here uses them. A parser for it in Go would copy a
large part of the Pkl language and break on the next feature. So `vcs` does not parse it.

- **When `hk` exists** (on `PATH`, or through `mise exec -- hk`), `vcs` asks hk. It runs
  `hk run <hook> --plan --json` for the plan, and `hk run <hook>` for the run. hk resolves the
  Pkl itself. This is the one source of truth, as it is for CI in `someones.computer`. The
  command and flag names come from `hk run --help` on 1.56.1. The flags differ a little in
  hk 2. The first build step records the flags for each hk version that the survey found.
- **When `hk` is missing**, `vcs` makes a light scan of `hk.pkl`. It finds the hook names
  with the same pattern that `sw-core/scripts/install-git-hooks.sh` uses, and it finds step
  names. It reports "found, not run" and exits 69. A pass from a check that did not run would
  be a false pass. `vcs` prints `mise install` as the fix.

`mise.toml` uses Tom's Obvious Minimal Language (TOML). `vcs` parses it in Go with a TOML library. It reads `[tools]` for the
pinned version of each tool, and `[tasks]` for the commands. It does not install anything. It
runs `mise exec -- <tool>` when a tool is not on `PATH`. A missing tool exits 69, as in the
plan, and prints `mise install`. The `http:` tool source that `printshop` uses for `vcs` itself
is a `[tools."http:..."]` table. `vcs` reads the tool name from it.

### Which stages `vcs` runs

| `vcs` verb | Runs before git | Then calls | Scope |
|---|---|---|---|
| `vcs git commit` | `pre-commit`, then `commit-msg` | `git commit --no-verify` | The staged files |
| `vcs git push` | `pre-push` | `git push --no-verify` | The commits since the upstream |
| `vcs pr create` | `pre-push`, when the branch has an unpushed commit | none | The commits since the base branch |
| `vcs hooks run <name>` | The named hook | none | As the stage says. A flag can widen it |

`post-*` hooks are not checks. `vcs` does not run them. Git still runs them, because
`--no-verify` skips only `pre-commit`, `commit-msg`, and `pre-push`. This matters for the
`sw-core` `pull-advice` step.

`prepare-commit-msg` is out of scope. It changes a message and does not check it.

### Output and exit codes

`vcs` follows the output rules of [vcs-go-cli.md](vcs-go-cli.md#enforcement).

- Each step prints one line on stderr: `vcs: check <hook>/<step>: ok`, `skipped`, or `failed`.
  A step that its `glob` leaves out prints `skipped`. It never prints `ok`.
- A step that fails also prints its own output, indented under its line. A passing step
  prints only its line.
- A last line says how many steps passed, failed, and skipped, and which scope `vcs` used.
- The exit code is 0 when every step passed or skipped. It is 65 when a step failed. It is 69
  when a step could not run: hk, mise, a tool, or the app container is missing. It is 64 for a
  usage error. A check that cannot run never counts as a pass.
- On a failure, `vcs` prints `vcs: next: <the fix>` for an agent. For example it prints
  `mise install`, or the step command to run again.
- `--json` prints the list of steps with their state, as the other verbs do.

### Skipping the hooks without a double run

Three things can run a hook for one commit: `vcs`, then git, then the hook that hk installed.
`vcs` must make git skip its hook after `vcs` ran the checks and they passed.

`vcs` passes `--no-verify` to git **only after its own run passed**. The order never changes.

1. `vcs` runs the stage. If any step fails, `vcs` stops. It does not call git.
2. All steps passed. `vcs` runs `git commit --no-verify` with the user's arguments.
3. Git does not run `pre-commit` or `commit-msg`. `vcs` ran both.

Four rules keep this safe.

- The user has no `--no-verify` flag on `vcs`. The plan says so, and `vcs-guard` refuses the
  flag. `vcs` adds the flag itself, in the call to git, and nowhere else. A user argument
  `--no-verify` or `-n` is still refused with exit 64.
- The staged tree must not change between the run and the commit. `vcs` reads
  `git write-tree` before the run and again just before it calls git. If the trees differ,
  `vcs` runs the stage again. A hook that fixes a file and re-stages it changes the tree, so
  `vcs` needs this check. The hooks of the surveyed repositories set `fix = false`.
- When the user gives no message (`git commit` opens an editor), git writes the message after
  `vcs` ran `pre-commit`. `commit-msg` cannot run on a message that does not exist yet. So
  `vcs` runs `pre-commit` only, calls `git commit` **without** `--no-verify`, and the
  installed `commit-msg` hook runs once. When the project has no `commit-msg` hook, `vcs` reads
  the message file after the editor and runs the check itself. This case is rare for agents.
- When the project has no installed hook, `vcs` still runs the checks and still passes
  `--no-verify`. The result is the same: one run.

A **marker** is the second way. `vcs` sets `VCS_HOOKS_PASSED=<stage>:<tree>` in the
environment of the git call, and a hook shim exits 0 when the value matches. This needs a
change in every hook that a project installed. hk's own shim does not read that variable.
`sw-core` writes its own shim and reads `HK=0`, so it could. But a project would have to
change each shim, and `vcs` could not trust one it did not write. So the marker is not the
first choice. See the open decisions.

**Push** works the same way. `git push --no-verify` skips only `pre-push`. `vcs` ran
`pre-push` first.

**Plain git.** A developer who runs `git commit` without `vcs` still gets the installed hook.
Nothing in this plan changes that. `vcs hooks check` from the plan reports a missing hook.

### Scoping

Every check covers only what changed. `vcs` picks the scope and hands it to hk.

| Stage | Scope | How `vcs` finds it |
|---|---|---|
| pre-commit | The staged files | `git diff --cached --name-only --diff-filter=ACMR -z`. hk does this by default when it gets no scope flag |
| pre-push | The commits since the upstream | `@{upstream}`, then `origin/<default branch>`. Files from `git diff --name-only --diff-filter=d <base>...HEAD`. `vcs` passes `--from-ref <base> --to-ref HEAD` to hk |
| Unknown | The whole tree | `hk run <hook> --all`. `vcs` says `scope: whole tree (no upstream)` |

The fallback to the whole tree happens in three cases. The branch has no upstream and no default branch. The push creates a new branch with no known base. A `git` call that finds the scope fails. A fallback never skips a check. It widens it.

A step that is not given a file list is not scoped by hk. The `glob` of a step only decides
whether the step runs. The table shows how each tool takes a scope.

| Tool | A file list | A diff base | Notes |
|---|---|---|---|
| hk | `[FILES]`, `--files0-from` | `--from-ref`, `--to-ref` | Fills `{{files}}` for a step that uses it |
| ShellCheck | Yes, paths | No | Fits `{{files}}` |
| yamllint | Yes, paths | No | Fits `{{files}}` |
| hadolint | Yes, paths | No | One Dockerfile per call, or a batch |
| actionlint | Yes, paths | No | `someones.computer` and `sw-core` run it on the whole directory. The set is small |
| php-cs-fixer | Yes, with `--path-mode=intersection` | No | `sw-core` does it. Without the flag it checks the whole config |
| PHPStan | Yes, paths | No | `someones.computer` runs the whole project on purpose. A narrow run misses a break in an unchanged file that calls a changed one. The cache makes a warm run fast. `sw-core` also runs it whole |
| Rector | Yes, paths | No | `sw-timetracker` and `someones.computer` run it whole |
| PHPUnit, Paratest | Yes, a path or `--filter` | No | `someones.computer` has no test map in the hook. agent-standards has `scripts/changed-tests.sh`, which maps a changed file to its tests |
| Trivy `fs` | A path | No | Scans a directory. `vcs` should scan the changed files, or the whole tree as the fallback |
| markdownlint-cli2 | Yes, globs or paths | No | |
| Vale | Yes, paths | No | |
| `lint-prose-quality.php`, `lint-ste100.php` | `--staged` | `--base` | Both scopes exist |
| `lint-destructive-migrations.php`, `lint-sdk-staleness.php` | No | `--base` | `BASE_SHA` sets the default |
| `composer validate`, `lint-translations.php`, the wiring check | No | No | A whole-tree check by nature. The `glob` gates it |
| `gofmt -l`, `go vet`, `go test` | Files, or a package path | No | Map each file to its package directory |

Three rules follow.

1. **A step with `{{files}}` gets the changed files.** This is the cheap case.
2. **A step with no file list but a `--base` flag gets the base.** `vcs` sets `BASE_SHA` in the
   environment. Four of the surveyed scripts already read it, with `origin/main` as the
   default.
3. **A whole-tree step runs whole, but only when its `glob` matches a changed file.** `vcs`
   reports it as `ok (whole tree)`, so nobody thinks it was narrow.

A test run is the biggest cost. For `pre-push`, `vcs` runs the project's declared test step.
If the project has a changed-test map, `vcs` uses it. If not, the test step runs whole and
`vcs` says so. A Go project gets `go test` on the changed packages and on the packages that
import them.

## Risks

- **A hook that needs a running stack.** The `sw-timetracker` PHP checks run in a container.
  `vcs` cannot start it. The step fails or stops responding. `vcs` must treat "container not running" as
  exit 69, with the fix `make up`, and not as a lint failure.
- **A different hk version in each repository.** The flag names move between 1.x and 2.x.
  `vcs` runs the hk that the project pins in `mise.toml`, and checks its flags with
  `hk --version`.
- **A hook that fixes files.** A step with `fix = true` would change the tree. `vcs` runs
  `check`, never `fix`, so a fixer never rewrites a file in a commit.
- **The hook environment.** Git exports `GIT_DIR` and `GIT_INDEX_FILE` to a hook. Several
  steps here use `env -u GIT_DIR ...` for that reason. `vcs` runs hk **outside** a hook, so
  it does not set them. Its own git calls must not leak them either.
- **A project with no hk.** The common set and the gate table cover it. It gives a weaker
  guarantee, and `vcs` says so in the output.

## Open decisions

| # | Decision | Options | Recommendation |
|---|---|---|---|
| 1 | How `vcs` skips the hooks | A: pass `--no-verify` after a pass. B: export a marker that a hook shim honours. C: A, with B as a later extra | **A.** It needs no change in any project, and it works with every hook manager. Do B only if a case appears where A is not enough |
| 2 | How `vcs` reads `hk.pkl` | A: run hk. B: write a Pkl parser. C: run hk, with a light scan as a fallback that never counts as a pass | **C.** B copies the Pkl language. The scan only helps `vcs hooks detect` report what exists |
| 3 | What `vcs` does when hk is missing | A: fail with 69. B: run the common set instead. C: fail with 69 and print `mise install` | **C.** A silent fallback hides that the project's own checks did not run. The common set stays for a project with no hk at all |
| 4 | Does `vcs git push` run the slow checks, such as PHPStan | A: yes, whatever `pre-push` declares. B: no, run the fast group only | **A.** The project chose the stage. A slow `pre-push` is the project's call. Print the time of each step, so slow steps show |
| 5 | The `commit` with no `-m` flag | A: run `pre-commit`, let the installed `commit-msg` run. B: refuse the editor, and require `-m` or `-F` | **A** for people. An agent never opens an editor, so B only costs a person |
| 6 | Whole-tree fallback when the scope is unknown | A: widen to the whole tree. B: fail with 69 | **A.** A wide run is slow and safe. A fail blocks work for no reason |
| 7 | A stamp that skips a repeat run | A: none. B: store the passed tree hash in `.git/vcs/`, and skip a run of the same tree | **A** at first. B saves time on a retry after a push failure, but it adds a state file that can lie. Add it when the retry cost shows in use |
| 8 | Run the `CLAUDE.md` gate table | A: parse and run it. B: report only | **B.** A table is prose. It has no standard shape. The `Check`/`Command` shape in `sw-timetracker` is the only one found |
| 9 | Where the common set lives | A: in `.vcs.toml`, with defaults in the binary. B: in agent-standards | **A.** The plan already puts the linter list in `.vcs.toml`. The set is code, so it ships with the binary |
| 10 | Does a CI job run `vcs hooks run pre-push` | A: yes. B: keep `hk check --all` | **B.** `someones.computer` already shares one definition between CI and hooks through hk. `vcs` need not own CI |

## Build order

Each step is one issue with its own pull request. Do them in this order. A later step needs
the earlier ones.

1. **Record the hk flags.** Run `hk run --help` for each hk version found (1.56.1, 1.58.1,
   2.11.1, 2.12.0) and write the plan, JSON, scope, and skip flags in a table. Add a fixture
   `hk.pkl` for tests. No behaviour changes. The table is in [Hook-Flags.md](../Hook-Flags.md).
2. **Read `mise.toml`.** A `pkg/hooks` reader for `[tools]` and `[tasks]`, and the
   `mise exec` fallback to find a tool that is off `PATH`. Add `vcs hooks detect` with the
   mise part only.
3. **Detect hooks.** Add the hk reader (`hk run <hook> --plan --json`), the light scan for a
   missing hk, and the hook-file source. `vcs hooks detect` prints the full list, with
   `--json`.
4. **Resolve the scope.** One function that returns the staged files, the push range, or the
   whole-tree fallback, with a reason string. Test it with real git repositories.
5. **Run a stage.** `vcs hooks run <stage>` runs hk with the scope, prints the step lines,
   and maps results to exit codes 0, 65, and 69. Add the "container not running" case.
6. **Wire `vcs git commit`.** Run `pre-commit` and `commit-msg` first, check for a tree
   change, then call git with `--no-verify`. Handle the no-message case.
7. **Wire `vcs git push` and `vcs pr create`.** Run `pre-push` first, then call git with
   `--no-verify`.
8. **Add the common set as the fallback.** The built-in checks for a project with no hook of
   its own, and the `.vcs.toml` switches. Add the `gofmt`, `go vet`, and `go test` checks for
   Go.
9. **Report and document.** `vcs hooks check` reports a missing or stale installed hook. Write
   the command pages, and add a section to the Enforcement part of
   [vcs-go-cli.md](vcs-go-cli.md#enforcement).

The session `vcs-hk-precommit` adds this repository's own `hk.pkl` and `mise.toml`. Step 3 can
use that file as its first real fixture.
