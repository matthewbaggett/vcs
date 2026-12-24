package forge

import (
	"context"
	"io"
)

// Release is one release of a repository.
type Release struct {
	ID         int64
	Tag        string
	Title      string
	Body       string
	Target     string // the branch or commit that a new tag starts from
	Draft      bool
	Prerelease bool
	Created    string // an RFC 3339 time, as the server gives it
	Published  string // empty for a draft on some hosts
	URL        string
	UploadURL  string // GitHub only: where an upload goes
	Assets     []ReleaseAsset
}

// ReleaseAsset is one file of a release.
type ReleaseAsset struct {
	ID   int64
	Name string
	Size int64
	URL  string
}

// NewRelease is the input of ReleaseCreate.
type NewRelease struct {
	Tag        string
	Title      string
	Body       string
	Target     string // empty means the default branch
	Draft      bool
	Prerelease bool
}

// ReleaseEdit is the input of ReleaseEdit. A nil field stays as it is.
type ReleaseEdit struct {
	Title      *string
	Body       *string
	Target     *string
	Draft      *bool
	Prerelease *bool
}

// ReleaseManager is the optional interface of a driver that reads and changes releases.
// The command asserts it, so a driver without it needs no stub.
type ReleaseManager interface {
	// ReleaseList reads releases, newest first, drafts included when the token can see them.
	// A limit of 0 reads every one.
	ReleaseList(ctx context.Context, limit int) ([]Release, error)
	ReleaseCreate(ctx context.Context, in NewRelease) (Release, error)
	ReleaseEdit(ctx context.Context, id int64, in ReleaseEdit) (Release, error)
	// ReleaseDelete removes a release and its files. The tag stays.
	ReleaseDelete(ctx context.Context, id int64) error
	// ReleaseTagDelete removes a tag. A tag that is not there is no error.
	ReleaseTagDelete(ctx context.Context, tag string) error
	// ReleaseAssetUpload adds one file. It never replaces: the caller deletes the old file first.
	ReleaseAssetUpload(ctx context.Context, rel Release, name string, r io.Reader, size int64) (ReleaseAsset, error)
	ReleaseAssetDelete(ctx context.Context, releaseID, assetID int64) error
}

// ReleaseDownloader is the optional interface of a driver that reads the content of a release
// file. The command asserts it, so a driver without it needs no stub.
type ReleaseDownloader interface {
	// ReleaseAssetGet writes the content of one file to w and returns the bytes written.
	ReleaseAssetGet(ctx context.Context, a ReleaseAsset, w io.Writer) (int64, error)
}
