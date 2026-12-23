# Concepts

## Drivers

A driver talks to one kind of forge. `vcs` has two drivers.

| Driver | Forges | Token variable |
|---|---|---|
| Forgejo | Forgejo and Gitea | `VCS_TOKEN`, then the tea login for the host |
| GitHub | github.com | `GITHUB_TOKEN`, then `GH_TOKEN` |

Forgejo and Gitea share one driver, because their web interfaces match. GitHub Enterprise has no
driver yet.

## Forge detection

`vcs` asks the host once what forge it runs. It saves the answer in the config directory, in a file
named `forge-<host>`. Later runs read the file and make no extra call.

## Optional calls

A driver holds a core set of calls. Some calls are optional: edit a pull request, merge, edit an
issue, manage labels, manage milestones, track time, and rename a branch. A driver that lacks one
makes the verb exit 69. The hint then tells the agent to stop and ask.

## Agents and people

`vcs` treats a caller as an agent when you pass `--agent`, when you export `VCS_CALLER=agent`, or when it sees
`CLAUDECODE=1` or `CLAUDE_CODE_ENTRYPOINT`. An agent gets one line on stderr after each run:

```text
vcs: next: <hint>
```

A person at a terminal never sees that line. Use `--human` to force it off.

## Text checks

Each verb that sends text runs the prose lint first. A failed lint exits 65 and sends nothing. The
verb also refuses text that holds an AI credit line. See [Language
enforcement](language-enforcement.md).

## Sessions

Some actions have no token API, such as the project board. A web session covers them. Run
`vcs session login`, or `vcs session import`. A verb that needs a session and finds none exits 77.

## Security model

`vcs` sends a token or a cookie only in the header of a request. It never prints a token.

A verb takes the first token that it finds, in this order.

| Order | Source |
|---|---|
| 1 | `VCS_TOKEN`, or the file that `FORGEJO_TOKEN_FILE` names. For GitHub, `GITHUB_TOKEN`, then `GH_TOKEN` |
| 2 | The token that `vcs auth setup` kept for this repository |
| 3 | The token that `vcs auth setup` kept for its owner |
| 4 | The token that `vcs auth setup` kept for the whole host |
| 5 | The tea login for the host. Forgejo and Gitea only |

With no token, the Forgejo driver reads the user name and password of the host from `~/.netrc`, or
from the file that `NETRC` names. `vcs` warns when other users can read that file.

`vcs auth setup` also looks in fj, gh, and the git credential helpers. It copies a token from there
only when you say yes.

### Stored files

The config directory is `VCS_CONFIG_DIR`, or else the `vcs` folder of your user config directory.
On Linux that is `~/.config/vcs`.

| What | Where | File mode |
|---|---|---|
| A token | The system keyring. With no keyring, a file under `tokens/` | 0600 |
| The web session of a host | `session.<host>.json` | 0600 |
| The hosts that setup stored | `auth.json`. It holds no token | 0600 |

### Rotation

1. Make a new token on the forge.
2. Run `vcs auth setup --new`.
3. Delete the old token on the forge.

To remove what `vcs` stored, run `vcs auth logout`. To end a web session, run `vcs session logout`.

### Error text

A failed call shows the reason that the host gave, cut at 200 characters. `vcs` hides each token
that it can recognise in that text.

## Output

Each verb prints plain text that a script can read. The page of each verb names its output. See
[Commands](commands.md).
