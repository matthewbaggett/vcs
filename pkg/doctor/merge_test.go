package doctor

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMergePermission(t *testing.T) {
	// forms gives the four rules that cover a merge, each with an ending.
	forms := func(end string) []string {
		var r []string
		for _, c := range []string{"vcs pr merge", "vcs pr tick --merge", "mise exec -- vcs pr merge", "mise exec -- vcs pr tick --merge"} {
			r = append(r, "Bash("+c+end+")")
		}
		return r
	}
	cases := []struct {
		name       string
		user, proj map[string]any
		status     Status
		want, not  []string
	}{
		{"ask", nil, map[string]any{"ask": forms(" *")}, OK, []string{"vcs pr merge: permissions.ask Bash(vcs pr merge *) (.claude/settings.json)", "mise exec -- vcs pr tick --merge: permissions.ask"}, []string{"CI nor draft"}},
		{"allow", map[string]any{"allow": forms(":*")}, nil, OK, []string{"permissions.allow Bash(vcs pr tick --merge:*) (~/.claude/settings.json)", "vcs pr merge checks neither CI nor draft state"}, nil},
		{"deny", nil, map[string]any{"deny": forms(" *")}, OK, []string{"vcs pr merge: permissions.deny"}, []string{"CI nor draft"}},
		{"deny beats ask and allow", map[string]any{"allow": forms(" *"), "ask": forms(" *")}, map[string]any{"deny": forms(" *")}, OK, []string{"permissions.deny"}, []string{"permissions.ask Bash", "permissions.allow Bash"}},
		{"ask beats allow", map[string]any{"allow": forms(" *")}, map[string]any{"ask": []string{"Bash(vcs *)", "Bash(mise exec *)"}}, OK, []string{"permissions.ask Bash(vcs *)"}, []string{"permissions.allow Bash"}},
		{"none", nil, nil, Warn, []string{"no permission rule covers vcs pr merge, vcs pr tick --merge, mise exec -- vcs pr merge, mise exec -- vcs pr tick --merge", "Bash(vcs pr merge *)", "permissions.ask", "permissions.allow", "Only the person"}, nil},
		{"the plain form only", nil, map[string]any{"ask": []string{"Bash(vcs pr merge *)", "Bash(vcs pr tick *)"}}, Warn, []string{"covers mise exec -- vcs pr merge, mise exec -- vcs pr tick --merge", "Covered: vcs pr merge"}, []string{"covers vcs pr merge"}},
		{"auto mode drops a blanket allow", nil, map[string]any{"allow": []string{"Bash", "Bash(*)"}}, Warn, []string{"no permission rule covers"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := fixture{files: map[string]string{}}
			for file, perms := range map[string]map[string]any{"~/.claude/settings.json": c.user, ".claude/settings.json": c.proj} {
				b, err := json.Marshal(map[string]any{"permissions": perms})
				if err != nil {
					t.Fatal(err)
				}
				f.files[file] = string(b)
			}
			got, _ := find(SettingsReport(f.options(t)), "merge-permission")
			if got.Status != c.status {
				t.Errorf("%s, want %s: %s", got.Status, c.status, got.Message)
			}
			for _, w := range c.want {
				if !strings.Contains(got.Message, w) {
					t.Errorf("no %q in %q", w, got.Message)
				}
			}
			for _, w := range c.not {
				if strings.Contains(got.Message, w) {
					t.Errorf("%q is in %q", w, got.Message)
				}
			}
		})
	}
}

func TestMergePermissionClassifyAllShell(t *testing.T) {
	f := fixture{files: map[string]string{
		"~/.claude/settings.json": `{"autoMode":{"classifyAllShell":true},"permissions":{"allow":["Bash(vcs *)","Bash(mise exec -- vcs *)"]}}`,
		".claude/settings.json":   `{}`,
	}}
	got, _ := find(SettingsReport(f.options(t)), "merge-permission")
	if got.Status != OK || !strings.Contains(got.Message, "autoMode.classifyAllShell in ~/.claude/settings.json") {
		t.Errorf("%s %q", got.Status, got.Message)
	}
}
