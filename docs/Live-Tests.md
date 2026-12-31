# Live tests

The unit tests fake the forge. They check what `vcs` sends and prints. They cannot check how a
real server answers. The live suite in `live/` can. It builds the binary and runs it on a
real repository.

## What it covers

| Test | Verbs |
|---|---|
| `TestHelpOfEveryVerb` | `vcs help` for each page in `docs/Commands` |
| `TestIssues` | `issue create/view/edit/list/top/newer/timeline`, `comment add/edit/delete/list`, `time add/list/total`, `attach`, `milestone create/list/view`, `label create/list/rename` |
| `TestGuards` | The lexi check, the credit guard, a usage error, a missing issue |
| `TestGitAndPullRequests` | `git branch/commit/push/merge`, `pr create/ready/draft/edit/status/statuses/bind/tick/heal/merge/close` |
| `TestCI` | `workflow dispatch`, `ci runs/jobs/log/artifacts/rerun/failed`, `pr watch` |
| `TestSecretsAndPackages` | `secret set/list/delete`, `package upload/list/delete` |
| `TestReviewVerbs` | `pr review`, `pr feedback list`, `comment edit/delete` on an inline comment, and the exit 69 of `comment reply` and `thread resolve` on Forgejo |
| `TestReadOnlyVerbs` | `protection list`, `board list`, `stopwatch list`, `session status`, `runners list` |

The live suite does not cover these:

- `session login`, `import`, and `logout`, and `board add`, `view`, and `move`.
- `pr rebase`, `pr events`, and `pr feedback seen`.
- `ci artifact get`, `ci graph`, `ci notify`, `ci watch`, and `ci dispatch`.
- `stopwatch start`, `stop`, `cancel`, and `records`.
- `git pull`, `rebase`, and `stash`.
- The `release`, `auth`, `lint`, `hooks`, `check`, `watcher`, and `subscribe` verbs.
- `doctor`, `guard`, `update`, `docs`, `site gen`, and the GitHub write verbs.

The offline tests in [Offline-Tests.md](Offline-Tests.md) cover a few git verbs and usage
errors with no token. The unit tests cover the rest.

## Run it

The suite runs only with the `live` build tag and a token. Without `VCS_TOKEN` it skips.

```bash
VCS_TOKEN=<token> VCS_HOST=git.grey.ooo go test -tags live ./live/ -count=1 -timeout 15m -v
```

| Variable | Default | Meaning |
|---|---|---|
| `VCS_TOKEN` | none | A token that can write to the test repository |
| `VCS_LIVE_HOST` | `git.grey.ooo` | The forge host |
| `VCS_LIVE_REPO` | `geusebio/vcs-scratch` | The throwaway repository |
| `VCS_LIVE_CI` | none | Set it to `0` to skip `TestCI` on a server with no runner |
| `VCS_LIVE_WORKFLOWS` | `.forgejo/workflows` | The folder that the forge reads workflows from |
| `VCS_LIVE_SESSION` | none | Set it to `0` to skip the rerun test on a server with no web login |
| `VCS_LIVE_THREADS` | none | Set it to `1` on a server that replies to and resolves review threads, such as Gitea |

## Run it on a throwaway forge

`test/forge/forge.sh` starts a new Forgejo or Gitea in Docker. It makes a user, a token, and
a scratch repository. It runs the suite, then removes the server and all its data. No real
forge and no token of yours takes part.

```bash
test/forge/forge.sh test forgejo
```

```bash
test/forge/forge.sh test gitea 1.26 -- -run TestIssues -v
```

```bash
test/forge/forge.sh matrix
```

| Command | What it does |
|---|---|
| `test <forge> [version]` | Starts, seeds, runs the suite, and removes. Flags after `--` go to `go test` |
| `matrix` | Runs `test` for each version in the script, and names each one with a new difference |
| `up <forge> [version]` | Starts and seeds, and leaves the server up |
| `down [forge]` | Removes one server, or all servers |

It needs Linux, Docker with Compose, `openssl`, `curl`, and Go. The first run of a version
pulls its official image.

After `up`, the settings of the server are in `test/forge/.state/<forge>/env`. That file holds
the token of the throwaway server.

### How the stack works

- `test/forge/compose.yml` has one service for each forge. All data is in memory.
- Forgejo answers on `127.0.0.2:443` and Gitea on `127.0.0.3:443`. `vcs` talks `https` only, and
  it drops the port when it reads a remote address, so the port must be 443.
- The script makes a certificate for each run. `SSL_CERT_FILE` and `GIT_SSL_CAINFO` make `vcs`
  and git trust it.
- The suite runs with an empty home folder. It reads no login, token, or git setting of yours.
- Docker mounts the data folder with `exec`. Without it, git skips each server hook, and no pull
  request shows as merged.
- Each forge gets its own CI runner in the stack. A job runs inside the runner container, with
  no Docker socket.
- A rerun of a Forgejo job needs a web login. The stack has none, so `VCS_LIVE_SESSION=0`
  skips that one test there. Gitea reruns a job with the token.

### Run by the workflow

`.forgejo/workflows/forge.yml` runs `test` for each forge and version on each pull request. Each
one is a check of its own. A job runs in a container and uses the Docker of the runner. It sets
`FORGE_CI=1`, which changes the stack:

- The server speaks `http`. The job joins its network, and `test/forge/proxy` ends `https` in
  the job, on the same loopback address as a local run.
- `docker compose cp` puts the runner settings in place, because a job cannot mount a file.
- `FORGE_RUN` gives each job its own names, so jobs on one Docker stay apart.

GitHub has no server image. The unit tests check its driver with recorded answers.

### Known differences

Some verbs still differ from a real server. `test/forge/known/<forge>-<version>` names each test
that such a difference turns red, one name on each line, with the reason after `#`.

| A run finds | Result |
|---|---|
| Only the tests in the list red | Exit 0 |
| A red test that the list does not name | Exit 1 |
| A test in the list that passes | Exit 1. Remove its line |

A run with `go test` flags other than `-v` can leave tests out, so it looks for new red tests only.

### Add a version

Add the image tag to the line of the forge in `versions`, in `test/forge/forge.sh`.

### Add a forge

1. Add one service to `test/forge/compose.yml`, on the next loopback address.
2. Add one line to `address`, `cli`, `version_var`, and `versions` in `test/forge/forge.sh`.
3. Add its name to `FORGES`.

A forge with another command to make a user also needs its own seed step in `up`. GitHub has no
image that you can run yourself, so it stays out.

## Scratch repositories

| Forge | Repository | State |
|---|---|---|
| Forgejo | `geusebio/vcs-scratch` on `git.grey.ooo` | Exists. The live suite uses it |
| GitHub | none yet | Create a private repository. No test reads it yet |

The GitHub scratch repository is for the verbs that only GitHub supports: `comment reply`,
`thread resolve`, `thread unresolve`, and the inline fallback of `comment edit` and `comment
delete`. Until a repository exists, those verbs have unit tests only. Use a token that can write
to the scratch repository and nothing else. Never push the `vcs` source to it.

Never point `VCS_LIVE_REPO` at a real project. The suite opens and merges pull requests, and it
pushes to `main` of that repository.

## How it works

- `TestMain` builds `cmd/vcs` and clones the repository into a temporary folder. It deletes the
  folder at the end.
- The suite runs the binary from the clone, which has no `.vale.ini`. Only the lexi check and the
  credit guard run on the text it sends.
- Each run adds a time stamp to every name it creates, so two runs never collide.
- The first run of `TestCI` lands `.forgejo/workflows/live.yml` on `main` of the repository. The
  runs poll the real runner, so a full run takes about two minutes.
- Cleanup: the suite closes its issues, merges or closes its pull requests, deletes its
  branches, and deletes its secrets and packages. The forge has no delete verb for a label or a
  milestone, so those stay. Their names carry the time stamp.

## When a live test fails

A live failure means the real server did something that the fake server did not. Fix the verb.
Then update the fake so it matches the real answer. Do not weaken the live test.
