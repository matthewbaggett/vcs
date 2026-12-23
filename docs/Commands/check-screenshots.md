# The `vcs check screenshots` command

Fail a pull request that changes what a user sees and carries no screenshot. It reads the files that the head adds since it left the base. A visual file is a template, an asset, or a public stylesheet or script. VISUAL_PATHS_RE names other paths. PR_BODY, PR_LABELS, and PR_ASSET_COUNT give the pull request. The label no-visual-change skips the check. It never calls the forge.

The command tree generates this page, so change the tree and not the page.

## Usage

```text
vcs check screenshots <base-ref> <head-ref>
```

## Output

One line that starts with `screenshots:`. A failure lists the visual files and says how to add proof, on standard error.

## Example

The output below is an example with made-up data, not a real run.

```text
$ PR_BODY='Text only.' vcs check screenshots origin/main HEAD
screenshots: no template or front-end change - exempt
```

## Exit codes

- 0 exempt, labelled, or proven
- 1 a visual change with no proof, or git could not compare the refs
- 64 usage error

## Agent hints

A person never sees these. An agent sees one as a `vcs: next:` line on stderr.

| Outcome | Hint |
|---|---|
| fail | add a commit-pinned screenshot link or an attachment to the pull request body, then run the command again |
| ok | none |
| unavailable | none |
| usage | give the base ref and the head ref |
