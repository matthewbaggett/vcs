package lint

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// ConfigName is the file that holds the lint settings of a project. vcs looks for it in the
// directory of the Vale config, and then in each parent.
const ConfigName = ".vcs.yml"

// Config is the lint part of a .vcs.yml file.
//
//	lint:
//	  advisory: [Microsoft, Readability, Vale.Spelling]
//	  ignore: ['[A-Z]+-[0-9]+']
type Config struct {
	// Advisory names the checkers, styles, or checks whose findings print but don't stop a send.
	// An entry is a checker name (lexi, vale), a Vale style (Microsoft), or one check
	// (Microsoft.Contractions). The match ignores case.
	Advisory []string
	// Ignore holds regular expressions. Vale reads each match as a code span, so no rule fires
	// on it. Use it for an issue key such as APP-1640.
	Ignore []string

	// `Allow` holds the rules and words that .vcs.toml excepts.
	Allow []string

	ignore []*regexp.Regexp
}

type configFile struct {
	Lint struct {
		Advisory []string `yaml:"advisory"`
		Ignore   []string `yaml:"ignore"`
	} `yaml:"lint"`
}

// LoadConfig reads the .vcs.yml of dir, or of the nearest parent that has one. It returns an
// empty Config when none has it. A file that doesn't parse, or a pattern that doesn't compile,
// is an error, because a silent skip would let a text out that the project wants stopped.
func LoadConfig(dir string) (*Config, error) {
	c, err := loadYAML(dir)
	if err != nil {
		return nil, err
	}
	c.Allow, err = loadAllow(dir)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func loadYAML(dir string) (*Config, error) {
	for d := dir; ; d = filepath.Dir(d) {
		raw, err := os.ReadFile(filepath.Join(d, ConfigName))
		if err == nil {
			return parseConfig(filepath.Join(d, ConfigName), raw)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if filepath.Dir(d) == d {
			return &Config{}, nil
		}
	}
}

func parseConfig(path string, raw []byte) (*Config, error) {
	var f configFile
	if err := yaml.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	c := &Config{Advisory: f.Lint.Advisory, Ignore: f.Lint.Ignore}
	for _, p := range c.Ignore {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("%s: lint.ignore %q: %w", path, p, err)
		}
		c.ignore = append(c.ignore, re)
	}
	return c, nil
}

// IgnoreExprs returns the compiled ignore patterns.
func (c *Config) IgnoreExprs() []*regexp.Regexp {
	if c == nil {
		return nil
	}
	return c.ignore
}

// IsAdvisory tells whether a finding is advisory: it prints, but it doesn't stop the send.
func (c *Config) IsAdvisory(f Finding) bool {
	if c == nil {
		return false
	}
	style, _, _ := strings.Cut(f.Rule, ".")
	for _, a := range c.Advisory {
		switch {
		case strings.EqualFold(a, f.Checker), strings.EqualFold(a, f.Rule), strings.EqualFold(a, style):
			return true
		}
	}
	return false
}
