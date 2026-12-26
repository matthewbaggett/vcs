package forge

import (
	"context"
	"encoding/json"
	"fmt"
)

// EventReader is the optional interface of a driver that reads what `vcs pr events` needs
// beside the feedback of the pull request.
type EventReader interface {
	// PRBody returns the text of a pull request.
	PRBody(ctx context.Context, n int) (string, error)
	// Comments reads the thread comments of one issue or pull request, oldest first.
	Comments(ctx context.Context, n int) ([]FeedbackRow, error)
	// Assignees returns the logins that the forge lets you assign an issue to.
	Assignees(ctx context.Context) ([]string, error)
	// People returns who wrote one pull request, who holds it, and who has a review request.
	People(ctx context.Context, n int) (People, error)
}

// People are the logins of one pull request.
type People struct {
	Author    string
	Assignees []string
	Reviewers []string
}

// Login is one user of an answer of the forge.
type Login struct {
	Login string `json:"login"`
}

// Logins returns the names of a list of users.
func Logins(users []Login) []string {
	var out []string
	for _, u := range users {
		out = append(out, u.Login)
	}
	return out
}

// PeopleOf reads the logins of one pull request. Forgejo and GitHub name the fields alike.
func PeopleOf(ctx context.Context, get Getter, repo string, n int) (People, error) {
	raw, err := get(ctx, fmt.Sprintf("repos/%s/pulls/%d", repo, n))
	if err != nil {
		return People{}, err
	}
	var pr struct {
		User      Login   `json:"user"`
		Assignees []Login `json:"assignees"`
		Reviewers []Login `json:"requested_reviewers"`
	}
	if json.Unmarshal(raw, &pr) != nil {
		return People{}, fmt.Errorf("the server did not return pull request %d", n)
	}
	return People{Author: pr.User.Login, Assignees: Logins(pr.Assignees), Reviewers: Logins(pr.Reviewers)}, nil
}

// BodyOf reads the text of a pull request.
func BodyOf(ctx context.Context, get Getter, repo string, n int) (string, error) {
	raw, err := get(ctx, fmt.Sprintf("repos/%s/pulls/%d", repo, n))
	if err != nil {
		return "", err
	}
	var p struct {
		Body string `json:"body"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("the server did not return pull request %d", n)
	}
	return p.Body, nil
}

// CommentsOf reads the thread comments of one issue or pull request.
func CommentsOf(ctx context.Context, get Getter, repo string, n int, limitKey string) ([]FeedbackRow, error) {
	rows, err := pageAll(ctx, get, fmt.Sprintf("repos/%s/issues/%d/comments", repo, n), limitKey)
	if err != nil {
		return nil, err
	}
	var out []FeedbackRow
	for _, raw := range rows {
		var c struct {
			ID      int64        `json:"id"`
			User    feedbackUser `json:"user"`
			Created string       `json:"created_at"`
			Body    string       `json:"body"`
			URL     string       `json:"html_url"`
		}
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("the server did not return comments for %d", n)
		}
		out = append(out, FeedbackRow{PR: n, Kind: "comment", ID: c.ID, User: orDash(c.User.Login),
			Created: orDash(c.Created), State: "-", Location: "-", Body: c.Body, Thread: "-", Resolved: "-", URL: c.URL})
	}
	return out, nil
}

// AssigneesOf reads the logins that can hold an issue of the repository.
func AssigneesOf(ctx context.Context, get Getter, repo, limitKey string) ([]string, error) {
	rows, err := pageAll(ctx, get, "repos/"+repo+"/assignees", limitKey)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, raw := range rows {
		var u feedbackUser
		if err := json.Unmarshal(raw, &u); err != nil {
			return nil, fmt.Errorf("the server did not return users")
		}
		out = append(out, u.Login)
	}
	return out, nil
}
