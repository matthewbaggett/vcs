# The `vcs watcher run` command

Run the watcher in this terminal: the one background process of a user. It opens a socket that only you can open. The socket is in XDG_RUNTIME_DIR, else in the cache folder. It stops after 10 minutes with no client. It also stops when another file takes the place of its binary, as an update does. A command that waits on it then starts the new one. You do not need to run it: pr watch and pr events start it, and share its reads of the forge. While it runs, each other command sends its requests through it. The command still builds each request and reads the answer, and the watcher keeps neither the request nor its token. A write goes once. When the watcher loses the answer to a write, the command says that the result is unknown. Set VCS_WATCHER=off to stop that, so each command calls the forge itself.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs watcher run
```

## Output

Nothing.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs watcher run
```

## Exit codes

- 0 stopped
- 1 a watcher already runs, or the socket did not open
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read what vcs printed. See the watcher with vcs watcher status |
| ok | none |
| unavailable | none |
| usage | run vcs watcher run with no argument |
