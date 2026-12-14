package forge

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// FeedbackRow is one piece of feedback on a pull request: a thread comment, a review, or a
// comment on a line of the diff.
type FeedbackRow struct {
	PR   int
	Kind string // comment, review, or inline
	ID   int64
	User string
	// Created is the time, such as 2026-11-24T10:00:00Z, or "-" when the forge gave none.
	Created string
	// State is for a review: approved, changes_requested, or commented. Otherwise "-".
	State string
	// Location is for an inline comment: path:line. Otherwise "-".
	Location string
	Body     string
	// Thread is for an inline comment: the id of its review thread. Otherwise "-". Resolved is
	// "true" or "false" for an inline comment on a host that has threads. Otherwise "-".
	Thread   string
	Resolved string
}

// FeedbackReader is the optional interface of a driver that reads the feedback on pull requests.
// The command asserts it, so a driver without it needs no stub.
type FeedbackReader interface {
	// CurrentUser returns the login of the signed-in user.
	CurrentUser(ctx context.Context) (string, error)
	// FeedbackPRs returns the numbers of the open pull requests in scope: those that the login
	// wrote, is assigned to, or was asked to review. With all set, it returns every open one.
	FeedbackPRs(ctx context.Context, login string, all bool) ([]int, error)
	// Feedback reads the comments, the reviews, and the inline comments of one pull request.
	// The order is: thread comments, reviews, inline comments, each oldest first.
	Feedback(ctx context.Context, n int) ([]FeedbackRow, error)
}

// Getter reads one API path and returns the body. The path has no leading slash.
type Getter func(ctx context.Context, path string) ([]byte, error)

// pageAll reads each page of a list path and joins the arrays. limitKey is the name of the page
// size parameter: limit on Forgejo, per_page on GitHub.
func pageAll(ctx context.Context, get Getter, path, limitKey string) ([]json.RawMessage, error) {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	var out []json.RawMessage
	for page := 1; page <= 100; page++ {
		body, err := get(ctx, fmt.Sprintf("%s%s%s=50&page=%d", path, sep, limitKey, page))
		if err != nil {
			return nil, err
		}
		var rows []json.RawMessage
		if err := json.Unmarshal(body, &rows); err != nil {
			return nil, fmt.Errorf("the server did not return a list for %s", path)
		}
		out = append(out, rows...)
		if len(rows) < 50 {
			break
		}
	}
	return out, nil
}

type feedbackUser struct {
	Login string `json:"login"`
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// LoginOf reads the login of the signed-in user from the user route.
func LoginOf(ctx context.Context, get Getter) (string, error) {
	body, err := get(ctx, "user")
	if err != nil {
		return "", err
	}
	var u feedbackUser
	if err := json.Unmarshal(body, &u); err != nil {
		return "", fmt.Errorf("the server did not return a user")
	}
	return u.Login, nil
}

// OpenPRsFor lists the open pull requests of a repo that a login wrote, is assigned to, or was
// asked to review. With all set, it lists every open one. perPageKey names the page size
// parameter of the host.
func OpenPRsFor(ctx context.Context, get Getter, repo, login string, all bool, limitKey string) ([]int, error) {
	rows, err := pageAll(ctx, get, "repos/"+repo+"/pulls?state=open", limitKey)
	if err != nil {
		return nil, err
	}
	var out []int
	for _, raw := range rows {
		var p struct {
			Number            int            `json:"number"`
			User              feedbackUser   `json:"user"`
			Assignees         []feedbackUser `json:"assignees"`
			RequestedReviewer []feedbackUser `json:"requested_reviewers"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, fmt.Errorf("the server did not return pull requests")
		}
		keep := all || p.User.Login == login
		for _, a := range p.Assignees {
			keep = keep || a.Login == login
		}
		for _, r := range p.RequestedReviewer {
			keep = keep || r.Login == login
		}
		if keep {
			out = append(out, p.Number)
		}
	}
	return out, nil
}

// FeedbackOf reads the feedback of one pull request. github tells the host: the inline comments
// come from one route on GitHub, and from the route of each review on Forgejo and Gitea.
func FeedbackOf(ctx context.Context, get Getter, repo string, n int, github bool) ([]FeedbackRow, error) {
	limitKey := "limit"
	if github {
		limitKey = "per_page"
	}
	var out []FeedbackRow

	comments, err := pageAll(ctx, get, fmt.Sprintf("repos/%s/issues/%d/comments", repo, n), limitKey)
	if err != nil {
		return nil, err
	}
	for _, raw := range comments {
		var c struct {
			ID      int64        `json:"id"`
			User    feedbackUser `json:"user"`
			Created string       `json:"created_at"`
			Body    string       `json:"body"`
		}
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("the server did not return comments for %d", n)
		}
		out = append(out, FeedbackRow{PR: n, Kind: "comment", ID: c.ID, User: orDash(c.User.Login),
			Created: orDash(c.Created), State: "-", Location: "-", Body: c.Body, Thread: "-", Resolved: "-"})
	}

	reviews, err := pageAll(ctx, get, fmt.Sprintf("repos/%s/pulls/%d/reviews", repo, n), limitKey)
	if err != nil {
		return nil, err
	}
	var withInline []int64
	for _, raw := range reviews {
		var r struct {
			ID            int64        `json:"id"`
			User          feedbackUser `json:"user"`
			State         string       `json:"state"`
			Body          string       `json:"body"`
			Submitted     string       `json:"submitted_at"`
			Created       string       `json:"created_at"`
			CommentsCount int          `json:"comments_count"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, fmt.Errorf("the server did not return reviews for %d", n)
		}
		if r.CommentsCount > 0 {
			withInline = append(withInline, r.ID)
		}
		if strings.EqualFold(r.State, "PENDING") {
			continue
		}
		s := strings.ToLower(r.State)
		if s == "request_changes" {
			s = "changes_requested"
		}
		if r.Body == "" && s != "changes_requested" && s != "approved" {
			continue
		}
		if s == "comment" {
			s = "commented"
		}
		created := r.Submitted
		if created == "" {
			created = r.Created
		}
		out = append(out, FeedbackRow{PR: n, Kind: "review", ID: r.ID, User: orDash(r.User.Login),
			Created: orDash(created), State: s, Location: "-", Body: r.Body, Thread: "-", Resolved: "-"})
	}

	type inline struct {
		ID           int64        `json:"id"`
		User         feedbackUser `json:"user"`
		Created      string       `json:"created_at"`
		Path         string       `json:"path"`
		Line         *int         `json:"line"`
		OriginalLine *int         `json:"original_line"`
		Position     *int         `json:"position"`
		Body         string       `json:"body"`
	}
	addInline := func(rows []json.RawMessage, first func(inline) *int) error {
		for _, raw := range rows {
			var c inline
			if err := json.Unmarshal(raw, &c); err != nil {
				return fmt.Errorf("the server did not return inline comments for %d", n)
			}
			line := 0
			if p := first(c); p != nil {
				line = *p
			}
			out = append(out, FeedbackRow{PR: n, Kind: "inline", ID: c.ID, User: orDash(c.User.Login),
				Created: orDash(c.Created), State: "-",
				Location: orDash(c.Path) + ":" + strconv.Itoa(line), Body: c.Body, Thread: "-", Resolved: "-"})
		}
		return nil
	}
	if github {
		rows, err := pageAll(ctx, get, fmt.Sprintf("repos/%s/pulls/%d/comments", repo, n), limitKey)
		if err != nil {
			return nil, err
		}
		err = addInline(rows, func(c inline) *int {
			if c.Line != nil {
				return c.Line
			}
			return c.OriginalLine
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	}
	for _, id := range withInline {
		rows, err := pageAll(ctx, get, fmt.Sprintf("repos/%s/pulls/%d/reviews/%d/comments", repo, n, id), limitKey)
		if err != nil {
			return nil, err
		}
		err = addInline(rows, func(c inline) *int {
			if c.Position != nil {
				return c.Position
			}
			return c.Line
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
