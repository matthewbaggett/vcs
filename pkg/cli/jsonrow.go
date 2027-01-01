package cli

// --json prints one object for each row, with the names of the columns as fields.

import (
	"bytes"
	"encoding/json"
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
