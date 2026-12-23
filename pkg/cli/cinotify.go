package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// maxSummary keeps the body under the limit of the server.
const maxSummary = 30000

const (
	notifyColor = "d73a4a"
	notifyAbout = "A scheduled or unattended workflow is failing"
)

// notifier is what ci notify needs from a driver.
type notifier interface {
	forge.Client
	forge.Reader
	forge.IssueEditor
	LabelList(ctx context.Context) ([]forge.Label, error)
	LabelCreate(ctx context.Context, name, color, description string) error
	CreateLabelledIssue(ctx context.Context, title, body string, label int64) (int, error)
	RunURL(ctx context.Context, id int64) (string, error)
}

// notifyRun is one run of a workflow, as the issue tells it.
type notifyRun struct {
	key, runURL, sha, commitURL, summary string
}

func (r notifyRun) text(verb string) string {
	sha := r.sha
	if len(sha) > 10 {
		sha = sha[:10]
	}
	s := fmt.Sprintf("**Workflow `%s` %s.**\n\n| | |\n|---|---|\n| Run | %s |\n| Commit | [`%s`](%s) |\n", r.key, verb, r.runURL, sha, r.commitURL)
	if r.summary != "" {
		s += "\n<details open><summary>Summary</summary>\n\n```text\n" + r.summary + "\n```\n\n</details>\n"
	}
	return strings.TrimRight(s, "\n")
}

// readSummary returns the start of a summary file. A file that does not exist gives nothing.
func readSummary(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxSummary+1))
	if err != nil {
		return ""
	}
	cut := len(data) > maxSummary
	if cut {
		data = data[:maxSummary]
	}
	s := strings.TrimRight(strings.ToValidUTF8(string(data), ""), "\n")
	if cut {
		s += "\n[cut: the run log holds the rest]"
	}
	return s
}

// ciNotify makes the tracker match the result of a workflow. It reads the variables of the
// runner, and it takes its token from them alone, never from the store of the user.
func ciNotify(ctx context.Context, v Verb, o opts, env Env) int {
	get := env.Getenv
	or := func(a, b string) string {
		if a != "" {
			return a
		}
		return b
	}
	result := o.flags["result"]
	key := or(o.flags["key"], get("GITHUB_WORKFLOW"))
	label := or(o.flags["label"], "ci-failure")
	repo := or(o.repo, get("GITHUB_REPOSITORY"))
	server := strings.TrimSuffix(get("GITHUB_SERVER_URL"), "/")
	if o.host != "" {
		server = "https://" + o.host
	}
	switch result {
	case "success", "failure", "cancelled", "skipped":
	default:
		return usage(env, v)
	}
	if len(o.pos) != 0 || key == "" || repo == "" || server == "" {
		return usage(env, v)
	}
	if result == "cancelled" || result == "skipped" {
		fprintf(env.Stdout, "result is %s. Nothing to report.\n", result)
		return ExitOK
	}
	token := or(get("NOTIFY_TOKEN"), get("GITHUB_TOKEN"))
	if token == "" {
		fprintln(env.Stderr, "vcs: set NOTIFY_TOKEN or GITHUB_TOKEN")
		return ExitUsage
	}
	if env.NotifyClient == nil || strings.HasSuffix(server, "//github.com") {
		fprintln(env.Stderr, "vcs: ci notify works on Forgejo and Gitea only")
		return ExitUnavailable
	}
	c, ok := env.NotifyClient(server, repo, token).(notifier)
	if !ok {
		fprintln(env.Stderr, "vcs: ci notify works on Forgejo and Gitea only")
		return ExitUnavailable
	}

	run := notifyRun{key: key, sha: or(get("GITHUB_SHA"), "unknown")}
	run.commitURL = server + "/" + repo + "/commit/" + run.sha
	run.runURL = server + "/" + repo + "/actions/runs/" + or(get("GITHUB_RUN_NUMBER"), get("GITHUB_RUN_ID"))
	if id, err := strconv.ParseInt(get("GITHUB_RUN_ID"), 10, 64); err == nil {
		if u, err := c.RunURL(ctx, id); err == nil && u != "" {
			run.runURL = u
		}
	}
	// A passing run can leave findings under a threshold in the file. They would read as a failure.
	if result == "failure" && o.flags["summary-file"] != "" {
		run.summary = readSummary(o.flags["summary-file"])
	}

	line, err := track(ctx, c, run, result, "Workflow failing: "+key, label)
	if err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return ExitFail
	}
	fprintln(env.Stdout, line)
	return ExitOK
}

// track opens, updates, or closes the one issue of a workflow. It finds the issue by its
// label and its exact title, and returns a line that says what it did.
func track(ctx context.Context, c notifier, run notifyRun, result, title, label string) (string, error) {
	open, err := c.IssueList(ctx, forge.ListFilter{State: "open", Labels: []string{label}})
	if err != nil {
		return "", err
	}
	issue := 0
	for _, i := range open {
		if i.Title == title && (issue == 0 || i.Number < issue) {
			issue = i.Number
		}
	}
	if result == "success" {
		if issue == 0 {
			return fmt.Sprintf("no open issue for %q. Nothing to close.", run.key), nil
		}
		if _, _, err := c.Comment(ctx, issue, run.text("passed")); err != nil {
			return "", err
		}
		closed := "closed"
		if err := c.IssueEdit(ctx, issue, forge.IssueEdit{State: &closed}); err != nil {
			return "", err
		}
		return fmt.Sprintf("closed #%d", issue), nil
	}
	if issue != 0 {
		if _, _, err := c.Comment(ctx, issue, run.text("failed again")); err != nil {
			return "", err
		}
		return fmt.Sprintf("added a comment to #%d", issue), nil
	}
	id, err := labelID(ctx, c, label)
	if err != nil {
		return "", err
	}
	n, err := c.CreateLabelledIssue(ctx, title, run.text("failed")+"\n\nThis issue closes by itself when the workflow next passes.", id)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("opened #%d", n), nil
}

// labelID returns the id of a label, and makes the label when the repository has none.
func labelID(ctx context.Context, c notifier, name string) (int64, error) {
	for made := false; ; made = true {
		labels, err := c.LabelList(ctx)
		if err != nil {
			return 0, err
		}
		for _, l := range labels {
			if l.Name == name {
				return l.ID, nil
			}
		}
		if made {
			return 0, errors.New("the server does not list the label that vcs made")
		}
		if err := c.LabelCreate(ctx, name, notifyColor, notifyAbout); err != nil {
			return 0, err
		}
	}
}
