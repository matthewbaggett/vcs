# Language enforcement

`vcs` checks the words of each text before it sends the text. The check is the core of the tool.
It runs in the binary. It needs no Node, no Vale install, and no extra program on the path.

## What it does

Each verb that sends text runs the checkers first. Issue bodies, pull request bodies, comments,
and commit messages all count. A text with one finding goes nowhere. The verb exits 65 and prints
each finding on stderr.

| Checker | What it finds | Where the rules come from |
|---|---|---|
| lexi | Insensitive and inconsiderate words, and profanity | The rules of [alex](https://github.com/get-alex/alex), in a Go port |
| Vale | Prose that breaks the style rules, such as ASD-STE100 | The `.vale.ini` of the working directory |
| Credit guard | An AI credit line in a commit message or a pull request body | Built into `vcs` |
| Staged Markdown | The Vale findings of each staged `.md` file | The `.vale.ini` at the top of the repo, and the index of git |

`vcs git commit` runs the staged Markdown check after the message lint. It reads each file from
the index, not from the working tree. A finding exits 65. A Vale that cannot start or run also
exits 65. A repo with no `.vale.ini`, or an index with no `.md` file, passes with a note.

The checkers run in this order, and `vcs` sorts the findings by line and column. Each finding
names the checker, the position, the message, and the rule.

```text
vcs: lint: <checker>:<line>:<column>: <message> (<rule>)
vcs: lint: 1 finding(s). Nothing was sent
```

## Strict by design

- A checker that fails to run makes the verb exit 65. A text that no checker saw never goes out.
- A checker that cannot start stops `vcs` with exit 69, before the verb runs.
- By default there is no warning tier. Vale reports each match, whatever its severity. Each match
  is a finding. A project can change this for a named style. See [Advisory findings](#advisory-findings).
- An agent cannot skip the check. The lint runs inside the verb, not in a separate script that an
  agent can turn off.

## How you set it up

| You want | Do this |
|---|---|
| Inclusive-language checks | Nothing. lexi always runs. Add an `.alexrc` in JSON or YAML to tune it |
| ASD-STE100 or another Vale style | Put a `.vale.ini` in the working directory. Vale runs when the file exists |
| No Vale | Leave out `.vale.ini`. Only lexi and the credit guard run |

lexi reads the same `.alexrc` options as alex. See [Dependencies](dependencies.md) for what each
project does, and [Configuration](configuration.md) for the variables.

## Check before you send

`vcs lint` runs the same checks and sends nothing. A finding gives exit code 65.

| Command | What it checks |
|---|---|
| `vcs lint files [<path>...]` | Files on disk. With no path, the Markdown that git tracks here |
| `vcs lint staged` | The staged Markdown, with Vale as in `vcs git commit`, and the inclusive-language check |
| `vcs lint text` | A title or a body from stdin, as a send does |

## Rules and exceptions

| Command | Job |
|---|---|
| `vcs lint rules` | List the active rules and the file that sets each one |
| `vcs lint why <rule>` | Explain one rule and how to fix a finding |
| `vcs lint allow <rule or word>` | Add an exception to `.vcs.toml` |

In the session of an agent, `vcs lint allow` refuses without `--by-agent`. Put the rule
`Bash(vcs lint allow *--by-agent*)` on the ask list, so that you approve each exception. An agent can
still edit the file, so review each change to it.

An exception is a line in `.vcs.toml`. Commit the file, so that each person gets the same result.

```toml
[lint.allow]
"her-him" = true
"hostname" = true
```

## Why a controlled language

Agents and people read the text that `vcs` sends. A short, plain sentence leaves less room for a
wrong guess. The [ASD-STE100](dependencies.md#the-writing-standard) standard gives a clear rule set for such
text. The Vale styles turn those rules into checks. The checks run on every send, so the rules
hold without a person to remind the writer.

## Advisory findings

The default is strict. Each finding stops the send. One project can need a softer rule for one
style. Two rule sets can also disagree. For example, `Microsoft.Contractions` says to write
`doesn't`, and a house rule can say to write no contraction. Both cannot hold.

`vcs` does not pick between style rules. The project that owns the rules decides, and it has two
ways to say so:

| You want | Do this |
|---|---|
| A rule gone | Turn it off in the `.vale.ini`, for example `Microsoft.Contractions = NO` |
| A rule to warn only | List it as advisory in `.vcs.yml` |

An advisory finding prints with the word `advisory`. It does not change the exit code. The verb sends
the text and exits 0. Any other finding in the same text still stops the send.

```yaml
# .vcs.yml, next to the .vale.ini
lint:
  advisory:
    - Microsoft            # a whole Vale style
    - Vale.Spelling        # one check
    - lexi                 # a whole checker
```

An entry names a checker (`lexi`, `vale`), a Vale style, or one check. The match ignores case.
`vcs` reads the first `.vcs.yml` that it finds, from the folder of the Vale config up through each
parent. A file that does not parse stops `vcs` with exit 69.

The staged Markdown check of `vcs git commit` follows the same list.

## Words and tokens to skip

| Problem | Fix |
|---|---|
| lexi flags a normal word, such as `failed` | Add the rule id to `allow` in `.alexrc.json`, for example `{"allow": ["failed"]}`. The id is the rule that the finding names, which is the word itself for a profanity |
| Vale flags an issue key, such as the `APP` in `APP-1640` | Add a pattern to `lint.ignore` in `.vcs.yml` |

```yaml
lint:
  ignore:
    - '[A-Z]+-[0-9]+'
```

Each match of a pattern goes into a code span before Vale reads the text, so no Vale rule fires on
it. The columns in the findings stay those of your text. The patterns apply to Vale only. They
do not change lexi. A match that sits in a link address can break the link for Vale, so keep a
pattern narrow.

## Use the rules of another repo

By default, `vcs` reads the `.vale.ini`, the `.alexrc`, and the `.vcs.yml` of the working directory.
To send text with the rules of another repo, name its Vale config. You do not need to change
directory.

```bash
vcs comment add 5 --body-file body.md --repo owner/name --vale-config ../rules/.vale.ini
```

| Way | Detail |
|---|---|
| `--vale-config <path>` | A flag of any verb that sends text |
| `VCS_VALE_CONFIG` | The same, as a variable. The flag wins |

Vale then runs even when the working directory has no `.vale.ini`. The `.alexrc` and the `.vcs.yml`
come from the folder of that Vale config. A path that is not a file stops `vcs` with exit 69.
`vcs vale`, `vcs lexi`, and `vcs alex` ignore the flag, because they pass their arguments on.
