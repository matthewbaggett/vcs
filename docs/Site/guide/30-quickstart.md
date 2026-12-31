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

`vcs` keeps each token and each web session in one encrypted file, `secrets.vault`, in its config
directory. That is `~/.config/vcs` on Linux, or the value of `VCS_CONFIG_DIR`. No password and no
prompt opens it.

| Key of the file | Place | When |
|---|---|---|
| In the keyring | The system keyring | A keyring service answers |
| In a key file | `~/.local/share/vcs/keys/` | No keyring answers. Setup asks first, and `--yes` accepts |

A key file protects less than a keyring. Read [what the encryption
protects](concepts.md#what-the-encryption-protects).

`vcs auth status` says where the key is, and names each secret. It never prints a value. `vcs auth
logout` deletes a token, and `vcs session logout` deletes a web session. The file `.vcs-auth.json`
in a checkout holds no token, and `vcs` keeps git away from it.

You can also export a token. For Forgejo and Gitea, use `VCS_TOKEN`, and name your server in
`VCS_HOST`. For GitHub, use `GITHUB_TOKEN`.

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
