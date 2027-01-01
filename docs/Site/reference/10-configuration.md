# Configuration

`vcs` reads its settings from flags and from environment variables. The prose lint also reads a
`.vcs.yml` file. See [Language enforcement](language-enforcement.md#advisory-findings).

## Global flags

| Flag | Effect |
|---|---|
| `--caller agent` | Treat the caller as an agent. Print the hint line |
| `--caller human` | Treat the caller as a person. Print no hint line |
| `--repo <owner/name>` | Use this repository, not the one of `origin` |
| `--host <host>` | Use this forge host, not the one of `origin` |
| `--vale-config <path>` | Use this Vale config for the prose lint, and read the `.alexrc` and `.vcs.yml` from its folder |

## Environment variables

| Variable | Used for | Default |
|---|---|---|
| `VCS_TOKEN` | The token for Forgejo and Gitea. It wins over the tea login. It goes to a chosen server only | none |
| `VCS_HOST` | The servers that you choose, with commas between them. See [chosen servers](concepts.md) | none |
| `FORGEJO_TOKEN_FILE` | A file that holds the token for Forgejo and Gitea. `VCS_TOKEN` wins | none |
| `TEA_CONFIG` | The path of the tea config file. Without `VCS_TOKEN`, `vcs` reads the token of the tea login for the host from it. `vcs` only reads this file, and it never prints the token | `~/.config/tea/config.yml` |
| `GITHUB_TOKEN` | The token for GitHub. It wins over `GH_TOKEN` | none |
| `GH_TOKEN` | The token for GitHub, when you give no `GITHUB_TOKEN` | none |
| `VCS_USER` | The user name for `vcs session login` | none |
| `VCS_PASSWORD` | The password for `vcs session login` | none |
| `VCS_CONFIG_DIR` | Where `vcs` keeps the vault and the forge cache | `os.UserConfigDir()/vcs` |
| `VCS_NO_KEYRING` | When set, `vcs` does not use the system keyring. The key of a new vault goes to a file. A test sets it | none |
| `XDG_DATA_HOME` | Where the key file of the vault goes, in `vcs/keys`, with no keyring | `~/.local/share` |
| `VCS_HEAL_LABEL` | The label of `vcs pr heal` | `➕healing` |
| `VCS_VALE_CONFIG` | The same as `--vale-config`. The flag wins | none |
| `VCS_CALLER` | Set to `agent` or `human` | detected |
| `CLAUDECODE` | When `1`, the caller is an agent | none |
| `CLAUDE_CODE_ENTRYPOINT` | When set, the caller is an agent | none |
| `OPENCODE`, `AGENT` | When `1`, the caller is an agent | none |
| `AI_AGENT` | When set, the caller is an agent | none |
| `VCS_SESSION` | The name of the session that owns a list of `vcs subscribe` | the session id of Claude Code or OpenCode |
| `VCS_WATCHER` | Set to `off` so that each command reads the forge itself | the watcher runs |
| `VCS_TRACE` | The value of `--trace`, when you give no flag | none |
| `VCS_NO_UPDATE_CHECK` | When set, `vcs` does not look for a new release | checks once a day |
| `NETRC` | The netrc file to read when you give no token | `~/.netrc` |

Never put a token in a command line or in a commit. Set it in the environment.
