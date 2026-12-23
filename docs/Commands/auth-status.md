# The `vcs auth status` command

Show which source gives the token of this repository on each forge, and test it with read calls. It says whether the keyring or a file holds a stored token, and it lists each secret file of vcs: token files and web session files. It never prints a token.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs auth status [--host <host>] [--repo <owner/name>]
```

## Output

One row for each forge: the host, the kind, the source, and the result. The places of stored tokens and the secret files go to standard error.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs auth status
git.example.com	forgejo	tea	ready as maria
write access is not tested. The verbs need write:repository, write:issue, and write:package
git.example.com: the token is in the file /home/maria/.config/vcs/tokens/git.example.com
Secret files of vcs. Each is readable text with no encryption, and only your user can read it:
  /home/maria/.config/vcs/tokens/git.example.com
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
