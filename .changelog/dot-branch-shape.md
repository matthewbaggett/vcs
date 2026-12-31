The short description of a branch name can now hold a dot, such as `fix/go-1.27`. This needs no
project script. `vcs` again refuses a name outside the `type/short-description` shape, also when
`scripts/lint-branch-name.sh` of the project accepts it.
