package lint

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"
)

// AllowName is the file that holds the exceptions of a project.
const AllowName = ".vcs.toml"

// allowTable is the header of the table that `vcs lint allow` writes.
//
// The table is `[lint.allow]`, and each line in it names one rule or one word:
//
//	"her-him" = true
//	"hostname" = true
const allowTable = "[lint.allow]"

// loadAllow reads the `lint.allow` table of the .vcs.toml of dir and of each parent, up to the top
// of the work tree. An entry is a rule or a word. It returns the entries in order, each one once.
func loadAllow(dir string) ([]string, error) {
	var out []string
	for d := dir; ; d = filepath.Dir(d) {
		entries, err := readAllow(filepath.Join(d, AllowName))
		if err != nil {
			return nil, err
		}
		out = append(out, entries...)
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil || filepath.Dir(d) == d {
			break
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

func readAllow(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseAllow(path, string(raw))
}

func parseAllow(path, raw string) ([]string, error) {
	var file struct {
		Lint struct {
			Allow map[string]bool `toml:"allow"`
		} `toml:"lint"`
	}
	if _, err := toml.Decode(raw, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var out []string
	for entry, on := range file.Lint.Allow {
		if on && entry != "" {
			out = append(out, entry)
		}
	}
	return out, nil
}

// `Allow` adds an entry to the `lint.allow` table of the file at path, and keeps the rest of the
// file as it is. It returns false when the file already has the entry.
func Allow(path, entry string) (bool, error) {
	if strings.TrimSpace(entry) == "" || strings.ContainsFunc(entry, unicode.IsControl) {
		return false, errors.New("an exception is one rule or one word")
	}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	have, err := parseAllow(path, string(raw))
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(have, func(h string) bool { return strings.EqualFold(h, entry) }) {
		return false, nil
	}
	line := strconv.Quote(entry) + " = true\n"
	text := string(raw)
	if i := tableEnd(text); i >= 0 {
		text = text[:i] + line + text[i:]
	} else {
		if text != "" {
			text = strings.TrimRight(text, "\n") + "\n\n"
		}
		text += allowTable + "\n" + line
	}
	// A file that says `lint.allow` another way would not parse with a second table.
	if _, err := parseAllow(path, text); err != nil {
		return false, fmt.Errorf("vcs cannot add to this file, so add %q to lint.allow by hand: %w", entry, err)
	}
	return true, os.WriteFile(path, []byte(text), 0o644) //nolint:gosec // a committed project file
}

// tableEnd gives the offset just after the header line of the table, or a negative number.
func tableEnd(text string) int {
	at := 0
	for _, l := range strings.SplitAfter(text, "\n") {
		at += len(l)
		head, _, _ := strings.Cut(l, "#")
		if strings.TrimSpace(head) == allowTable && strings.HasSuffix(l, "\n") {
			return at
		}
	}
	return -1
}

// allowExprs gives the patterns that hide each allowed word from a checker.
func allowExprs(entries []string) []*regexp.Regexp {
	var out []*regexp.Regexp
	word := func(r rune) bool {
		return r == '_' || r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r))
	}
	for _, e := range entries {
		p := regexp.QuoteMeta(e)
		r := []rune(e)
		if word(r[0]) {
			p = `\b` + p
		}
		if word(r[len(r)-1]) {
			p += `\b`
		}
		out = append(out, regexp.MustCompile("(?i)"+p))
	}
	return out
}

// dropAllowed removes each finding of an allowed rule.
func dropAllowed(findings []Finding, entries []string) []Finding {
	return slices.DeleteFunc(findings, func(f Finding) bool {
		return slices.ContainsFunc(entries, func(e string) bool { return strings.EqualFold(e, f.Rule) })
	})
}
