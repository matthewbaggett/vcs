# The `vcs session login` command

Sign in to the Forgejo web interface and keep the session. Some verbs, such as ci rerun, need it because the token API cannot do them. It asks the server to remember the login, for 31 days on a default server, and then renews a dead session with no prompt. With a good session, it says so and asks nothing. In a terminal it asks for the user name and the password, and hides the password. It offers the user name of a tea or fj login, or of the token that vcs stored. First it offers what the machine holds: the remember cookie of Firefox, Chrome, Chromium, or Brave, then the password in the keyring. It asks before it reads either one. The search uses sqlite3, and secret-tool or security. It works on Linux and macOS. With a second factor, it asks for the session cookie of your browser at a hidden prompt. A script sets VCS_PASSWORD and passes --user. That password goes to a chosen server only, such as one that VCS_HOST names. The password never goes in an argument. The session cookie goes into the encrypted file of vcs, so you have no key to keep.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs session login [--user <name>]
```

## Output

`ok`.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ VCS_PASSWORD=... vcs session login --user maria
ok
```

## Flags

| Flag | Meaning |
|---|---|
| `--user` | The user name. VCS_USER, then FORGEJO_USER, is the fallback. The password comes from VCS_PASSWORD, then FORGEJO_PASSWORD. Only login takes --user. |

## Exit codes

- 0 signed in
- 1 the server refused the login, or the account needs a second factor
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | stop and ask the user. For a second factor the user runs vcs session import |
| ok | none |
| unavailable | none |
| usage | stop and ask the user to run this command. Never put a password in a command |
