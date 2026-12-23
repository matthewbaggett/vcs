package main

import (
	"strings"
	"testing"
)

const scan = `{"config":{"scanner_name":"govulncheck"}}
{"progress":{"message":"Scanning"}}`

func entry(id, fixed, function string) string {
	return `
{"finding":{"osv":"` + id + `","fixed_version":"` + fixed + `","trace":[{"module":"example.com/m","version":"v1.0.0","function":"` + function + `"}]}}`
}

func TestRun(t *testing.T) {
	for _, c := range []struct {
		name, in string
		want     int
		text     []string
	}{
		{"clean", scan, 0, []string{"0 known fault(s), 0 to fix"}},
		{"called with a fix", scan + entry("GO-1", "v1.1.0", "") + entry("GO-1", "v1.1.0", "Do"), 1, []string{"FAIL: GO-1 in example.com/m v1.0.0, fixed in v1.1.0", "1 to fix"}},
		{"not called", scan + entry("GO-2", "v1.1.0", ""), 0, []string{"note, not called: GO-2", "0 to fix"}},
		{"no fix", scan + entry("GO-3", "", "Do"), 0, []string{"note: GO-3", "fixed in none"}},
		{"no scan", "", 1, []string{"holds no scan"}},
		{"not JSON", scan + "\nboom", 1, []string{"not JSON"}},
	} {
		var out strings.Builder
		if got := run(strings.NewReader(c.in), &out); got != c.want {
			t.Errorf("%s: exit %d, out %s", c.name, got, out.String())
		}
		for _, s := range c.text {
			if !strings.Contains(out.String(), s) {
				t.Errorf("%s: no %q in %s", c.name, s, out.String())
			}
		}
	}
}
