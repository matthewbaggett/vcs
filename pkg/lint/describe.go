package lint

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"git.grey.ooo/grey.ooo/lexi"
	"github.com/matthewbaggett/vale/v3/pkg/vale"
	"gopkg.in/yaml.v3"
)

// Rule is one active rule, or one exception, and the file that sets it.
type Rule struct {
	Checker string
	Name    string
	// Level is error, advisory, or allowed.
	Level string
	File  string
}

// valeBuiltin holds the rules of the Vale style that has no files.
var valeBuiltin = []string{"Vale.Avoid", "Vale.Repetition", "Vale.Spelling", "Vale.Terms"}

// lexiLists names the two rule lists of lexi. lexi has no call that lists each rule of a list.
var lexiLists = []string{"retext-equality", "retext-profanities"}

// valeSettings is the part of the Vale config that says which rules run.
type valeSettings struct {
	GBaseStyles []string
	SBaseStyles map[string][]string
	GChecks     map[string]bool
	SChecks     map[string]map[string]bool
	Paths       []string
}

func readValeSettings(ini string) (*valeSettings, error) {
	c, err := vale.New(vale.Options{ConfigPath: ini})
	if err != nil {
		return nil, err
	}
	s := &valeSettings{}
	if err := json.Unmarshal([]byte(c.Config()), s); err != nil {
		return nil, fmt.Errorf("%s: %w", ini, err)
	}
	return s, nil
}

// markdownSection tells whether a section of a .vale.ini applies to Markdown.
func markdownSection(glob string) bool {
	base := path.Base(glob)
	if base == "*" || strings.HasSuffix(base, ".md") {
		return true
	}
	_, list, ok := strings.Cut(strings.TrimSuffix(base, "}"), ".{")
	return ok && slices.Contains(strings.Split(list, ","), "md")
}

// styleRules lists the rule files of one style, by check name.
func (s *valeSettings) styleRules(style string) map[string]string {
	out := map[string]string{}
	if style == "Vale" {
		for _, n := range valeBuiltin {
			out[n] = ""
		}
	}
	for _, dir := range s.Paths {
		files, _ := filepath.Glob(filepath.Join(dir, style, "*.yml"))
		for _, f := range files {
			out[style+"."+strings.TrimSuffix(filepath.Base(f), ".yml")] = f
		}
	}
	return out
}

// styleName gives the spelling of a style as its folder has it. A rule matches in any case.
func (s *valeSettings) styleName(style string) string {
	if strings.EqualFold(style, "Vale") {
		return "Vale"
	}
	for _, dir := range s.Paths {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if strings.EqualFold(e.Name(), style) {
				return e.Name()
			}
		}
	}
	return style
}

// checks lists the Vale checks that run on Markdown.
func (s *valeSettings) checks() []string {
	styles := slices.Clone(s.GBaseStyles)
	switches := map[string]bool{}
	for k, v := range s.GChecks {
		switches[k] = v
	}
	for glob, list := range s.SBaseStyles {
		if markdownSection(glob) {
			styles = append(styles, list...)
		}
	}
	for glob, list := range s.SChecks {
		if markdownSection(glob) {
			for k, v := range list {
				switches[k] = v
			}
		}
	}
	on := map[string]bool{}
	for _, style := range styles {
		for name := range s.styleRules(style) {
			on[name] = true
		}
	}
	for name, v := range switches {
		on[name] = v
	}
	var out []string
	for name, v := range on {
		if v {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// alexNames are the config files of lexi, in the order that it looks for them.
var alexNames = []string{".alexrc", ".alexrc.json", ".alexrc.yml", ".alexrc.yaml"}

// alexFile gives the config file that lexi reads for dir, or "" when lexi runs its defaults.
func alexFile(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		for _, n := range alexNames {
			if p := filepath.Join(d, n); isFile(p) {
				return p
			}
		}
		var pkg struct {
			Alex json.RawMessage `json:"alex"`
		}
		p := filepath.Join(d, "package.json")
		if raw, err := os.ReadFile(p); err == nil && json.Unmarshal(raw, &pkg) == nil && pkg.Alex != nil {
			return p
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// Describe lists the rules that a send from wd checks, with the file that sets each one.
func Describe(wd, valeConfig string) ([]Rule, error) {
	dir, ini, useVale, err := configDir(wd, valeConfig)
	if err != nil {
		return nil, err
	}
	cfg, err := LoadConfig(dir)
	if err != nil {
		return nil, err
	}
	var out []Rule
	add := func(checker, name, file string) {
		level := "error"
		switch {
		case slices.ContainsFunc(cfg.Allow, func(a string) bool { return strings.EqualFold(a, name) }):
			level = "allowed"
		case cfg.IsAdvisory(Finding{Checker: checker, Rule: name}):
			level = "advisory"
		}
		out = append(out, Rule{Checker: checker, Name: name, Level: level, File: file})
	}
	alex := alexFile(dir)
	if alex == "" {
		alex = "(built in)"
	}
	for _, l := range lexiLists {
		add("lexi", l, alex)
	}
	if useVale {
		s, err := readValeSettings(ini)
		if err != nil {
			return nil, err
		}
		for _, name := range s.checks() {
			add("vale", name, ini)
		}
	}
	for _, a := range cfg.Allow {
		out = append(out, Rule{Checker: "allow", Name: a, Level: "allowed", File: AllowName})
	}
	return out, nil
}

// Explanation tells what a rule asks for.
type Explanation struct {
	Checker string
	Rule    string
	Message string
	Link    string
	// File defines the rule. It is empty for a rule that no file holds.
	File string
}

// Explain describes one rule. It returns nil when no checker knows the rule.
func Explain(wd, valeConfig, rule string) (*Explanation, error) {
	_, ini, useVale, err := configDir(wd, valeConfig)
	if err != nil {
		return nil, err
	}
	style, _, isVale := strings.Cut(rule, ".")
	if !isVale {
		return explainLexi(rule)
	}
	if !useVale {
		return nil, nil
	}
	s, err := readValeSettings(ini)
	if err != nil {
		return nil, err
	}
	for name, file := range s.styleRules(s.styleName(style)) {
		if !strings.EqualFold(name, rule) {
			continue
		}
		e := &Explanation{Checker: "vale", Rule: name, File: file, Message: "A rule that Vale has built in."}
		if file == "" {
			return e, nil
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var y struct {
			Message string `yaml:"message"`
			Link    string `yaml:"link"`
		}
		if err := yaml.Unmarshal(raw, &y); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		e.Message, e.Link = strings.ReplaceAll(y.Message, "%s", "<text>"), y.Link
		return e, nil
	}
	return nil, nil
}

// explainLexi finds the text of a lexi rule. lexi has no call that looks a rule up, so this
// checks the words of the rule name and takes the finding of that rule.
func explainLexi(rule string) (*Explanation, error) {
	l, err := lexi.New(lexi.Options{})
	if err != nil {
		return nil, err
	}
	words := strings.Split(rule, "-")
	for _, probe := range append([]string{strings.Join(words, " "), rule}, words...) {
		found, err := l.Check("The "+probe+" is here.\n", lexi.Markdown)
		if err != nil {
			return nil, err
		}
		for _, f := range found {
			if strings.EqualFold(f.RuleID, rule) {
				return &Explanation{Checker: "lexi", Rule: f.RuleID, Message: strings.TrimSpace(f.Message + ". " + f.Note), Link: f.URL}, nil
			}
		}
	}
	return nil, nil
}
