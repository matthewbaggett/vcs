# Quickstart

This page takes you from a new install to a merged change.

## 1. Make a token

Run the setup step in your checkout. It finds a token that is on your machine, and keeps a copy.
With none, or with `--new`, it opens the token page of your forge. It keeps the token
that you paste for this repository only, unless you give `--host-wide`.

```bash
vcs auth setup
```

### Where `vcs` keeps a secret

| Secret | Place | When |
|---|---|---|
| A token | The system keyring | A keyring service answers |
| A token | `tokens/<name>` in the config directory of `vcs` | No keyring answers. Setup asks first, and `--yes` accepts |
| A web session cookie | `session.<host>.json` in the config directory | Each `vcs session login` or `import` |

The config directory is `~/.config/vcs` on Linux, or the value of `VCS_CONFIG_DIR`. Each file is
readable text with no encryption. Only your user can read it. A Linux session with no Secret
Service, such as a window manager with no keyring program, has no keyring.

`vcs auth status` lists each of these files. When a keyring answers later, run `vcs auth setup`
again. It moves the token there and deletes the file. `vcs auth logout` deletes both copies of a
token. The file `.vcs-auth.json` in a checkout holds no token, and `vcs` keeps git away from it.

You can also export a token. For Forgejo and Gitea, use `VCS_TOKEN`. For GitHub, use
`GITHUB_TOKEN`.

See [Configuration](configuration.md) for each variable.

## 2. Work in a checkout

`vcs` reads the `origin` remote of the current directory. It finds the host and the repository from
that remote. To name them yourself, pass `--host` and `--repo`.

## 3. Make a branch and a commit

```bash
vcs git branch create feature/my-change origin/main
vcs git commit -m "Add the thing" -m "Say why in the second message"
vcs git push origin feature/my-change
```

## 4. Open a draft pull request

```bash
vcs pr create "Add the thing" --head feature/my-change --body-file body.md --draft
```

## 5. Watch the checks, then mark it ready

```bash
vcs pr watch 12
vcs pr ready 12
```

`vcs pr watch` exits 0 when every check passes. It exits 1 when one fails. Use it to wait.

## 6. Read what failed

```bash
vcs ci failed 12
vcs ci log <job-id> --tail 50
```

## Next

Read [Concepts](concepts.md), then browse [the command list](commands.md).

## Next

See [the work loop](work-loop.md) for the order of the commands.
