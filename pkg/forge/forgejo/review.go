package forgejo

import (
	"context"
	"encoding/json"
	"fmt"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var _ forge.Reviewer = (*Client)(nil)

// PRReview posts one review. An inline comment goes in as a comment on a line of the new file.
func (c *Client) PRReview(ctx context.Context, n int, in forge.NewReview) (int64, string, error) {
	event := map[string]string{"comment": "COMMENT", "approve": "APPROVED", "request-changes": "REQUEST_CHANGES"}[in.Event]
	if event == "" {
		return 0, "", fmt.Errorf("the review event %q is not comment, approve, or request-changes", in.Event)
	}
	payload := map[string]any{"event": event, "body": in.Body}
	if in.Path != "" {
		payload["comments"] = []map[string]any{{"path": in.Path, "body": in.InlineBody, "new_position": in.Line}}
	}
	out, err := c.call(ctx, "POST", fmt.Sprintf("repos/%s/pulls/%d/reviews", c.cfg.Repo, n), payload)
	if err != nil {
		return 0, "", err
	}
	var r struct {
		ID  int64  `json:"id"`
		URL string `json:"html_url"`
	}
	if json.Unmarshal(out, &r) != nil || r.ID == 0 {
		return 0, "", fmt.Errorf("the server did not return the new review")
	}
	return r.ID, r.URL, nil
}
