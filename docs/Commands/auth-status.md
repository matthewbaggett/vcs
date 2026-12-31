# The `vcs auth status` command

Show which source gives the token of this repository on each forge, and test it with read calls. It says whether the vault or the keyring holds a stored token, where the key of the vault is, and which tokens and web sessions vcs holds. It moves nothing: an old token file moves into the vault at the next sign-in or sign-out. An old session file moves only at session login, import, or logout of its host. It never prints a token.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs auth status [--host <host>] [--repo <owner/name>]
```

## Output

One row for each forge: the host, the kind, the source, and the result. The places of stored tokens and the names of the stored secrets go to standard error.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs auth status
git.example.com	forgejo	tea	ready as maria
write access is not tested. The verbs need write:repository, write:issue, and write:package
git.example.com: the token is in the vault /home/maria/.config/vcs/secrets.vault (encrypted; its key is in the system keyring)
vcs holds these secrets in the vault /home/maria/.config/vcs/secrets.vault (encrypted; its key is in the system keyring):
  token of git.example.com
```

## Exit codes

- 0 each forge has a token that works
- 1 a forge has no token that works, or a call failed
- 64 usage error
- 69 no forge here has a driver

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | stop and ask the user to run vcs auth setup |
| ok | none |
| unavailable | stop and ask the user. This host has no driver yet |
| usage | run vcs auth status |
