package github

import (
	"context"
	"fmt"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var _ forge.ThreadManager = (*Client)(nil)

// ThreadResolve marks a review thread resolved, or open again. REST has no route for this, so
// it uses GraphQL. The thread id is the node id that `vcs pr feedback list` prints.
func (c *Client) ThreadResolve(ctx context.Context, thread string, resolved bool) error {
	mutation := `mutation($id:ID!){resolveReviewThread(input:{threadId:$id}){thread{id}}}`
	if !resolved {
		mutation = `mutation($id:ID!){unresolveReviewThread(input:{threadId:$id}){thread{id}}}`
	}
	return c.gql(ctx, mutation, map[string]any{"id": thread}, nil)
}

// threadInfo is the thread of one inline comment.
type threadInfo struct {
	ID       string
	Resolved bool
}

// threads reads each review thread of a pull request and maps the id of each comment to its thread.
func (c *Client) threads(ctx context.Context, n int) (map[int64]threadInfo, error) {
	out := map[int64]threadInfo{}
	after := ""
	for page := 0; page < 100; page++ {
		var q struct {
			Repository struct {
				PullRequest struct {
					ReviewThreads struct {
						PageInfo struct {
							HasNextPage bool   `json:"hasNextPage"`
							EndCursor   string `json:"endCursor"`
						} `json:"pageInfo"`
						Nodes []struct {
							ID         string `json:"id"`
							IsResolved bool   `json:"isResolved"`
							Comments   struct {
								Nodes []struct {
									DatabaseID int64 `json:"databaseId"`
								} `json:"nodes"`
							} `json:"comments"`
						} `json:"nodes"`
					} `json:"reviewThreads"`
				} `json:"pullRequest"`
			} `json:"repository"`
		}
		vars := c.repoVars(map[string]any{"n": n})
		if after != "" {
			vars["after"] = after
		}
		err := c.gql(ctx, `query($owner:String!,$name:String!,$n:Int!,$after:String){repository(owner:$owner,name:$name){pullRequest(number:$n){reviewThreads(first:50,after:$after){pageInfo{hasNextPage endCursor} nodes{id isResolved comments(first:100){nodes{databaseId}}}}}}}`, vars, &q)
		if err != nil {
			return nil, fmt.Errorf("review threads of %d: %w", n, err)
		}
		rt := q.Repository.PullRequest.ReviewThreads
		for _, t := range rt.Nodes {
			for _, cm := range t.Comments.Nodes {
				out[cm.DatabaseID] = threadInfo{ID: t.ID, Resolved: t.IsResolved}
			}
		}
		if !rt.PageInfo.HasNextPage {
			break
		}
		after = rt.PageInfo.EndCursor
	}
	return out, nil
}
