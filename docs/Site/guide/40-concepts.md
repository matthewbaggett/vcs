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
named `kind-<host>`. Later runs read the file and make no extra call.

## Optional calls

A driver holds a core set of calls. Some calls are optional: edit a pull request, merge, edit an
issue, manage labels, manage milestones, track time, and rename a branch. A driver that lacks one
makes the verb exit 69. The hint then tells the agent to stop and ask.

## Agents and people

`vcs` treats a caller as an agent when you pass `--caller agent`, when you export `VCS_CALLER=agent`, or when it sees
`CLAUDECODE=1`, `CLAUDE_CODE_ENTRYPOINT`, `OPENCODE=1`, `AGENT=1`, or `AI_AGENT`. An agent gets one line on stderr after each run:

```text
vcs: next: <hint>
```

A person at a terminal never sees that line. Use `--caller human` to force it off.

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
| 5 | The token of `gh` for the host. github.com only |

The token of `gh` can reach every repository of your account. `vcs` reads it from the files of
`gh`, or from its keyring entry. It never runs `gh`, and `vcs auth logout` leaves it in place.

## Chosen servers

The remote of a checkout can name any server. So `VCS_TOKEN`, the file of `FORGEJO_TOKEN_FILE`,
a netrc default entry, and `VCS_PASSWORD` go to a server that you chose, and to no other. A
server counts as your choice when one of these is true.

- `tea` or `fj` has a login for it.
- `vcs` stored a key for it.
- A `machine` line of the netrc file names it.
- `VCS_HOST` names it.
- A CI job runs on it, as `GITHUB_SERVER_URL` or `FORGEJO_SERVER_URL` says.

For another server, `vcs` sends no token and tells you how to change that. The GitHub variables apply to
`github.com` only, so this rule does not change them.

With no token, the Forgejo driver reads the user name and password of the host from `~/.netrc`, or
from the file that `NETRC` names. `vcs` warns when other users can read that file.

`vcs auth setup` also looks in fj, gh, and the git credential helpers. It copies a token from there
only when you say yes, or with `--yes`.

### Stored files

The config directory is `VCS_CONFIG_DIR`, or else the `vcs` folder of your user config directory.
On Linux that is `~/.config/vcs`.

| What | Where |
|---|---|
| Each token and each web session | `secrets.vault`, with 256-bit encryption |
| The key of that file | The system keyring. With no keyring, a file under `~/.local/share/vcs/keys/` |
| The hosts that setup stored | `auth.json`. It holds no token |

`XDG_DATA_HOME` moves the key directory. On Windows it is under `LOCALAPPDATA`. Each file that
`vcs` writes here has mode 0600. Windows does not apply that mode, so the permissions of your user
folder guard the files there.

No password and no prompt opens the vault. The file names the place of its key, so a later
release can add a password as another place.

### What the encryption protects

| Threat | Key in the keyring | Key in a file |
|---|---|---|
| Someone reads a copy of the config directory, such as a synced or committed dotfile | Protected | Protected |
| Someone reads a copy of your whole home directory | As safe as your keyring | Not protected. The copy holds the key |
| A program that runs as your user | Not protected. It can ask an open keyring | Not protected. It can read both files |

The table covers the vault only. The old secret files below are readable text until `vcs` moves
them.

A key in a file does not make the secrets safe from a program that you run. An agent session is
such a program. The environment variables of a token are never in the vault.

### When you lose the key

A missing or wrong key stops each verb from reading the vault. `vcs` changes nothing, and says
what is wrong. Restore the key, or delete `secrets.vault` and sign in again.

A key in the keyring needs that keyring. A shell with no keyring service, such as some SSH
logins, cannot open such a vault. Export the token there instead.

| `vcs` says | Cause | What to do |
|---|---|---|
| The keyring gave no key | The keyring stays closed, or this shell has none | Open the keyring, or run from your desktop session |
| It cannot read the key file | Someone moved or deleted the key file | Put the file back under the key directory |
| The key does not open it | The vault and the key do not match, as after a partial restore | Restore both from one backup |
| Damage to the file | Something cut or changed the file | Restore it, or delete it and sign in again |
| A newer `vcs` wrote it | An older copy reads a newer file | Run `vcs update`. Do not delete the file |

With no backup, a lost key means that you sign in again. Make a new token on the forge, and
delete the old one there.

### How the vault works

- The file holds its format number, the place of its key, and the ID of the key. Those three are
  readable. The names and the values of the secrets are not.
- The cipher uses a key of 256 bits. It also checks the three
  readable fields, so a change to one of them stops the read.
- A write takes a lock on `secrets.vault.lock`, and replaces the file in one step. A read takes
  no lock.
- A crash can leave a `secrets.vault.<number>` file. It holds no readable secret, and you can delete it.
- The last sign-out removes the file and its key.
- A move of the key to the keyring makes a new key. The debug log of the old key moves to a
  `.old` file, and no key opens it after that. The last sign-out has the same effect.

### Old secret files

An earlier `vcs` kept each token in `tokens/<name>` and each session in `session.<host>.json`,
as readable text. A read uses such a file and leaves it in place. The next sign-in or sign-out
moves each token file into the vault. A session file moves only at `vcs session login`, `import`,
or `logout` of its host. `vcs` deletes a file only after the vault reads back. A token that an
earlier `vcs` kept in the keyring moves at the next `vcs auth setup`, when the keyring can hold
the key.

A `vcs` up to v0.0.16 cannot read the vault. With a newer one, a sign-in or a sign-out deletes the
old token files. A session login, import, or logout deletes the old session file. The older copy
then reports `no session`. Update each copy of `vcs` on the machine, and each version that a
project pins, at the same time. A version manager, such as mise, runs the version of the current
folder. `vcs version` in that folder shows which one.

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
