package forge

import "context"

// NewReview is the input of Reviewer.PRReview.
type NewReview struct {
	// Event is comment, approve, or request-changes.
	Event string
	// Body is the text of the review.
	Body string
	// Path, Line, and InlineBody make one comment on a line of the new version of a file. All
	// three are set together, or none is.
	Path       string
	Line       int
	InlineBody string
}

// Reviewer is the optional interface of a driver that posts a review on a pull request. The
// command asserts it, so a driver without it needs no stub.
type Reviewer interface {
	// PRReview posts one review. It returns the id of the review and its web address.
	PRReview(ctx context.Context, n int, in NewReview) (int64, string, error)
}
