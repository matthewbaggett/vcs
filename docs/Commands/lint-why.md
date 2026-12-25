# The `vcs lint why` command

Explain one rule and how to fix a finding of it. Give the rule that the finding names.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs lint why <rule>
```

## Output

The rule and its checker, the message, a link when the rule has one, the file that defines it, and how to fix it.

## Example

The output below is an example with made-up data, not a real run.

```text
$ vcs lint why ASD-STE100.Passive
ASD-STE100.Passive (vale)

'<text>' looks like passive voice.
Defined in: /work/repo/styles/ASD-STE100/Passive.yml
```

## Exit codes

- 0 printed
- 1 no such rule, or vcs cannot read a config file
- 64 usage error
- 69 the prose linter cannot start

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | read the error, then run the command again |
| lint | fix each finding that vcs printed, then run the command again |
| ok | none |
| unavailable | stop and tell the user what the error says |
| usage | run vcs lint why <rule> with one rule |
