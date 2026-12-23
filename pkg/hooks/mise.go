// Package hooks finds the checks that a project declares for itself.
package hooks

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// ErrNoMise says that a project has no mise file.
var ErrNoMise = errors.New("no mise.toml or .mise.toml")

// Tool is one entry of the [tools] table.
type Tool struct {
	// Name is the program name, such as hk or vcs.
	Name string `json:"name"`
	// Key is the table key, such as github:matthewbaggett/vcs.
	Key     string `json:"key"`
	Version string `json:"version"`
	// Found says where the program is: path, mise, or missing.
	Found string `json:"found,omitempty"`
}

// Task is one entry of the [tasks] table.
type Task struct {
	Name     string   `json:"name"`
	Commands []string `json:"commands"`
}

// Mise holds what vcs reads from a mise file.
type Mise struct {
	File  string `json:"file"`
	Tools []Tool `json:"tools"`
	Tasks []Task `json:"tasks"`
}

// LoadMise reads mise.toml, else .mise.toml, in root. It sorts both lists by name.
func LoadMise(root string) (Mise, error) {
	for _, name := range []string{"mise.toml", ".mise.toml"} {
		b, err := os.ReadFile(filepath.Join(root, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Mise{}, err
		}
		m, err := parseMise(string(b))
		if err != nil {
			return Mise{}, fmt.Errorf("%s: %w", name, err)
		}
		m.File = name
		return m, nil
	}
	return Mise{}, ErrNoMise
}

func parseMise(text string) (Mise, error) {
	var doc struct {
		Tools map[string]any `toml:"tools"`
		Tasks map[string]any `toml:"tasks"`
	}
	if _, err := toml.Decode(text, &doc); err != nil {
		return Mise{}, err
	}
	m := Mise{Tools: []Tool{}, Tasks: []Task{}}
	for key, v := range doc.Tools {
		m.Tools = append(m.Tools, tool(key, v))
	}
	for name, v := range doc.Tasks {
		cmds := strs(v)
		if t, ok := v.(map[string]any); ok {
			cmds = strs(t["run"])
		}
		m.Tasks = append(m.Tasks, Task{Name: name, Commands: cmds})
	}
	sort.Slice(m.Tools, func(i, j int) bool { return m.Tools[i].Key < m.Tools[j].Key })
	sort.Slice(m.Tasks, func(i, j int) bool { return m.Tasks[i].Name < m.Tasks[j].Name })
	return m, nil
}

// tool reads one [tools] entry. The value is a version, a list of versions, or a table. A key can
// name a backend, such as http:vcs or github:owner/repo. A rename_exe value wins over the key.
func tool(key string, v any) Tool {
	t := Tool{Key: key, Name: key}
	if _, rest, ok := strings.Cut(key, ":"); ok {
		t.Name = path.Base(rest)
	}
	if table, ok := v.(map[string]any); ok {
		if r, _ := table["rename_exe"].(string); r != "" {
			t.Name = r
		}
		v = table["version"]
	}
	if list := strs(v); len(list) > 0 {
		t.Version = list[0]
	}
	return t
}

// strs reads a string or a list of strings. A list entry that is not a string is left out.
func strs(v any) []string {
	switch s := v.(type) {
	case string:
		return []string{s}
	case []any:
		var out []string
		for _, e := range s {
			if x, ok := e.(string); ok {
				out = append(out, x)
			}
		}
		return out
	}
	return nil
}

// Finder looks for programs. Both fields are needed.
type Finder struct {
	// OnPath tells whether a program is on PATH.
	OnPath func(name string) bool
	// Mise runs mise with the given arguments and tells whether it succeeded.
	Mise func(args ...string) bool
}

// Locate sets Found on each tool. It asks only `mise which` and `mise where`, which never install
// a tool.
func (f Finder) Locate(tools []Tool) {
	for i, t := range tools {
		switch {
		case f.OnPath(t.Name):
			tools[i].Found = "path"
		case f.Mise("which", t.Name), f.Mise("where", t.Key):
			tools[i].Found = "mise"
		default:
			tools[i].Found = "missing"
		}
	}
}
