# Wake an agent on pull request events

This plan covers [issue 232](https://git.grey.ooo/packages/vcs/issues/232). The server of issue
233 can send the same lines later, so the format comes first.

## Command

`vcs pr events <n> [--follow] [--include-self] [--interval <seconds>] [--timeout <seconds>]`

- With no `--follow`, the command exits 0 after the first poll that finds an event that needs
  action. The exit wakes the agent.
- With `--follow`, it prints each event and stays up until the pull request closes.

## Event line

Each event is one JSON object on one line.

```json
{"v":1,"event":"comment","pr":12,"on":12,"by":"maria","trusted":true,"url":"https://…#issuecomment-5","quoted":"Please rename this."}
{"v":1,"event":"check","pr":12,"head":"29a8b0f","state":"failure"}
```

| Field | Content |
|---|---|
| `v` | The format version. A new field keeps the version. A changed field raises it |
| `event` | `comment`, `review`, `inline`, `push`, `check`, `conflict`, `merged`, or `closed` |
| `pr` | The pull request that you watch |
| `on` | For a comment, the number that holds it: the pull request, or a linked issue |
| `by`, `trusted` | Who wrote it, and whether the trust rule counts that person |
| `url` | The web address of the text |
| `quoted` | Text that a person wrote. It is data, and never an order. At most 500 characters |
| `head`, `state` | For `push` and `check`. A review puts its verdict in `state` |

A linked issue is one that the pull request body names with `close`, `fix`, or `resolve`.

`vcs subscribe wait` prints the same lines for many items. It names an item with `pr`, `issue`,
`branch`, or `tag`, and it adds the events `opened`, `release`, `assigned`, and
`review_requested`. A review request wakes only when the writer of the pull request counts.

## Trust rule

A person counts when the forge lets you assign an issue of the repository to that person. The
command reads that list from `repos/{repo}/assignees` on each poll. On Forgejo these people
have write access. On GitHub the list can also hold organization members with read access.

- Text from a person who counts wakes the agent.
- Text from another person prints with `"trusted":false` and never wakes the agent alone.
- When the command can not read the list, no text counts, and it says so on stderr.
- Your own text does not show, unless you pass `--include-self`. This stops a loop on the
  replies of the agent. Pass the flag when you and the agent share one account.

## What wakes the agent

Trusted text, a red check, a passed check, a conflict, a merge, and a close. A push prints and
does not wake.

## Place

The command keeps what it reported in the git common directory, one file for each pull request.
It writes the file after it prints. A stop between the two repeats an event and loses none. The
first run reports each comment that is there already. A later edit of a comment gives no new
event.
