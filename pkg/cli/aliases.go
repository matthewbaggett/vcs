package cli

// Alias is a short form of a command line. The short form runs the long form.
type Alias struct {
	Short string // the first word that the user types
	Long  string // the noun that it stands for, then the verb
	Note  string
}

// Aliases lists each short form. `vcs commit` is the recommended default for `vcs git commit`.
// Add a short form here, and docs/Aliases.md lists it.
var Aliases = []Alias{
	{"commit", "git commit", "The recommended default. Commit with the guard checks."},
	{"push", "git push", "Push with the guard checks. It refuses a force-push."},
	{"merge", "git merge", "Merge with the guard checks."},
	{"pull", "git pull", "Move the current branch forward to origin."},
	{"rebase", "git rebase", "Rebase with the guard checks."},
	{"branch", "git branch", "Make or list a branch, with the branch-name check."},
}

// expandAlias returns the long form of a command line that starts with a short form.
// A line that starts with something else comes back as it was.
func expandAlias(args []string) []string {
	if len(args) == 0 {
		return args
	}
	for _, a := range Aliases {
		if a.Short == args[0] {
			return append([]string{"git"}, args...)
		}
	}
	return args
}
