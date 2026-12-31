# Client and server

This page says which part of `vcs` is a client, which part is a server, and what each one does.

## The parts

`vcs` has no server of its own to install or host. Two servers take part, and each `vcs` command
is their client.

| Part | Runs where | What it is |
|---|---|---|
| Client | Your machine | Each `vcs` command that you, an agent, or a CI job runs |
| Watcher | Your machine, as your user | A small server in the background, from the same binary. It runs only while clients need it |
| Forge | The host of your repository | Forgejo, Gitea, or GitHub, with its web interface |

![The client runs git and reads and writes the forge. For pr watch and pr events, the client also talks over a private socket to the watcher on the same machine. The watcher only reads the forge.](images/client-server.svg)

## Who does what

| Job | Client | Watcher | Forge |
|---|---|---|---|
| Read the arguments and print the output | Yes | | |
| Check the text before a send | Yes | | |
| Run git, hooks, and the conflict check | Yes | | |
| Send a change, such as a comment or a merge | Yes | | |
| Find and keep tokens and sessions | Yes | | |
| Read a pull request again and again for `pr watch` and `pr events` | Only with no watcher | Yes | |
| Decide which event needs action | Yes | | |
| Keep the repository, pull requests, and issues | | | Yes |
| Run CI, and protect branches | | | Yes |
| Permit or refuse a call by its token | | | Yes |

The client does the work of each command. The watcher only spares the forge from repeated reads.
Every other command goes from the client straight to the forge. `pr watch` also reads the CI jobs
from the forge itself.

## How the client and the watcher talk

![A client starts the watcher when none runs, says hello, and sends a watch request with its token. The watcher reads the forge and sends a snapshot. It reads again after the interval and sends a new snapshot only when the state changed.](images/watcher-talk.svg)

1. `vcs pr watch` or `vcs pr events` looks for the socket of the watcher. With none, it starts
   `vcs watcher run`. On Linux with systemd, the watcher runs as its own unit.
2. The two say hello with a protocol number. A different number ends the talk with an error.
3. The client names one pull request and hands over the token that it found.
4. The watcher reads the forge and sends a snapshot. Clients that watch the same pull request with
   the same token share each read.
5. The client compares the snapshot with what it saw before, then decides what to print and which
   exit code to use.

The shortest time between two timed reads of one pull request is 10 seconds. A new client gets a
fresh read, not an old answer.

## Safety of the watcher

| Rule | Detail |
|---|---|
| Only your user can reach it | The folder and the socket refuse other users, and a client checks that before it connects |
| No network port | It listens on a local socket only |
| Token in memory only | The client sends it over the socket. The environment of the watcher holds no token variable |
| Read only | It never writes to the forge and never runs git |
| Stops by itself | After 10 minutes with no client, or when the binary changes on disk |

## When there is no watcher

A client that cannot start or reach the watcher reads the forge itself, so the command still
works. Set `VCS_WATCHER=off` to do that always.

| Command | Job |
|---|---|
| `vcs watcher status` | Show the version, process number, start time, and count of clients |
| `vcs watcher stop` | Stop it |
| `vcs watcher run` | Run it in this terminal. You seldom need this |
