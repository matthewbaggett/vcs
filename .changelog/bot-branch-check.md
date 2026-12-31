`vcs git commit` now accepts a branch such as `renovate/go-1.x` when the script
`scripts/lint-branch-name.sh` of the project accepts it. `vcs git branch` and `vcs pr create` do the
same. A name that reads as `main` or `master` stays refused.
