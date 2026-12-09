package cli

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// parseInputs turns each key=value into a map. An empty key, a missing "=", or a repeated key is an error.
func parseInputs(raw []string) (map[string]string, error) {
	out := map[string]string{}
	for _, kv := range raw {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("input %q is not in the form key=value", kv)
		}
		if _, dup := out[k]; dup {
			return nil, fmt.Errorf("input %q is given twice", k)
		}
		out[k] = v
	}
	return out, nil
}

// dispatchInputNames reads the input names that a workflow file lists under on.workflow_dispatch.
// It returns ok false when the file lists no inputs, so the caller checks nothing.
func dispatchInputNames(file []byte) (names []string, ok bool, err error) {
	var doc struct {
		On yaml.Node `yaml:"on"`
	}
	if err := yaml.Unmarshal(file, &doc); err != nil {
		return nil, false, fmt.Errorf("the workflow file is not valid YAML: %w", err)
	}
	if doc.On.Kind != yaml.MappingNode {
		return nil, false, nil
	}
	for i := 0; i+1 < len(doc.On.Content); i += 2 {
		if doc.On.Content[i].Value != "workflow_dispatch" {
			continue
		}
		var wd struct {
			Inputs map[string]yaml.Node `yaml:"inputs"`
		}
		if err := doc.On.Content[i+1].Decode(&wd); err != nil || len(wd.Inputs) == 0 {
			return nil, false, nil
		}
		for n := range wd.Inputs {
			names = append(names, n)
		}
		sort.Strings(names)
		return names, true, nil
	}
	return nil, false, nil
}

// checkInputNames refuses an input name that the workflow file does not list.
func checkInputNames(file []byte, inputs map[string]string) error {
	names, listed, err := dispatchInputNames(file)
	if err != nil || !listed {
		return err
	}
	known := map[string]bool{}
	for _, n := range names {
		known[n] = true
	}
	var bad []string
	for k := range inputs {
		if !known[k] {
			bad = append(bad, k)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	sort.Strings(bad)
	return fmt.Errorf("the workflow does not list input %s. It lists: %s", strings.Join(bad, ", "), strings.Join(names, ", "))
}

func ciDispatch(ctx context.Context, c forge.Client, o opts, env Env) int {
	wr, ok := c.(forge.WorkflowRunner)
	if !ok {
		fprintln(env.Stderr, "vcs: this host has no workflow dispatch yet")
		return ExitUnavailable
	}
	file, ref := o.pos[0], o.flags["ref"]
	inputs, _ := parseInputs(o.inputs) // the check step proved they parse
	if len(inputs) > 0 {
		text, err := wr.WorkflowFile(ctx, file, ref)
		if err != nil {
			return fail(env, fmt.Errorf("cannot read workflow file %s at ref %s to check the inputs: %w", file, ref, err))
		}
		if err := checkInputNames(text, inputs); err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitUsage
		}
	}
	runURL, err := wr.WorkflowDispatchRun(ctx, forge.Dispatch{File: file, Ref: ref, Inputs: inputs})
	if errors.Is(err, forge.ErrNoDispatchRoute) {
		fprintf(env.Stderr, "vcs: this Forgejo does not offer the workflow dispatch route: %v\n", err)
		return ExitFail
	}
	if err != nil {
		return fail(env, err)
	}
	fprintln(env.Stdout, "ok")
	if runURL != "" {
		fprintln(env.Stdout, runURL)
	} else {
		fprintf(env.Stdout, "the server gave no run address. Find the run with: vcs ci runs --branch %s --limit 1\n", ref)
	}
	return ExitOK
}
