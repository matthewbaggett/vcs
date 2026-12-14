package forge

import "context"

// CommentRow is one comment with its id, as `comment list` shows it.
type CommentRow struct {
	ID      int64
	Author  string
	Created string
	Updated string
	Body    string
}

// CommentManager is the optional interface of a driver that lists, edits, and deletes comments.
// The command asserts it, so a driver without it needs no stub.
type CommentManager interface {
	// CommentList reads every comment of an issue or a pull request.
	CommentList(ctx context.Context, n int) ([]CommentRow, error)
	// CommentEdit replaces the text of one comment, found by id.
	CommentEdit(ctx context.Context, id int64, body string) error
	// CommentDelete removes one comment, found by id.
	CommentDelete(ctx context.Context, id int64) error
}

// InlineCommentManager is the optional interface of a driver whose comments on a line of the
// diff live apart from the thread comments. GitHub and Forgejo are such hosts. On Forgejo,
// CommentEdit reaches an inline comment, but CommentDelete says ok and removes nothing.
type InlineCommentManager interface {
	// InlineEdit replaces the text of one comment on a line of the diff.
	InlineEdit(ctx context.Context, id int64, body string) error
	// InlineDelete removes one comment on a line of the diff. A host that deletes it through its
	// pull request needs the number in pr. A host that doesn't ignores it.
	InlineDelete(ctx context.Context, pr int, id int64) error
}

// ThreadReplier is the optional interface of a driver that answers inside a review thread.
type ThreadReplier interface {
	// ReplyInline posts a reply to the inline comment with this id. It returns the id and the web
	// address of the new comment.
	ReplyInline(ctx context.Context, id int64, body string) (int64, string, error)
}

// ThreadManager is the optional interface of a driver that resolves review threads.
type ThreadManager interface {
	// ThreadResolve marks a review thread resolved, or open again when resolved is false. The
	// thread id is the one that `vcs pr feedback list` prints.
	ThreadResolve(ctx context.Context, thread string, resolved bool) error
}
