// Vulngate reads the JSON output of govulncheck and decides the gate. It exits 1 when the code
// calls a function with a known fault that has a fix. It lists each other fault and passes. It
// exits 1 too when the input holds no scan, because a scan that did not run is not clean.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
)

type message struct {
	Config  *struct{} `json:"config"`
	Finding *finding  `json:"finding"`
}

type finding struct {
	OSV   string `json:"osv"`
	Fixed string `json:"fixed_version"`
	Trace []struct {
		Module   string `json:"module"`
		Version  string `json:"version"`
		Function string `json:"function"`
	} `json:"trace"`
}

// fault is one known fault of one module.
type fault struct {
	id, module, version, fixed string
	called                     bool
}

func read(in io.Reader) ([]fault, error) {
	found := map[string]*fault{}
	scanned := false
	for dec := json.NewDecoder(in); ; {
		var m message
		if err := dec.Decode(&m); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("the scan output is not JSON: %w", err)
		}
		scanned = scanned || m.Config != nil
		f := m.Finding
		if f == nil || len(f.Trace) == 0 {
			continue
		}
		top := f.Trace[0]
		key := f.OSV + " " + top.Module
		if found[key] == nil {
			found[key] = &fault{id: f.OSV, module: top.Module, version: top.Version, fixed: f.Fixed}
		}
		found[key].called = found[key].called || top.Function != ""
	}
	if !scanned {
		return nil, errors.New("the input holds no scan")
	}
	keys := make([]string, 0, len(found))
	for k := range found {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]fault, len(keys))
	for i, k := range keys {
		out[i] = *found[k]
	}
	return out, nil
}

func run(in io.Reader, out io.Writer) int {
	faults, err := read(in)
	if err != nil {
		_, _ = fmt.Fprintf(out, "vulngate: %v\n", err)
		return 1
	}
	bad := 0
	for _, f := range faults {
		state := "note"
		switch {
		case f.called && f.fixed != "":
			state = "FAIL"
			bad++
		case !f.called:
			state = "note, not called"
		}
		fixed := f.fixed
		if fixed == "" {
			fixed = "none"
		}
		_, _ = fmt.Fprintf(out, "%s: %s in %s %s, fixed in %s, https://pkg.go.dev/vuln/%s\n", state, f.id, f.module, f.version, fixed, f.id)
	}
	_, _ = fmt.Fprintf(out, "vulngate: %d known fault(s), %d to fix\n", len(faults), bad)
	if bad > 0 {
		return 1
	}
	return 0
}

func main() { os.Exit(run(os.Stdin, os.Stdout)) }
