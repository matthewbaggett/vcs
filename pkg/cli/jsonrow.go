package cli

// --json prints one object for each row, with the names of the columns as fields.

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// column is one column of a row.
type column struct {
	name  string
	value any
}

// jsonRow prints the fields as one object on one line, in their order. A text from the forge
// loses its control characters, as in a plain row.
func jsonRow(env Env, fields ...column) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, f := range fields {
		v := f.value
		switch x := v.(type) {
		case string:
			v = cleanText(x)
		case []string:
			list := make([]string, len(x))
			for i, s := range x {
				list[i] = cleanText(s)
			}
			v = list
		}
		// Each value is a text, a number, a truth value, or a list of text, so no call fails.
		name, _ := json.Marshal(f.name)
		value, _ := json.Marshal(v)
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(name)
		b.WriteByte(':')
		b.Write(value)
	}
	b.WriteByte('}')
	fprintln(env.Stdout, b.String())
}

// jsonColumns names the columns of each verb that prints its rows with row. A name with # in
// front is a number. A row can end before the last names.
var jsonColumns = map[string][]string{
	"board list":        {"id", "title", "url"},
	"board view":        {"column_id", "column", "item_id", "#number", "title"},
	"ci artifacts":      {"#id", "name", "#size", "note"},
	"ci failed":         {"#run", "#job", "name", "error"},
	"issue newer":       {"#number", "kind", "author", "title"},
	"issue timeline":    {"#id", "created", "type", "user", "detail"},
	"issue top":         {"#top"},
	"lint rules":        {"checker", "rule", "level", "file"},
	"package list":      {"name", "version", "created", "#age", "status"},
	"pr statuses":       {"context", "state", "url", "description"},
	"stopwatch list":    {"repo", "#issue", "#seconds", "created", "timer"},
	"stopwatch records": {"repo", "#issue", "#seconds", "duration", "started", "stopped", "timer"},
	"subscribe list":    {"kind", "key"},
	"time total":        {"#seconds", "duration"},
}

const jsonUsage = "Print one object on each line, with the names of the columns as fields."

func init() {
	for i, v := range Tree {
		if jsonColumns[v.Noun+" "+v.Name] != nil {
			Tree[i].Usage += " [--json]"
			Tree[i].Flags = append(slices.Clone(v.Flags), Flag{"--json", jsonUsage})
		}
	}
}

// asJSON turns on --json for a caller that passed --agent, when the verb has it. A signal of
// the environment keeps the text, so that a script that cuts the columns still works.
func asJSON(v Verb, o opts) {
	if o.flags["agent"] == "true" && o.flags["header"] != "true" &&
		slices.ContainsFunc(v.Flags, func(f Flag) bool { return f.Name == "--json" }) {
		o.flags["json"] = "true"
	}
}

// rowFields gives the names to the columns of one row. A number that does not read stays text.
func rowFields(names, cols []string) []column {
	out := make([]column, 0, len(cols))
	for i, c := range cols {
		if i >= len(names) {
			break
		}
		name, number := strings.CutPrefix(names[i], "#")
		var value any = c
		if number {
			if n, err := strconv.ParseInt(c, 10, 64); err == nil {
				value = n
			}
		}
		out = append(out, column{name, value})
	}
	return out
}

// commentJSON and fileJSON are one comment and one file inside an object. jsonRow cleans the texts of a row only, so
// the caller cleans each text here first.
type commentJSON struct {
	Author  string `json:"author"`
	Created string `json:"created"`
	Body    string `json:"body"`
}

type fileJSON struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"url"`
}

// issueJSON is vcs issue view as one object.
func issueJSON(env Env, i forge.IssueInfo) {
	comments := make([]commentJSON, 0, len(i.Comments))
	for _, c := range i.Comments {
		comments = append(comments, commentJSON{cleanText(c.Author), cleanText(c.Created), cleanText(c.Body)})
	}
	jsonRow(env, column{"number", i.Number}, column{"title", i.Title}, column{"state", i.State},
		column{"labels", append([]string{}, i.Labels...)}, column{"milestone", i.Milestone}, column{"id", i.ID},
		column{"url", i.URL}, column{"body", i.Body}, column{"comments", comments})
}

// releaseViewJSON is vcs release view as one object.
func releaseViewJSON(env Env, r forge.Release) {
	files := make([]fileJSON, 0, len(r.Assets))
	for _, a := range r.Assets {
		files = append(files, fileJSON{cleanText(a.Name), a.Size, cleanText(a.URL)})
	}
	jsonRow(env, column{"tag", r.Tag}, column{"state", releaseState(r)}, column{"title", r.Title},
		column{"date", releaseDate(r)}, column{"url", r.URL}, column{"body", r.Body}, column{"files", files})
}
