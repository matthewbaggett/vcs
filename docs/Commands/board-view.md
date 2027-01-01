# The `vcs board view` command

Show the cards of one board.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs board view <board-id> [--json]
```

## Output

One row for each card: column id, column title, item id, number, title. A column with no cards gives no row.

## Forges

| Forgejo | Gitea | GitHub |
|---|---|---|
| yes | yes | yes |

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs board view 5
11	To do	201	16	Add the board
12	Doing	202	14	Fix the retry
```

## Flags

| Flag | Meaning |
|---|---|
| `--json` | Print one object on each line, with the names of the columns as fields. |

## Exit codes

- 0 shown
- 1 the call failed or the board is not found
- 64 usage error
- 69 no usable driver

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | get the board id again with vcs board list |
| ok | move a card with vcs board move <board-id> <column> <n> |
| unavailable | stop and ask the user. This host has no board support |
| usage | give one board id |
