package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Each optional interface that the verbs ask a driver for has an entry, so that no page can say
// "yes" for a verb that a forge lacks.
func TestForgeSupportNamesEveryInterface(t *testing.T) {
	named := map[string]bool{
		// The verb has another way with these, so a driver without one still does the job.
		"CommitTimer": true, "PRWatcher": true, "Stopwatcher": true, "TimeAdder": true,
		"ReleaseDownloader": true, "InlineCommentManager": true, "BranchRenamer": true,
		"PRContents": true, "DependencyLister": true,
	}
	for _, list := range verbNeeds {
		for _, n := range list {
			named[n.Name()] = true
		}
	}
	files, _ := filepath.Glob("*.go")
	asked := regexp.MustCompile(`\.\(forge\.([A-Za-z]+)\)`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range asked.FindAllStringSubmatch(string(src), -1) {
			if !named[m[1]] {
				t.Errorf("%s asks for forge.%s, and verbNeeds does not name it", f, m[1])
			}
		}
	}
}

func TestForgeSupportTable(t *testing.T) {
	keys := map[string]bool{}
	for _, v := range listed() {
		keys[v.Key()], keys[v.Noun] = true, true
	}
	keys["pr feedback"] = true
	for k := range verbNeeds {
		if !keys[k] {
			t.Errorf("verbNeeds names %q, and no verb has that name", k)
		}
	}
	for k := range supportLimits {
		if !keys[k] {
			t.Errorf("supportLimits names %q, and no verb has that name", k)
		}
	}
	pages := Pages()
	for page, row := range map[string]string{
		"comment-reply.md":    "| no | yes | yes |",
		"time-add.md":         "| yes | yes | no |",
		"pr-statuses.md":      "| yes | yes | yes |",
		"pr-feedback-list.md": "| yes | yes | yes |",
		"board-add.md":        "| yes | not tested | yes |",
	} {
		if !strings.Contains(pages[page], row) {
			t.Errorf("%s has no row %q", page, row)
		}
	}
	if strings.Contains(pages["lint-text.md"], "## Forges") {
		t.Error("a verb with no forge has a forge table")
	}
}
