package cli

import (
	"reflect"
	"testing"
)

func TestExpandAlias(t *testing.T) {
	got := expandAlias([]string{"commit", "-m", "x"})
	want := []string{"git", "commit", "-m", "x"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := expandAlias([]string{"pr", "list"}); !reflect.DeepEqual(got, []string{"pr", "list"}) {
		t.Fatalf("a line with no short form changed: %v", got)
	}
	if got := expandAlias(nil); len(got) != 0 {
		t.Fatalf("empty line changed: %v", got)
	}
}

func TestAliasesPointAtRealVerbs(t *testing.T) {
	for _, a := range Aliases {
		name := a.Long[len("git "):]
		if _, ok := Find("git", name); !ok {
			t.Errorf("alias %q names no verb %q", a.Short, a.Long)
		}
		for _, v := range Tree {
			if v.Noun == a.Short {
				t.Errorf("alias %q hides the noun %q", a.Short, v.Noun)
			}
		}
	}
}
