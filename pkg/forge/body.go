package forge

import (
	"fmt"
	"io"
)

// maxBody is the most that one API answer may hold. A bad server could send more and fill the
// memory. The largest real answer is a CI log.
var maxBody int64 = 256 << 20

// ReadBody reads one API answer. An answer over the limit is an error, never a cut answer.
func ReadBody(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxBody+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > maxBody {
		return nil, fmt.Errorf("the answer of the server is over %d MiB, so vcs does not read it", maxBody>>20)
	}
	return b, nil
}
