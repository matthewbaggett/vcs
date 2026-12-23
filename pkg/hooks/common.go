package hooks

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// StepWarn is the state of a step that did not pass, when .vcs.toml says to warn only.
const StepWarn = "warning"

// The values of one switch in the checks table of .vcs.toml.
const (
	switchError = "error"
	switchWarn  = "warn"
	switchOff   = "off"
)

// commonCheck is one check of the set that vcs runs for a project with no hook of its own.
type commonCheck struct {
	name, stage string
	match       func(file string) bool
	run         func(c commonRun, files []string) Step
}

var commonChecks = []commonCheck{
	{"shellcheck", "pre-commit", hasExt(".sh", ".bash"), program("shellcheck", "-S", "warning")},
	{"hadolint", "pre-commit", isDockerfile, program("hadolint")},
	{"actionlint", "pre-commit", isWorkflow, program("actionlint")},
	{"yamllint", "pre-commit", hasExt(".yml", ".yaml"), yamlLint},
	{"gofmt", "pre-commit", hasExt(".go"), goFormat},
	{"govet", "pre-commit", isGo, goPackages("vet")},
	{"secrets", "pre-push", func(string) bool { return true }, secretScan},
	{"gotest", "pre-push", isGo, goPackages("test")},
}

func hasExt(exts ...string) func(string) bool {
	return func(f string) bool { return slices.Contains(exts, path.Ext(f)) }
}

func isDockerfile(f string) bool {
	base := path.Base(f)
	return base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile.") || strings.HasSuffix(base, ".Dockerfile")
}

func isWorkflow(f string) bool {
	dir := path.Dir(f)
	return (dir == ".github/workflows" || dir == ".forgejo/workflows") && hasExt(".yml", ".yaml")(f)
}

func isGo(f string) bool {
	return path.Ext(f) == ".go" || path.Base(f) == "go.mod" || path.Base(f) == "go.sum"
}

// loadSwitches reads the checks table of .vcs.toml. An unknown name or value is an error, so that
// a typing mistake never turns a check off.
func loadSwitches(root string) (map[string]string, error) {
	var file struct {
		Checks map[string]string `toml:"checks"`
	}
	if _, err := toml.DecodeFile(filepath.Join(root, ".vcs.toml"), &file); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf(".vcs.toml: %w", err)
	}
	var names []string
	for _, c := range commonChecks {
		names = append(names, c.name)
	}
	for name, value := range file.Checks {
		if !slices.Contains(names, name) {
			return nil, fmt.Errorf(".vcs.toml: no check %q. The checks are %s", name, strings.Join(names, ", "))
		}
		if value != switchError && value != switchWarn && value != switchOff {
			return nil, fmt.Errorf(".vcs.toml: check %q has the value %q. Use error, warn, or off", name, value)
		}
	}
	return file.Checks, nil
}

// commonRun holds what each check of one run needs.
type commonRun struct {
	ctx   context.Context
	root  string
	env   []string
	scope Scope
}

// WorktreeScope is the scope of a commit that takes more than the index, such as git commit -a.
func WorktreeScope(ctx context.Context, root string) Scope {
	out, _, err := run(ctx, root, "git", "diff", "--name-only", "--diff-filter=ACMR", "-z", "HEAD")
	if err != nil {
		return tree("git cannot list the changed files")
	}
	return Scope{Kind: ScopeStaged, Files: split(out), Reason: "changed files"}
}

// RunCommon runs the built-in checks of one stage on a scope. The report lists a step only when
// the scope holds a file for it. An error says that .vcs.toml or the file list is unreadable.
func RunCommon(ctx context.Context, root, stage string, scope Scope) (Report, error) {
	rep := Report{Hook: stage, Scope: scope.Reason, Steps: []Step{}}
	switches, err := loadSwitches(root)
	if err != nil {
		return rep, err
	}
	files := scope.Files
	if scope.Kind == ScopeTree {
		out, errs, err := run(ctx, root, "git", "ls-files", "-z")
		if err != nil {
			return rep, fmt.Errorf("%w: git ls-files: %s", ErrNotRun, reason(errs, err))
		}
		files = split(out)
	}
	c := commonRun{ctx: ctx, root: root, env: miseTools(ctx, root), scope: scope}
	for _, check := range commonChecks {
		if check.stage != stage {
			continue
		}
		var mine []string
		for _, f := range files {
			// A symbolic link or a submodule has no text of its own to check.
			if st, err := os.Lstat(filepath.Join(root, f)); err == nil && st.Mode().IsRegular() && check.match(f) {
				mine = append(mine, f)
			}
		}
		if len(mine) == 0 || (check.name == "govet" || check.name == "gotest") && !exists(root, "go.mod") {
			continue
		}
		step := Step{Name: check.name, State: StepSkipped, Output: "off in .vcs.toml"}
		if switches[check.name] != switchOff {
			step = check.run(c, mine)
			step.Name = check.name
			if step.State == StepNotRun && step.Fix == fixTool {
				step.Fix = "install " + check.name + ", or set " + check.name + " = \"off\" under [checks] in .vcs.toml"
			}
			if switches[check.name] == switchWarn && step.State == StepFailed {
				step.State = StepWarn
			}
		}
		rep.Steps = append(rep.Steps, step)
	}
	return rep, nil
}

func exists(root, name string) bool {
	_, err := os.Stat(filepath.Join(root, name))
	return err == nil
}

// command runs one program. It looks in the directories that mise pins first.
func (c commonRun) command(name string, args ...string) (string, Step) {
	bin := name
	for _, e := range c.env {
		dirs, ok := strings.CutPrefix(e, "PATH=")
		if !ok {
			continue
		}
		for _, dir := range filepath.SplitList(dirs) {
			p := filepath.Join(dir, name)
			if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				bin = p
				break
			}
		}
	}
	out, errs, err := runEnv(c.ctx, c.root, c.env, bin, args...)
	if err == nil {
		return out, Step{State: StepOK}
	}
	text := strings.TrimSpace(out + errs)
	if text == "" {
		text = err.Error()
	}
	if missingTool.MatchString(text) || errors.Is(err, fs.ErrNotExist) {
		return out, Step{State: StepNotRun, Output: text, Fix: fixTool}
	}
	return out, Step{State: StepFailed, Output: text}
}

func program(name string, flags ...string) func(commonRun, []string) Step {
	return func(c commonRun, files []string) Step {
		_, s := c.command(name, append(slices.Clone(flags), files...)...)
		return s
	}
}

// yamlLint uses the relaxed rules of yamllint when the project has no rules of its own.
func yamlLint(c commonRun, files []string) Step {
	args := files
	if !exists(c.root, ".yamllint") && !exists(c.root, ".yamllint.yml") && !exists(c.root, ".yamllint.yaml") {
		args = append([]string{"-d", "relaxed"}, files...)
	}
	_, s := c.command("yamllint", args...)
	return s
}

// goFormat lists the files that gofmt would change. A list is a fault, though gofmt exits 0.
func goFormat(c commonRun, files []string) Step {
	out, s := c.command("gofmt", append([]string{"-l"}, files...)...)
	if s.State == StepOK && strings.TrimSpace(out) != "" {
		return Step{State: StepFailed, Output: "gofmt would change:\n" + out}
	}
	return s
}

// goPackages runs go vet or go test on the changed packages and the packages that import them.
func goPackages(verb string) func(commonRun, []string) Step {
	return func(c commonRun, files []string) Step {
		pkgs := c.affected(files)
		if len(pkgs) == 0 {
			return Step{State: StepSkipped}
		}
		_, s := c.command("go", append([]string{verb}, pkgs...)...)
		return s
	}
}

// affected lists the packages that a change reaches. It gives the whole module when it cannot
// tell.
func (c commonRun) affected(files []string) []string {
	all := []string{"./..."}
	if c.scope.Kind == ScopeTree {
		return all
	}
	dirs := map[string]bool{}
	for _, f := range files {
		if path.Ext(f) != ".go" {
			return all
		}
		dirs[filepath.Join(c.root, path.Dir(f))] = true
	}
	const format = `{{.ImportPath}}|{{.Dir}}|{{join .Deps " "}} {{join .TestImports " "}} {{join .XTestImports " "}}`
	out, step := c.command("go", "list", "-f", format, "./...")
	if step.State != StepOK {
		return all
	}
	// go list gives real paths, and the root can hold a symbolic link.
	real := map[string]bool{}
	for d := range dirs {
		if r, err := filepath.EvalSymlinks(d); err == nil {
			real[r] = true
		}
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	changed := map[string]bool{}
	for _, l := range lines {
		if f := strings.SplitN(l, "|", 3); len(f) == 3 {
			dir, err := filepath.EvalSymlinks(f[1])
			if err == nil && real[dir] {
				changed[f[0]] = true
			}
		}
	}
	var pkgs []string
	for _, l := range lines {
		f := strings.SplitN(l, "|", 3)
		if len(f) == 3 && (changed[f[0]] || slices.ContainsFunc(strings.Fields(f[2]), func(d string) bool { return changed[d] })) {
			pkgs = append(pkgs, f[0])
		}
	}
	return pkgs
}

var secrets = []struct {
	name string
	re   *regexp.Regexp
}{
	{"private key", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY( BLOCK)?-----`)},
	{"AWS access key", regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`)},
	{"GitHub token", regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9_]{60,})`)},
	{"Slack token", regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{20,}`)},
	{"Anthropic key", regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{32,}`)},
}

// secretScan reads the added lines of a range, or each whole file of a wider scope. It names the
// file and the kind, and never prints the value.
func secretScan(c commonRun, files []string) Step {
	var found []string
	note := func(file, text string) {
		for _, s := range secrets {
			if line := file + ": " + s.name; s.re.MatchString(text) && !slices.Contains(found, line) {
				found = append(found, line)
			}
		}
	}
	for _, f := range files {
		if c.scope.Kind == ScopeRange {
			out, errs, err := run(c.ctx, c.root, "git", "diff", "-U0", "--no-ext-diff", "--no-textconv", c.scope.Base, "HEAD", "--", f)
			if err != nil {
				return Step{State: StepNotRun, Output: reason(errs, err)}
			}
			var added []string
			for _, l := range strings.Split(out, "\n") {
				if strings.HasPrefix(l, "+") {
					added = append(added, l)
				}
			}
			note(f, strings.Join(added, "\n"))
			continue
		}
		b, err := os.ReadFile(filepath.Join(c.root, f))
		if err != nil {
			return Step{State: StepNotRun, Output: err.Error()}
		}
		note(f, string(b))
	}
	if len(found) > 0 {
		return Step{State: StepFailed, Output: strings.Join(found, "\n")}
	}
	return Step{State: StepOK}
}
